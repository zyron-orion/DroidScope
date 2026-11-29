package monitor

import (
	"math"
	"time"

	"droidscope/internal/types"
)

// History keeps three resolutions of the same measurements. A 24-hour chart
// cannot be drawn from per-second samples without keeping 86,400 of them, so
// older data folds into coarser buckets as it ages. Every point returned is a
// real average of real samples; nothing is interpolated or padded.
type History struct {
	second   []bucket // 1s samples, 15 minutes
	minute15 []bucket // 15s averages, 6 hours
	minute1  []bucket // 60s averages, 24 hours

	sum15 bucket
	sum1  bucket
	n15   int
	n1    int

	last15  time.Time
	last1   time.Time
	started bool
}

// bucket carries every measured series at one point in time.
type bucket struct {
	time     string
	cpu      float64
	memory   float64
	disk     float64
	download float64
	upload   float64
	cores    []float64
}

const (
	secondCapacity   = 900  // 15 minutes at 1s
	minute15Capacity = 1440 // 6 hours at 15s
	minute1Capacity  = 1440 // 24 hours at 1m

	// History stores transfer rates in bytes per second, the unit the network
	// collector produces; the API exposes MB/s.
	bytesPerMB = 1024 * 1024
)

func NewHistory() *History {
	return &History{
		second:   make([]bucket, 0, secondCapacity),
		minute15: make([]bucket, 0, minute15Capacity),
		minute1:  make([]bucket, 0, minute1Capacity),
	}
}

// Add records one sample. Callers pass the sample time so bucket boundaries
// align with the labels the chart shows.
func (h *History) Add(at time.Time, point types.MetricPoint, cores []float64, download, upload float64) {
	entry := bucket{
		time:     point.Time,
		cpu:      point.CPU,
		memory:   point.Memory,
		disk:     point.Disk,
		download: download,
		upload:   upload,
		cores:    append([]float64(nil), cores...),
	}

	if !h.started {
		h.started = true
		h.last15 = at
		h.last1 = at
	}

	h.second = appendCapped(h.second, entry, secondCapacity)

	h.sum15 = addBucket(h.sum15, entry)
	h.n15++
	if at.Sub(h.last15) >= 15*time.Second {
		h.minute15 = appendCapped(h.minute15, divideBucket(h.sum15, h.n15, at.Format("15:04:05")), minute15Capacity)
		h.sum15 = bucket{}
		h.n15 = 0
		h.last15 = at
	}

	h.sum1 = addBucket(h.sum1, entry)
	h.n1++
	if at.Sub(h.last1) >= time.Minute {
		h.minute1 = appendCapped(h.minute1, divideBucket(h.sum1, h.n1, at.Format("15:04")), minute1Capacity)
		h.sum1 = bucket{}
		h.n1 = 0
		h.last1 = at
	}
}

// Metrics returns the load series for a range, newest last. A core index below
// zero means the whole package; any other value selects that logical processor.
// Rates are stored in bytes per second and converted to MB/s here, matching the
// live MetricPoint the sampler emits.
func (h *History) Metrics(rangeID string, core int) []types.MetricPoint {
	source := h.source(rangeID)
	points := make([]types.MetricPoint, len(source))
	for index, entry := range source {
		cpu := entry.cpu
		if core >= 0 && core < len(entry.cores) {
			cpu = entry.cores[core]
		}
		points[index] = types.MetricPoint{
			Time:    entry.time,
			CPU:     cpu,
			Memory:  entry.memory,
			Disk:    entry.disk,
			Network: toMBps(entry.download + entry.upload),
		}
	}
	return points
}

// Traffic returns the download and upload series for a range, newest last, in
// MB/s.
func (h *History) Traffic(rangeID string) []types.NetworkPoint {
	source := h.source(rangeID)
	points := make([]types.NetworkPoint, len(source))
	for index, entry := range source {
		points[index] = types.NetworkPoint{
			Time:     entry.time,
			Download: toMBps(entry.download),
			Upload:   toMBps(entry.upload),
		}
	}
	return points
}

// toMBps converts bytes per second to MB/s. Three decimals keeps idle traffic
// (a few KB/s) visible instead of rounding it to zero.
func toMBps(bytesPerSecond float64) float64 {
	return math.Round(bytesPerSecond/bytesPerMB*1000) / 1000
}

// CoreCount reports how many logical processors the newest sample covers.
func (h *History) CoreCount() int {
	if len(h.second) == 0 {
		return 0
	}
	return len(h.second[len(h.second)-1].cores)
}

// Reset drops every stored bucket. Used when the user clears history, so the
// live charts stop showing samples that no longer exist on disk.
func (h *History) Reset() {
	h.second = h.second[:0]
	h.minute15 = h.minute15[:0]
	h.minute1 = h.minute1[:0]

	h.sum15 = bucket{}
	h.sum1 = bucket{}
	h.n15 = 0
	h.n1 = 0
	h.last15 = time.Time{}
	h.last1 = time.Time{}
	h.started = false
}

// source picks the resolution that covers the requested span. Short ranges use
// per-second samples so a spike stays visible; long ranges use the folded
// buckets so the chart shows hours rather than the last few minutes. A long
// range asked for before enough time has passed falls back to the finer data
// instead of returning nothing.
func (h *History) source(rangeID string) []bucket {
	switch rangeID {
	case "1m":
		return tailBuckets(h.second, 60)
	case "5m":
		return tailBuckets(h.second, 300)
	case "15m":
		return tailBuckets(h.second, secondCapacity)
	case "1h":
		return firstNonEmpty(tailBuckets(h.minute15, 240), tailBuckets(h.second, secondCapacity))
	case "6h":
		return firstNonEmpty(tailBuckets(h.minute15, minute15Capacity), tailBuckets(h.second, secondCapacity))
	case "24h":
		return firstNonEmpty(
			tailBuckets(h.minute1, minute1Capacity),
			tailBuckets(h.minute15, minute15Capacity),
			tailBuckets(h.second, secondCapacity),
		)
	default:
		return tailBuckets(h.second, 300)
	}
}

func firstNonEmpty(candidates ...[]bucket) []bucket {
	for _, candidate := range candidates {
		if len(candidate) > 0 {
			return candidate
		}
	}
	return nil
}

func appendCapped(buffer []bucket, entry bucket, capacity int) []bucket {
	buffer = append(buffer, entry)
	if len(buffer) > capacity {
		buffer = buffer[len(buffer)-capacity:]
	}
	return buffer
}

func addBucket(sum bucket, entry bucket) bucket {
	result := bucket{
		cpu:      sum.cpu + entry.cpu,
		memory:   sum.memory + entry.memory,
		disk:     sum.disk + entry.disk,
		download: sum.download + entry.download,
		upload:   sum.upload + entry.upload,
	}

	if len(entry.cores) > 0 {
		if len(sum.cores) == len(entry.cores) {
			result.cores = make([]float64, len(entry.cores))
			for index, value := range entry.cores {
				result.cores[index] = sum.cores[index] + value
			}
		} else {
			result.cores = append([]float64(nil), entry.cores...)
		}
	}

	return result
}

func divideBucket(sum bucket, count int, label string) bucket {
	if count <= 0 {
		return bucket{time: label}
	}
	divisor := float64(count)
	result := bucket{
		time:     label,
		cpu:      round1(sum.cpu / divisor),
		memory:   round1(sum.memory / divisor),
		disk:     round1(sum.disk / divisor),
		download: sum.download / divisor,
		upload:   sum.upload / divisor,
	}
	if len(sum.cores) > 0 {
		result.cores = make([]float64, len(sum.cores))
		for index, value := range sum.cores {
			result.cores[index] = round1(value / divisor)
		}
	}
	return result
}

func tailBuckets(points []bucket, count int) []bucket {
	if count <= 0 || len(points) == 0 {
		return nil
	}
	if len(points) <= count {
		result := make([]bucket, len(points))
		copy(result, points)
		return result
	}
	result := make([]bucket, count)
	copy(result, points[len(points)-count:])
	return result
}
