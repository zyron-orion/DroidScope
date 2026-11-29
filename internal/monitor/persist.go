package monitor

import (
	"sync"
	"time"

	"droidscope/internal/store"
	"droidscope/internal/types"
)

// persistQueue serialises writes to the database on a single goroutine.
//
// SQLite writes are cheap but not free, and the sampler must never block on
// disk. Each kind of record has its own channel so a burst of samples cannot
// starve a health write, and every channel is drained on shutdown.
type persistQueue struct {
	store *store.Store

	samples   chan types.MetricPoint
	points    chan sampleRecord
	healthCh  chan types.HealthPoint
	findingCh chan []types.Finding

	stop     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup

	mu      sync.Mutex
	dropped int
}

// sampleRecord is the richer row written to the timeline, carrying the fields
// the chart-only MetricPoint does not have.
type sampleRecord struct {
	At        time.Time
	CPU       float64
	Memory    float64
	Disk      float64
	Network   float64
	DownBps   float64
	UpBps     float64
	CPUTemp   *float64
	Processes int
	Threads   int
	Cores     []float64
}

func newPersistQueue(st *store.Store) *persistQueue {
	queue := &persistQueue{
		store:     st,
		points:    make(chan sampleRecord, 120),
		healthCh:  make(chan types.HealthPoint, 8),
		findingCh: make(chan []types.Finding, 4),
		stop:      make(chan struct{}),
	}

	queue.wg.Add(1)
	go queue.run()
	return queue
}

func (q *persistQueue) run() {
	defer q.wg.Done()

	for {
		select {
		case <-q.stop:
			q.drain()
			return

		case record := <-q.points:
			q.store.Add(store.Sample{
				At:        record.At,
				CPU:       record.CPU,
				Memory:    record.Memory,
				Disk:      record.Disk,
				Network:   record.Network,
				DownBps:   record.DownBps,
				UpBps:     record.UpBps,
				CPUTemp:   record.CPUTemp,
				Processes: record.Processes,
				Threads:   record.Threads,
				Cores:     record.Cores,
			})

		case point := <-q.healthCh:
			_ = q.store.SaveHealth(point)

		case batch := <-q.findingCh:
			_ = q.store.SaveFindings(batch)
		}
	}
}

// drain flushes whatever is still queued before the process exits.
func (q *persistQueue) drain() {
	for {
		select {
		case record := <-q.points:
			q.store.Add(store.Sample{
				At: record.At, CPU: record.CPU, Memory: record.Memory, Disk: record.Disk,
				Network: record.Network, DownBps: record.DownBps, UpBps: record.UpBps,
				CPUTemp: record.CPUTemp, Processes: record.Processes,
				Threads: record.Threads, Cores: record.Cores,
			})
		case point := <-q.healthCh:
			_ = q.store.SaveHealth(point)
		case batch := <-q.findingCh:
			_ = q.store.SaveFindings(batch)
		default:
			q.store.Flush()
			return
		}
	}
}

// sample queues one timeline row. A full channel drops the record instead of
// blocking the sampler; live monitoring matters more than a missing row.
func (q *persistQueue) sample(record sampleRecord) {
	select {
	case q.points <- record:
	default:
		q.mu.Lock()
		q.dropped++
		q.mu.Unlock()
	}
}

func (q *persistQueue) health(point types.HealthPoint) {
	select {
	case q.healthCh <- point:
	default:
	}
}

func (q *persistQueue) findings(batch []types.Finding) {
	select {
	case q.findingCh <- batch:
	default:
	}
}

// Dropped reports how many samples were discarded, for diagnostics.
func (q *persistQueue) Dropped() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.dropped
}

func (q *persistQueue) close() {
	q.stopOnce.Do(func() { close(q.stop) })
	q.wg.Wait()
}

// SaveApps satisfies the AppStore interface the fingerprinter expects.
func (q *persistQueue) SaveApps(apps []types.AppProfile) error {
	return q.store.SaveApps(apps)
}
