package monitor

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	gopsprocess "github.com/shirou/gopsutil/v4/process"

	"droidscope/internal/store"
	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const (
	fastInterval = time.Second
	// Static specifications change only when hardware is added, so they are
	// refreshed rarely. Each pass costs a few hundred milliseconds of WMI.
	hardwareInterval = 5 * time.Minute

	// The advanced engines are far too expensive for a one-second cadence and
	// do not need one: a leak takes minutes to develop, and a health score that
	// changed every second would be noise rather than insight.
	insightInterval = 10 * time.Second
	leakInterval    = 30 * time.Second

	// Health is a pure calculation over data already in memory, so a minute is
	// affordable. Five minutes left the page showing a score computed from a
	// different state of the machine for most of its life, and gave the history
	// chart too few points to show a trend.
	healthInterval = time.Minute
	rollupInterval = time.Minute
)

// Sampler owns every polling loop. UI calls read cached snapshots instead of
// triggering collection, so an idle window costs one tick per second no matter
// how many pages the user opens or how often they refresh.
type Sampler struct {
	mu sync.RWMutex

	perf     *perfCounters
	cpu      *CPUCollector
	memory   *MemoryCollector
	storage  *StorageCollector
	network  *NetworkCollector
	system   *SystemCollector
	process  *ProcessCollector
	hardware *HardwareCollector
	history  *History

	// Advanced capabilities. Each has its own cadence; none runs per tick.
	thermal   *ThermalCollector
	detective *detective
	netdetect *NetworkDetective
	finger    *Fingerprinter
	profiles  *ProfileManager
	store     *store.Store
	persist   *persistQueue

	overview  types.Overview
	processes []types.ProcessInfo
	specs     types.HardwareInfo
	app       types.AppInfo

	// Cached results of the slow engines, read by the UI on demand.
	diagnosis  types.Diagnosis
	bottleneck types.BottleneckVerdict
	health     types.HealthReport
	thermal_   types.ThermalState
	network_   types.NetworkDetectivePayload
	leaks      types.LeakReport

	insightAt time.Time
	healthAt  time.Time
	leakAt    time.Time
	rollupAt  time.Time

	// Rates for the app's own footprint, so the settings page can prove
	// DroidScope is not the reason the machine is slow.
	selfCPU   float64
	selfMem   float64
	selfAt    time.Time
	selfStart time.Time

	ready    chan struct{}
	readyOne sync.Once
}

func NewSampler(version string, build string, elevated bool) *Sampler {
	perf := newPerfCounters()

	return &Sampler{
		perf:      perf,
		cpu:       NewCPUCollector(perf),
		memory:    NewMemoryCollector(perf),
		storage:   NewStorageCollector(perf),
		network:   NewNetworkCollector(),
		system:    NewSystemCollector(),
		process:   NewProcessCollector(),
		hardware:  NewHardwareCollector(),
		history:   NewHistory(),
		thermal:   NewThermalCollector(),
		detective: newDetective(),
		netdetect: NewNetworkDetective(),
		finger:    NewFingerprinter(),
		ready:     make(chan struct{}),
		selfStart: time.Now(),
		app: types.AppInfo{
			Version:   version,
			Build:     build,
			Runtime:   "Go + Wails",
			Elevated:  elevated,
			StartedAt: time.Now().Format("2006-01-02 15:04:05"),
		},
	}
}

// AttachStore connects persistence and the profile manager. Called after the
// database opens; a nil store leaves the app fully functional with in-memory
// history only.
func (s *Sampler) AttachStore(st *store.Store) {
	s.mu.Lock()
	s.store = st
	s.mu.Unlock()

	s.profiles = NewProfileManager(st)
	s.profiles.Refresh()

	if st != nil {
		s.persist = newPersistQueue(st)
		st.StartFlusher()

		// Load a previous fingerprint so history survives a restart.
		if apps, err := st.LoadApps(400); err == nil && len(apps) > 0 {
			s.finger.Seed(apps)
		}
	}
}

// Start primes the collectors, takes the first sample, then polls until ctx is
// done. Priming before the first tick means the first reading the UI sees is a
// real measurement rather than a zero delta.
func (s *Sampler) Start(ctx context.Context) {
	s.prime()
	s.tick()

	s.readyOne.Do(func() { close(s.ready) })

	// The slow loops below run once immediately and then on their interval.
	// Waiting for the first tick left the health page empty for five minutes,
	// the detective blank for ten seconds and the leak page blank for thirty,
	// which read as broken rather than as "still collecting".
	go s.runLoop(ctx, fastInterval, s.tick, false)
	go s.runLoop(ctx, hardwareInterval, s.refreshHardware, false)
	go s.runLoop(ctx, insightInterval, s.refreshInsights, true)
	go s.runLoop(ctx, leakInterval, s.refreshLeaks, true)
	go s.runLoop(ctx, healthInterval, s.refreshHealth, true)
	go s.runLoop(ctx, rollupInterval, s.refreshRollup, true)
}

// runLoop calls work on every tick, and once at the start when immediate is set.
func (s *Sampler) runLoop(ctx context.Context, interval time.Duration, work func(), immediate bool) {
	if immediate {
		// Check for shutdown first: a loop started during Close must not touch
		// a half-torn-down sampler.
		select {
		case <-ctx.Done():
			return
		default:
		}
		work()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			work()
		}
	}
}

// refreshInsights recomputes the detective, bottleneck and network analysis.
func (s *Sampler) refreshInsights() {
	input := s.buildInput()

	diagnosis := s.detective.Diagnose(input)
	verdict := DetectBottleneck(input)

	s.mu.Lock()
	s.diagnosis = diagnosis
	s.bottleneck = verdict
	s.network_ = input.Network
	s.insightAt = input.At
	s.mu.Unlock()

	// Only persist findings that are new; re-storing the same diagnosis every
	// ten seconds would fill the table with duplicates.
	if s.persist != nil && len(diagnosis.Findings) > 0 {
		s.persist.findings(diagnosis.Findings)
	}
}

// refreshLeaks runs the leak detector and refreshes the fingerprint snapshot.
func (s *Sampler) refreshLeaks() {
	processes := s.Processes()

	s.mu.RLock()
	overview := s.overview
	store := s.store
	s.mu.RUnlock()

	s.finger.Collect(processes, time.Now())
	report := s.finger.Leaks()

	s.mu.Lock()
	s.leaks = report
	s.leakAt = time.Now()
	s.mu.Unlock()

	_ = overview
	if s.persist != nil {
		if err := s.finger.Flush(s.persist); err != nil {
			// A failed flush is reported through the store, not raised: the
			// fingerprint is still valid in memory.
			_ = err
		}
	}
	_ = store
}

// refreshHealth scores the system and records the point.
//
// The history comes from the database so a trend survives a restart, but the
// evaluation happening right now is appended in memory too. Without that the
// page would show no points at all until the second evaluation five minutes
// later, because the first one has not been flushed yet.
func (s *Sampler) refreshHealth() {
	input := s.buildInput()

	var history []types.HealthPoint
	if s.store != nil {
		if points, err := s.store.RecentHealth(48); err == nil {
			history = points
		}
	}

	report := ScoreHealth(input, history)
	point := healthHistoryPoint(report)

	// Keep the current evaluation in the series, replacing any stored point with
	// the same timestamp so a repeated read cannot duplicate it.
	merged := make([]types.HealthPoint, 0, len(history)+1)
	for _, existing := range history {
		if existing.At != point.At {
			merged = append(merged, existing)
		}
	}
	merged = append(merged, point)

	if len(merged) > 48 {
		merged = merged[len(merged)-48:]
	}
	report.History = merged

	s.mu.Lock()
	s.health = report
	s.healthAt = time.Now()
	s.mu.Unlock()

	if s.persist != nil {
		s.persist.health(point)
	}
}

// refreshRollup folds raw samples into the hourly table and prunes old rows.
func (s *Sampler) refreshRollup() {
	if s.store == nil {
		return
	}
	_ = s.store.RollupHour()

	// Pruning is cheap but not free; once an hour is plenty.
	if time.Since(s.rollupAt) > time.Hour {
		_ = s.store.Prune()
		_ = s.store.Optimize()
		s.rollupAt = time.Now()
	}
}

// buildInput assembles everything the rule engines may inspect.
func (s *Sampler) buildInput() Input {
	s.mu.RLock()
	overview := s.overview
	processes := s.processes
	thermal := s.thermal_
	network := s.network_
	leaks := s.leaks
	s.mu.RUnlock()

	// History for the engines comes from the in-memory ring, which is the same
	// data the charts show.
	metrics := s.history.Metrics("5m", -1)

	return Input{
		At:        time.Now(),
		Overview:  overview,
		Processes: processes,
		History:   metrics,
		Thermal:   thermal,
		Network:   network,
		Leaks:     leaks,
	}
}

func (s *Sampler) WaitReady() {
	<-s.ready
}

func (s *Sampler) prime() {
	s.perf.Collect()
	s.process.Prime()
	s.network.Prime()
	s.storage.Prime()
	s.system.Refresh()
	s.refreshHardware()

	// Thermal probing is asynchronous during normal ticks, so the first reading
	// is collected here: the startup health score and the thermal page both
	// depend on it and would otherwise open empty.
	s.thermal.Prime()
}

// tick refreshes everything that changes second to second.
func (s *Sampler) tick() {
	// One PDH collect refreshes every counter the collectors read below.
	s.perf.Collect()

	cpuStats := s.cpu.Collect()
	memoryStats := s.memory.Collect()
	storageStats := s.storage.Collect()
	networkStats := s.network.Collect()
	processes := s.process.Collect()
	systemInfo := s.system.Info()

	threads := 0
	for _, process := range processes {
		threads += int(process.Threads)
	}
	cpuStats.ThreadCount = threads
	cpuStats.ProcessCount = len(processes)

	point := types.MetricPoint{
		Time:    time.Now().Format("15:04:05"),
		CPU:     round1(cpuStats.Usage),
		Memory:  round1(memoryStats.UsedPercent),
		Disk:    round1(storageStats.BusyPercent),
		Network: round1((networkStats.DownloadBps + networkStats.UploadBps) / (1024 * 1024)),
	}

	cores := make([]float64, len(cpuStats.CoreLoads))
	for index, load := range cpuStats.CoreLoads {
		cores[index] = load.Load
	}

	overview := types.Overview{
		Timestamp:    time.Now().UnixMilli(),
		CPU:          cpuStats,
		Memory:       memoryStats,
		Storage:      storageStats,
		Network:      networkStats,
		System:       systemInfo,
		TopProcesses: topProcesses(processes, 8),
		Point:        point,
		Errors:       s.errorMessages(),
	}

	// The thermal collector keeps its own cadence; this just reads the cached
	// state and tells it whether the processor is busy enough for a throttle
	// verdict to be meaningful.
	thermalState := s.thermal.Collect()
	busy := cpuStats.Usage >= 40
	s.thermal.UpdateThrottle(cpuStats.CurrentMHz, cpuStats.BaseMHz, busy)

	// Attribute network traffic to the processes holding sockets.
	s.netdetect.RateShare(networkStats.DownloadBps, networkStats.UploadBps)
	networkPayload := s.netdetect.Collect(overview, processes)

	now := time.Now()

	s.mu.Lock()
	s.overview = overview
	s.processes = processes
	s.thermal_ = thermalState
	s.network_ = networkPayload
	s.history.Add(now, point, cores, networkStats.DownloadBps, networkStats.UploadBps)
	persist := s.persist
	s.mu.Unlock()

	if persist != nil {
		var temp *float64
		if thermalState.CPUTemp != nil {
			value := *thermalState.CPUTemp
			temp = &value
		}
		persist.sample(sampleRecord{
			At:        now,
			CPU:       point.CPU,
			Memory:    point.Memory,
			Disk:      point.Disk,
			Network:   point.Network,
			DownBps:   networkStats.DownloadBps,
			UpBps:     networkStats.UploadBps,
			CPUTemp:   temp,
			Processes: len(processes),
			Threads:   threads,
			Cores:     cores,
		})
	}

	s.measureSelf(now)
}

// measureSelf records DroidScope's own CPU and memory. This runs every tick but
// costs one process lookup, and it is what lets the settings page prove the
// monitor itself is cheap.
func (s *Sampler) measureSelf(now time.Time) {
	if !s.selfAt.IsZero() && now.Sub(s.selfAt) < 5*time.Second {
		return
	}

	self, err := gopsprocess.NewProcess(int32(os.Getpid()))
	if err != nil {
		return
	}

	memoryInfo, err := self.MemoryInfo()
	if err != nil {
		return
	}

	// Percent is relative to one core; dividing by the core count makes it
	// comparable with the system-wide figure on the dashboard.
	cpuPercent, err := self.CPUPercent()
	if err != nil {
		cpuPercent = s.selfCPU
	} else {
		cpuPercent /= float64(runtime.NumCPU())
	}
	if cpuPercent < 0 {
		cpuPercent = 0
	}

	s.mu.Lock()
	s.selfCPU = cpuPercent
	s.selfMem = float64(memoryInfo.RSS) / (1024 * 1024)
	s.selfAt = now
	s.mu.Unlock()
}

// errorMessages lists the collectors that reported a problem. One failing data
// source must not hide the rest of the page, so these surface as warnings.
func (s *Sampler) errorMessages() []string {
	var messages []string
	for _, err := range []error{
		s.cpu.LastError(),
		s.memory.LastError(),
		s.storage.LastError(),
		s.network.LastError(),
		s.system.LastError(),
		s.perf.Err(),
	} {
		if err != nil {
			messages = append(messages, err.Error())
		}
	}
	return messages
}

func (s *Sampler) refreshHardware() {
	info := s.hardware.Collect()
	s.mu.Lock()
	s.specs = info
	s.mu.Unlock()
}

func (s *Sampler) Overview() types.Overview {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.overview
}

func (s *Sampler) Processes() []types.ProcessInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	processes := make([]types.ProcessInfo, len(s.processes))
	copy(processes, s.processes)
	return processes
}

func (s *Sampler) Hardware() types.HardwareInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.specs
}

// Metrics returns the load history for a range identifier such as "5m" or "24h".
// A core index below zero returns the whole package; a valid index returns that
// logical processor's own series, which is what the CPU page charts.
func (s *Sampler) Metrics(rangeID string, core int) []types.MetricPoint {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.history.Metrics(rangeID, core)
}

// Traffic returns the network history for a range identifier.
func (s *Sampler) Traffic(rangeID string) []types.NetworkPoint {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.history.Traffic(rangeID)
}

func (s *Sampler) App() types.AppInfo {
	return s.app
}

// KillProcess terminates a process and refreshes the list so the UI sees the
// result immediately. The error text is already written for display.
func (s *Sampler) KillProcess(pid int32) error {
	err := s.process.Kill(pid)
	if err == nil {
		s.process.Refresh()
		s.tick()
	}
	return err
}

func (s *Sampler) Close() {
	s.mu.Lock()
	persist := s.persist
	st := s.store
	s.mu.Unlock()

	// Stop the writer first so queued rows land before the file closes.
	if persist != nil {
		persist.close()
	}

	s.perf.Close()
	s.network.Close()

	if st != nil {
		_ = st.Close()
	}
}

// ─── Advanced capability accessors ─────────────────────────────────────────

// Diagnosis returns the latest detective result.
func (s *Sampler) Diagnosis() types.Diagnosis {
	s.mu.RLock()
	diagnosis := s.diagnosis
	s.mu.RUnlock()

	// Before the first insight pass, run one on demand so the page is never
	// empty on a fresh launch.
	if diagnosis.RulesRun == 0 {
		input := s.buildInput()
		diagnosis = s.detective.Diagnose(input)
		s.mu.Lock()
		s.diagnosis = diagnosis
		s.mu.Unlock()
	}
	return diagnosis
}

// Bottleneck returns the latest bottleneck verdict.
func (s *Sampler) Bottleneck() types.BottleneckVerdict {
	s.mu.RLock()
	verdict := s.bottleneck
	s.mu.RUnlock()

	if verdict.SamplesUsed == 0 {
		verdict = DetectBottleneck(s.buildInput())
		s.mu.Lock()
		s.bottleneck = verdict
		s.mu.Unlock()
	}
	return verdict
}

// Health returns the latest health report.
func (s *Sampler) Health() types.HealthReport {
	s.mu.RLock()
	report := s.health
	s.mu.RUnlock()

	if report.At == 0 {
		var history []types.HealthPoint
		if s.store != nil {
			if points, err := s.store.RecentHealth(48); err == nil {
				history = points
			}
		}
		report = ScoreHealth(s.buildInput(), history)
		s.mu.Lock()
		s.health = report
		s.mu.Unlock()
	}
	return report
}

// Thermal returns the latest thermal state.
func (s *Sampler) Thermal() types.ThermalState {
	s.mu.RLock()
	state := s.thermal_
	s.mu.RUnlock()

	if state.At == 0 {
		state = s.thermal.State()
	}
	return state
}

// NetworkDetail returns the latest network detective payload.
func (s *Sampler) NetworkDetail() types.NetworkDetectivePayload {
	s.mu.RLock()
	payload := s.network_
	overview := s.overview
	processes := s.processes
	s.mu.RUnlock()

	if payload.At == 0 {
		payload = s.netdetect.Collect(overview, processes)
		payload.History = s.Traffic("15m")
	}
	return payload
}

// Fingerprints returns the application profiles.
func (s *Sampler) Fingerprints() types.AppFingerprintPayload {
	return s.finger.Snapshot()
}

// Leaks returns the current leak analysis.
func (s *Sampler) Leaks() types.LeakReport {
	s.mu.RLock()
	report := s.leaks
	s.mu.RUnlock()

	if report.At == 0 {
		report = s.finger.Leaks()
	}
	return report
}

// Timeline returns stored history for a range.
func (s *Sampler) Timeline(rangeID string) []types.TimelinePoint {
	s.mu.RLock()
	st := s.store
	s.mu.RUnlock()

	if st == nil {
		return nil
	}
	points, err := st.Timeline(rangeID)
	if err != nil {
		return nil
	}
	return points
}

// TimelineStats describes the stored history.
func (s *Sampler) TimelineStats() types.TimelineStats {
	s.mu.RLock()
	st := s.store
	s.mu.RUnlock()

	stats := types.TimelineStats{
		Retention: "Raw samples are kept for 24 hours; hourly averages for 30 days.",
	}
	if st == nil {
		stats.LastError = "History storage is not available."
		return stats
	}

	dbStats := st.Stats()
	stats.Path = dbStats.Path
	stats.SizeBytes = dbStats.SizeBytes
	stats.SampleCount = dbStats.SampleCount
	stats.HourlyCount = dbStats.HourlyCount
	stats.OldestAt = dbStats.OldestSample
	stats.LastError = dbStats.LastError

	if dbStats.SampleCount > 0 {
		stats.NewestAt = time.Now().Unix()
		stats.Coverage = fmt.Sprintf("%d samples recorded", dbStats.SampleCount)
	} else {
		stats.Coverage = "No samples recorded yet."
	}
	return stats
}

// StorageStats returns database statistics for the settings page.
func (s *Sampler) StorageStats() store.Stats {
	s.mu.RLock()
	st := s.store
	s.mu.RUnlock()

	if st == nil {
		return store.Stats{LastError: "History storage is not available."}
	}
	return st.Stats()
}

// PurgeHistory clears stored data and the in-memory copies of it.
//
// Clearing only the database left the live charts and the application profiles
// on screen showing samples the user had just deleted, which contradicted what
// the button promised. Live monitoring continues from the next tick.
func (s *Sampler) PurgeHistory() error {
	s.mu.RLock()
	st := s.store
	s.mu.RUnlock()

	if st == nil {
		return fmt.Errorf("history storage is not available")
	}
	if err := st.Purge(); err != nil {
		return err
	}

	s.history.Reset()
	s.finger.Reset()

	s.mu.Lock()
	s.leaks = types.LeakReport{
		Enabled:       s.finger.Enabled(),
		ThresholdMB:   s.finger.Threshold(),
		WindowMinutes: int(leakMinWindowMin),
		Note:          "History was cleared. New observations start from now.",
	}
	s.leakAt = time.Now()
	s.health.History = nil
	s.mu.Unlock()

	return nil
}

// Profiles returns the performance profile page.
func (s *Sampler) Profiles() types.ProfilePayload {
	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{
			At:        time.Now().Unix(),
			ApplyNote: "The profile manager is not available.",
		}
	}
	return manager.Payload()
}

// ApplyProfile switches to a named profile.
func (s *Sampler) ApplyProfile(id string) types.ProfilePayload {
	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{At: time.Now().Unix(), ApplyNote: "The profile manager is not available."}
	}
	return manager.Apply(id)
}

// RestoreProfile returns to the plan recorded before any profile change.
func (s *Sampler) RestoreProfile() types.ProfilePayload {
	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{At: time.Now().Unix(), ApplyNote: "The profile manager is not available."}
	}
	return manager.Restore()
}

// ForgetProfileBaseline clears the saved plan.
func (s *Sampler) ForgetProfileBaseline() types.ProfilePayload {
	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{At: time.Now().Unix()}
	}
	return manager.ForgetBaseline()
}

// SetLeakTracking turns the fingerprint and leak watcher on or off.
func (s *Sampler) SetLeakTracking(enabled bool) types.LeakReport {
	s.finger.SetEnabled(enabled)
	return s.finger.Leaks()
}

// SetLeakThreshold adjusts the alert threshold in megabytes.
func (s *Sampler) SetLeakThreshold(mb float64) types.LeakReport {
	s.finger.SetThreshold(mb)
	return s.finger.Leaks()
}

// SelfUsage reports DroidScope's own CPU and memory, so the settings page can
// show that the monitor is not the problem.
func (s *Sampler) SelfUsage() types.SelfUsage {
	s.mu.RLock()
	cpu := s.selfCPU
	mem := s.selfMem
	started := s.selfStart
	s.mu.RUnlock()

	handles := uint32(0)
	if count, err := winapi.ProcessHandles(int32(os.Getpid())); err == nil {
		handles = count
	}

	return types.SelfUsage{
		CPUPercent:  round2(cpu),
		MemoryMB:    round1(mem),
		Handles:     handles,
		UptimeSec:   int64(time.Since(started).Seconds()),
		Goroutines:  runtime.NumGoroutine(),
		StoreQueued: s.queueDepth(),
	}
}

func (s *Sampler) queueDepth() int {
	s.mu.RLock()
	persist := s.persist
	s.mu.RUnlock()
	if persist == nil {
		return 0
	}
	return len(persist.points)
}

func topProcesses(processes []types.ProcessInfo, limit int) []types.ProcessInfo {
	sorted := make([]types.ProcessInfo, len(processes))
	copy(sorted, processes)

	// Insertion sort keeps the top N without allocating a second slice; the
	// process list arrives already ordered by CPU, so this is close to linear.
	for index := 1; index < len(sorted); index++ {
		current := sorted[index]
		position := index - 1
		for position >= 0 && sorted[position].CPU < current.CPU {
			sorted[position+1] = sorted[position]
			position--
		}
		sorted[position+1] = current
	}

	if len(sorted) > limit {
		sorted = sorted[:limit]
	}
	return sorted
}

func round1(value float64) float64 {
	if value < 0 {
		return 0
	}
	return float64(int64(value*10+0.5)) / 10
}

func round2(value float64) float64 {
	if value < 0 {
		return 0
	}
	return float64(int64(value*100+0.5)) / 100
}
