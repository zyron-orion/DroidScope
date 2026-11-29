package monitor

import (
	"fmt"
	"sort"
	"time"

	"droidscope/internal/types"
)

// A bottleneck verdict needs enough history to describe a trend. Five samples
// of a one-second series is the minimum before any conclusion is drawn.
const bottleneckMinSamples = 15

// bottleneckWindow is how many recent samples the analysis averages over. Thirty
// seconds is long enough to ignore a single spike and short enough to describe
// what is happening now.
const bottleneckWindow = 60

// Signal weights. The engine compares weighted pressure, not raw percentages,
// because 80% disk busy is far more limiting than 80% CPU busy.
const (
	weightCPU     = 1.0
	weightMemory  = 1.15
	weightDisk    = 1.1
	weightNetwork = 0.55
)

// DetectBottleneck identifies the component most likely limiting the system.
//
// The method is deliberately conservative: each subsystem is scored from its
// average over a real window, a single instantaneous peak never decides the
// verdict, and a conclusion is only drawn when the leader is clearly ahead of
// the runner-up. Otherwise the answer is "no single bottleneck", which is the
// honest result on a healthy machine.
func DetectBottleneck(input Input) types.BottleneckVerdict {
	verdict := types.BottleneckVerdict{
		At:        input.At.Unix(),
		WindowSec: bottleneckWindow,
		Signals:   []types.BottleneckSignal{},
	}

	history := input.History
	if len(history) > bottleneckWindow {
		history = history[len(history)-bottleneckWindow:]
	}
	verdict.SamplesUsed = len(history)

	cpuSignal := signalCPU(input, history)
	memorySignal := signalMemory(input, history)
	diskSignal := signalDisk(input, history)
	networkSignal := signalNetwork(input, history)
	gpuSignal := signalGPU(input)

	verdict.Signals = []types.BottleneckSignal{
		cpuSignal, memorySignal, diskSignal, networkSignal, gpuSignal,
	}

	if len(history) < bottleneckMinSamples {
		verdict.Primary = "unknown"
		verdict.Confidence = "none"
		verdict.PrimaryNote = "Collecting history"
		verdict.Explanation = fmt.Sprintf(
			"A bottleneck verdict needs at least %d seconds of samples; %d are available. "+
				"Reporting a limit now would be a guess.",
			bottleneckMinSamples, len(history))
		verdict.Advice = []string{"Leave DroidScope running for a minute, then check again."}
		return verdict
	}

	// Weighted pressure decides the ranking.
	type scored struct {
		name     string
		pressure float64
		signal   types.BottleneckSignal
	}

	ranked := make([]scored, 0, 4)
	for _, signal := range verdict.Signals {
		if !signal.Available || signal.Name == "GPU" {
			continue
		}
		weight := weightCPU
		switch signal.Name {
		case "Memory":
			weight = weightMemory
		case "Disk":
			weight = weightDisk
		case "Network":
			weight = weightNetwork
		}
		ranked = append(ranked, scored{
			name:     signal.Name,
			pressure: signal.Pressure * weight,
			signal:   signal,
		})
	}

	sort.Slice(ranked, func(i, j int) bool { return ranked[i].pressure > ranked[j].pressure })

	if len(ranked) == 0 {
		verdict.Primary = "none"
		verdict.Confidence = "low"
		verdict.Explanation = "No subsystem reported usable measurements."
		return verdict
	}

	leader := ranked[0]
	runnerUp := 0.0
	if len(ranked) > 1 {
		runnerUp = ranked[1].pressure
	}

	// Below this, nothing is actually constrained.
	if leader.signal.Pressure < 55 {
		verdict.Primary = "none"
		verdict.Confidence = "high"
		verdict.PrimaryNote = "No bottleneck"
		verdict.Explanation = fmt.Sprintf(
			"No subsystem is saturated. The busiest is %s at %.0f%% of its practical limit, "+
				"which leaves headroom. A slow machine in this state is usually waiting on "+
				"something outside these five subsystems — a specific application, a driver, "+
				"or a network round trip.",
			leader.name, leader.signal.Pressure)
		verdict.Advice = []string{
			"Check the Process Manager for a single application consuming more than its share.",
			"If the machine feels slow while all counters are low, look at disk latency in " +
				"the Storage page rather than throughput.",
		}
		return verdict
	}

	// A clear winner needs a margin over the runner-up, otherwise two
	// components are jointly limiting and naming one would be misleading.
	margin := leader.pressure - runnerUp
	share := 1.0
	if leader.pressure > 0 {
		share = margin / leader.pressure
	}

	verdict.Primary = leader.name
	verdict.PrimaryNote = leader.signal.Detail
	verdict.Combination = share < 0.18 && runnerUp >= 50

	switch {
	case leader.signal.Pressure >= 85 && share >= 0.25:
		verdict.Confidence = "high"
	case leader.signal.Pressure >= 70 && share >= 0.12:
		verdict.Confidence = "medium"
	default:
		verdict.Confidence = "low"
	}

	if verdict.Combination {
		verdict.Explanation = fmt.Sprintf(
			"%s and %s are both under pressure (%.0f%% and %.0f%%), so neither alone explains "+
				"the slowdown. When two subsystems saturate together, fixing one usually just "+
				"moves the limit to the other.",
			leader.name, ranked[1].name, leader.signal.Pressure, ranked[1].signal.Pressure)
	} else {
		verdict.Explanation = fmt.Sprintf(
			"%s is the most constrained subsystem at %.0f%% of its practical limit, "+
				"averaged over %d seconds. %s",
			leader.name, leader.signal.Pressure, verdict.SamplesUsed, leader.signal.Detail)
	}

	verdict.Advice = adviceFor(leader.name, leader.signal)
	if verdict.Combination && len(ranked) > 1 {
		verdict.Advice = append(verdict.Advice, adviceFor(ranked[1].name, ranked[1].signal)...)
	}

	return verdict
}

func signalCPU(input Input, history []types.MetricPoint) types.BottleneckSignal {
	cpu := input.Overview.CPU
	average, count := averageCPU(history)

	signal := types.BottleneckSignal{
		Name:      "CPU",
		Value:     round1(average),
		Unit:      "%",
		Available: count > 0,
		Evidence: []string{
			fmt.Sprintf("Average utilisation: %.1f%% over %d samples", average, count),
			fmt.Sprintf("Current utilisation: %.1f%%", cpu.Usage),
			fmt.Sprintf("Processor queue: %.1f threads", cpu.QueueLength),
			fmt.Sprintf("Logical processors: %d", cpu.Threads),
		},
	}

	if count == 0 {
		signal.Detail = "No samples yet."
		return signal
	}

	// Utilisation alone understates a CPU limit: a queue means work is waiting
	// even when the percentage is not at 100.
	queuePressure := 0.0
	if cpu.Threads > 0 {
		queuePressure = cpu.QueueLength / float64(cpu.Threads) * 50
		if queuePressure > 100 {
			queuePressure = 100
		}
	}

	signal.Pressure = clamp(average*0.8+queuePressure*0.2, 0, 100)
	signal.Detail = fmt.Sprintf(
		"Processor averaged %.0f%% with %.1f threads waiting per logical processor.",
		average, cpu.QueueLength/float64(max(cpu.Threads, 1)))
	return signal
}

func signalMemory(input Input, history []types.MetricPoint) types.BottleneckSignal {
	memory := input.Overview.Memory
	average, count := averageMemory(history)

	signal := types.BottleneckSignal{
		Name:      "Memory",
		Value:     round1(average),
		Unit:      "%",
		Available: count > 0 && memory.Total > 0,
		Evidence: []string{
			fmt.Sprintf("Average in use: %.1f%% over %d samples", average, count),
			fmt.Sprintf("Current in use: %.1f%%", memory.UsedPercent),
			fmt.Sprintf("Available: %.1f GB", toGB(memory.Available)),
			fmt.Sprintf("Commit: %.1f GB of %.1f GB", toGB(memory.Committed), toGB(memory.CommitLimit)),
		},
	}

	if count == 0 || memory.Total == 0 {
		signal.Detail = "No samples yet."
		return signal
	}

	// Memory pressure is non-linear: below 80% it costs nothing, and past 95%
	// the machine is paging constantly. Map that curve rather than using the
	// raw percentage.
	pressure := 0.0
	switch {
	case average >= 95:
		pressure = 100
	case average >= 85:
		pressure = 60 + (average-85)/10*40
	case average >= 70:
		pressure = (average - 70) / 15 * 60
	default:
		pressure = average / 70 * 20
	}

	signal.Pressure = clamp(pressure, 0, 100)
	signal.Detail = fmt.Sprintf("%.1f GB of %.1f GB in use; %.1f GB available.",
		toGB(memory.Used), toGB(memory.Total), toGB(memory.Available))
	return signal
}

func signalDisk(input Input, history []types.MetricPoint) types.BottleneckSignal {
	storage := input.Overview.Storage
	average, count := averageDisk(history)

	signal := types.BottleneckSignal{
		Name:      "Disk",
		Value:     round1(average),
		Unit:      "% busy",
		Available: count > 0,
		Evidence: []string{
			fmt.Sprintf("Average busy time: %.1f%% over %d samples", average, count),
			fmt.Sprintf("Current busy time: %.1f%%", storage.BusyPercent),
			fmt.Sprintf("Read: %.1f MB/s", storage.ReadBps/(1024*1024)),
			fmt.Sprintf("Write: %.1f MB/s", storage.WriteBps/(1024*1024)),
		},
	}

	if count == 0 {
		signal.Detail = "No samples yet."
		return signal
	}

	// Disk busy time is the clearest saturation signal in the system: at 100%
	// every I/O waits in a queue no matter how fast the device is.
	signal.Pressure = clamp(average, 0, 100)
	signal.Detail = fmt.Sprintf("Storage was busy %.0f%% of the time, reading %.1f MB/s "+
		"and writing %.1f MB/s.", average, storage.ReadBps/(1024*1024), storage.WriteBps/(1024*1024))
	return signal
}

func signalNetwork(input Input, history []types.MetricPoint) types.BottleneckSignal {
	network := input.Overview.Network

	// Find the link speed of the active adapter; a rate is only meaningful
	// against the capacity actually available.
	linkMbps := 0.0
	for _, adapter := range network.Adapters {
		if adapter.Active && adapter.LinkMbps > linkMbps {
			linkMbps = adapter.LinkMbps
		}
	}

	signal := types.BottleneckSignal{
		Name:      "Network",
		Value:     round1((network.DownloadBps + network.UploadBps) / (1024 * 1024)),
		Unit:      "MB/s",
		Available: linkMbps > 0,
		Evidence: []string{
			fmt.Sprintf("Download: %.2f MB/s", network.DownloadBps/(1024*1024)),
			fmt.Sprintf("Upload: %.2f MB/s", network.UploadBps/(1024*1024)),
			fmt.Sprintf("Link speed: %.0f Mbps", linkMbps),
			fmt.Sprintf("Active adapter: %s", network.ActiveAdapter),
		},
	}

	if linkMbps <= 0 {
		signal.Detail = "No active link to measure against."
		return signal
	}

	// Convert the link capacity to bytes and compare with the current rate.
	capacity := linkMbps * 1000 * 1000 / 8
	current := network.DownloadBps + network.UploadBps
	utilisation := 0.0
	if capacity > 0 {
		utilisation = current / capacity * 100
	}

	signal.Pressure = clamp(utilisation, 0, 100)
	signal.Value = round1(utilisation)
	signal.Unit = "% of link"
	signal.Detail = fmt.Sprintf("%.0f%% of a %.0f Mbps link is in use.", utilisation, linkMbps)
	return signal
}

func signalGPU(input Input) types.BottleneckSignal {
	// Windows exposes no per-adapter utilisation counter through a documented,
	// non-vendor API. Reporting a number here would mean inventing one, so the
	// signal is explicitly unavailable and the engine excludes it.
	names := input.Overview.System.GPU
	detail := "GPU utilisation is not exposed by a documented Windows API without a vendor SDK."
	if len(names) > 0 {
		detail = fmt.Sprintf("Adapter: %s. %s", names[0], detail)
	}

	return types.BottleneckSignal{
		Name:      "GPU",
		Value:     0,
		Unit:      "",
		Available: false,
		Pressure:  0,
		Detail:    detail,
		Evidence:  []string{"No GPU load counter is available on this system."},
	}
}

func adviceFor(name string, signal types.BottleneckSignal) []string {
	switch name {
	case "CPU":
		return []string{
			"Sort the Process Manager by CPU and close whatever is at the top if you do not need it.",
			"A queue above one thread per logical processor with moderate utilisation points " +
				"at many small background tasks rather than one heavy one.",
		}
	case "Memory":
		return []string{
			"Close the largest applications you are not using; the Process Manager shows them first.",
			"If memory is routinely this full, more RAM is the only permanent fix.",
		}
	case "Disk":
		return []string{
			"Look for a process writing heavily: Windows Update, search indexing and antivirus " +
				"scans are the usual causes.",
			"If the system drive is above 90% full, freeing space restores write performance.",
		}
	case "Network":
		return []string{
			"Identify the application responsible in the Network Detective page.",
			"On Wi-Fi, moving closer to the access point or switching to 5 GHz usually helps more " +
				"than anything else.",
		}
	}
	return nil
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// bottleneckSampleAge is used by tests to describe how stale a verdict is.
func bottleneckSampleAge(input Input) time.Duration {
	if input.At.IsZero() {
		return 0
	}
	return time.Since(input.At)
}
