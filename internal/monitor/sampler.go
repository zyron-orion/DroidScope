package monitor

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	gopsprocess "github.com/shirou/gopsutil/v4/process"

	"droidscope/internal/i18n"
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

// supportedLanguages lists the interface languages the engines render ahead of
// time, so a language switch never waits for the next slow-engine pass.
var supportedLanguages = []i18n.Lang{i18n.EN, i18n.FA}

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
	thermal    *ThermalCollector
	detective  *detective
	netdetect  *NetworkDetective
	finger     *Fingerprinter
	profiles   *ProfileManager
	drivers    *DriverCollector
	automation *Automation
	store      *store.Store
	persist    *persistQueue

	overview  types.Overview
	processes []types.ProcessInfo
	specs     map[i18n.Lang]types.HardwareInfo
	app       types.AppInfo

	// Cached results of the slow engines, read by the UI on demand. They are
	// kept for every supported interface language at once, so switching
	// language never waits for the next engine pass. The English copy is also
	// what gets persisted and what the PDF report reads.
	diagnosis  map[i18n.Lang]types.Diagnosis
	bottleneck map[i18n.Lang]types.BottleneckVerdict
	health     map[i18n.Lang]types.HealthReport
	thermal_   map[i18n.Lang]types.ThermalState
	network_   map[i18n.Lang]types.NetworkDetectivePayload
	leaks      map[i18n.Lang]types.LeakReport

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
		perf:       perf,
		cpu:        NewCPUCollector(perf),
		memory:     NewMemoryCollector(perf),
		storage:    NewStorageCollector(perf),
		network:    NewNetworkCollector(),
		system:     NewSystemCollector(),
		process:    NewProcessCollector(),
		hardware:   NewHardwareCollector(),
		history:    NewHistory(),
		thermal:    NewThermalCollector(),
		detective:  newDetective(),
		netdetect:  NewNetworkDetective(),
		finger:     NewFingerprinter(),
		drivers:    NewDriverCollector(),
		automation: NewAutomation(nil),
		ready:      make(chan struct{}),
		selfStart:  time.Now(),

		diagnosis:  map[i18n.Lang]types.Diagnosis{},
		bottleneck: map[i18n.Lang]types.BottleneckVerdict{},
		health:     map[i18n.Lang]types.HealthReport{},
		thermal_:   map[i18n.Lang]types.ThermalState{},
		network_:   map[i18n.Lang]types.NetworkDetectivePayload{},
		leaks:      map[i18n.Lang]types.LeakReport{},
		specs:      map[i18n.Lang]types.HardwareInfo{},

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

	// Automation rules live in the settings table. Rebuilding the engine with
	// the opened store loads them, or seeds the disabled presets on first run.
	var rules RuleStore
	if st != nil {
		rules = st
	}
	s.mu.Lock()
	s.automation = NewAutomation(rules)
	s.mu.Unlock()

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

// refreshInsights recomputes the detective and bottleneck verdicts.
//
// Both are rendered once per supported language here rather than on demand: the
// engines are pure functions over the current sample, so a second pass costs a
// few microseconds, and caching every language means switching language shows
// the new text on the very next poll instead of waiting for the next insight
// pass.
func (s *Sampler) refreshInsights() {
	english := s.buildInput(i18n.EN)
	diagnosis := s.detective.DiagnoseLang(english, i18n.EN)
	verdict := DetectBottleneckLang(english, i18n.EN)

	persian := s.buildInput(i18n.FA)
	diagnosisFA := s.detective.DiagnoseLang(persian, i18n.FA)
	verdictFA := DetectBottleneckLang(persian, i18n.FA)

	s.mu.Lock()
	s.diagnosis[i18n.EN] = diagnosis
	s.diagnosis[i18n.FA] = diagnosisFA
	s.bottleneck[i18n.EN] = verdict
	s.bottleneck[i18n.FA] = verdictFA
	s.insightAt = english.At
	s.mu.Unlock()

	// Only persist findings that are new; re-storing the same diagnosis every
	// ten seconds would fill the table with duplicates. The stored copy is
	// always the English one: the database must not depend on a UI setting.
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
	report := s.finger.LeaksLang(i18n.EN)
	reportFA := s.finger.LeaksLang(i18n.FA)

	s.mu.Lock()
	s.leaks[i18n.EN] = report
	s.leaks[i18n.FA] = reportFA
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
	input := s.buildInput(i18n.EN)
	inputFA := s.buildInput(i18n.FA)

	var history []types.HealthPoint
	if s.store != nil {
		if points, err := s.store.RecentHealth(48); err == nil {
			history = points
		}
	}

	report := ScoreHealthLang(input, history, i18n.EN)
	reportFA := ScoreHealthLang(inputFA, history, i18n.FA)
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
	reportFA.History = merged

	s.mu.Lock()
	s.health[i18n.EN] = report
	s.health[i18n.FA] = reportFA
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

// buildInput assembles everything the rule engines may inspect, including the
// cached engine payloads rendered in the same language. That coherence matters:
// one rule reuses the thermal collector's throttle sentence verbatim, and it
// must already be in the language the diagnosis is being rendered in.
func (s *Sampler) buildInput(lang i18n.Lang) Input {
	s.mu.RLock()
	overview := s.overview
	processes := s.processes
	thermal := s.thermal_[lang]
	network := s.network_[lang]
	leaks := s.leaks[lang]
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
	s.thermal.Collect()
	busy := cpuStats.Usage >= 40
	s.thermal.UpdateThrottle(cpuStats.CurrentMHz, cpuStats.BaseMHz, busy)
	thermalEN := s.thermal.StateLang(i18n.EN)
	thermalFA := s.thermal.StateLang(i18n.FA)

	// Attribute network traffic to the processes holding sockets.
	s.netdetect.RateShare(networkStats.DownloadBps, networkStats.UploadBps)
	networkEN := s.netdetect.Collect(overview, processes)
	networkFA := s.netdetect.CollectLang(overview, processes, i18n.FA)

	now := time.Now()

	// Automation rules see the same values the dashboard shows. The engine is
	// evaluated once per second and keeps its own duration and cooldown state.
	if s.automation != nil {
		values := map[string]float64{
			"cpu":      round1(cpuStats.Usage),
			"memory":   round1(memoryStats.UsedPercent),
			"diskBusy": round1(storageStats.BusyPercent),
			"diskFree": round1(100 - storageStats.UsedPercent),
		}
		if thermalEN.CPUTemp != nil {
			values["temperature"] = round1(*thermalEN.CPUTemp)
		}
		s.automation.Evaluate(values, now)
	}

	s.mu.Lock()
	s.overview = overview
	s.processes = processes
	s.thermal_[i18n.EN] = thermalEN
	s.thermal_[i18n.FA] = thermalFA
	s.network_[i18n.EN] = networkEN
	s.network_[i18n.FA] = networkFA
	s.history.Add(now, point, cores, networkStats.DownloadBps, networkStats.UploadBps)
	persist := s.persist
	s.mu.Unlock()

	if persist != nil {
		var temp *float64
		if thermalEN.CPUTemp != nil {
			value := *thermalEN.CPUTemp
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
	// The collector gathers the WMI facts once and renders every supported
	// language from them, so calling it per language costs nothing extra here.
	specs := make(map[i18n.Lang]types.HardwareInfo, len(supportedLanguages))
	for _, language := range supportedLanguages {
		specs[language] = s.hardware.CollectLang(language)
	}

	s.mu.Lock()
	s.specs = specs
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

// Hardware returns the cached specification sheet in the requested language.
func (s *Sampler) Hardware(lang string) types.HardwareInfo {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	specs, ok := s.specs[language]
	s.mu.RUnlock()

	if !ok {
		specs = s.hardware.CollectLang(language)
		s.mu.Lock()
		s.specs[language] = specs
		s.mu.Unlock()
	}
	return specs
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
// result immediately. The error text is already written for display, in the
// language the caller is showing.
func (s *Sampler) KillProcess(pid int32, lang string) error {
	err := s.process.KillProcessLang(pid, i18n.Normalize(lang))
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

// Diagnosis returns the latest detective result in the requested language.
func (s *Sampler) Diagnosis(lang string) types.Diagnosis {
	language := i18n.Normalize(lang)
	s.mu.RLock()
	diagnosis := s.diagnosis[language]
	s.mu.RUnlock()

	// Before the first insight pass, run one on demand so the page is never
	// empty on a fresh launch.
	if diagnosis.RulesRun == 0 {
		diagnosis = s.detective.DiagnoseLang(s.buildInput(language), language)
		s.mu.Lock()
		s.diagnosis[language] = diagnosis
		s.mu.Unlock()
	}
	return diagnosis
}

// Bottleneck returns the latest bottleneck verdict in the requested language.
func (s *Sampler) Bottleneck(lang string) types.BottleneckVerdict {
	language := i18n.Normalize(lang)
	s.mu.RLock()
	verdict := s.bottleneck[language]
	s.mu.RUnlock()

	if verdict.SamplesUsed == 0 {
		verdict = DetectBottleneckLang(s.buildInput(language), language)
		s.mu.Lock()
		s.bottleneck[language] = verdict
		s.mu.Unlock()
	}
	return verdict
}

// Health returns the latest health report in the requested language.
func (s *Sampler) Health(lang string) types.HealthReport {
	language := i18n.Normalize(lang)
	s.mu.RLock()
	report := s.health[language]
	s.mu.RUnlock()

	if report.At == 0 {
		var history []types.HealthPoint
		if s.store != nil {
			if points, err := s.store.RecentHealth(48); err == nil {
				history = points
			}
		}
		report = ScoreHealthLang(s.buildInput(language), history, language)
		s.mu.Lock()
		s.health[language] = report
		s.mu.Unlock()
	}
	return report
}

// Thermal returns the latest thermal state in the requested language.
func (s *Sampler) Thermal(lang string) types.ThermalState {
	language := i18n.Normalize(lang)
	s.mu.RLock()
	state := s.thermal_[language]
	s.mu.RUnlock()

	if state.At == 0 {
		state = s.thermal.StateLang(language)
	}
	return state
}

// NetworkDetail returns the latest network payload in the requested language.
func (s *Sampler) NetworkDetail(lang string) types.NetworkDetectivePayload {
	language := i18n.Normalize(lang)
	s.mu.RLock()
	payload := s.network_[language]
	overview := s.overview
	processes := s.processes
	s.mu.RUnlock()

	if payload.At == 0 {
		payload = s.netdetect.CollectLang(overview, processes, language)
		payload.History = s.Traffic("15m")
	}
	return payload
}

// Fingerprints returns the application profiles in the requested language.
func (s *Sampler) Fingerprints(lang string) types.AppFingerprintPayload {
	return s.finger.SnapshotLang(i18n.Normalize(lang))
}

// Leaks returns the current leak analysis in the requested language.
func (s *Sampler) Leaks(lang string) types.LeakReport {
	language := i18n.Normalize(lang)
	s.mu.RLock()
	report := s.leaks[language]
	s.mu.RUnlock()

	if report.At == 0 {
		report = s.finger.LeaksLang(language)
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
func (s *Sampler) TimelineStats(lang string) types.TimelineStats {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	st := s.store
	s.mu.RUnlock()

	stats := types.TimelineStats{
		Retention: i18n.T(language, "timeline.retention", nil),
	}
	if st == nil {
		stats.LastError = i18n.T(language, "timeline.noStorage", nil)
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
		stats.Coverage = i18n.T(language, "timeline.coverage.samples",
			i18n.Args("n", dbStats.SampleCount))
	} else {
		stats.Coverage = i18n.T(language, "timeline.coverage.none", nil)
	}
	return stats
}

// StorageStats returns database statistics for the settings page.
func (s *Sampler) StorageStats(lang string) store.Stats {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	st := s.store
	s.mu.RUnlock()

	if st == nil {
		return store.Stats{LastError: i18n.T(language, "timeline.noStorage", nil)}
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
	for _, language := range supportedLanguages {
		s.leaks[language] = types.LeakReport{
			At:            time.Now().Unix(),
			Enabled:       s.finger.Enabled(),
			ThresholdMB:   s.finger.Threshold(),
			WindowMinutes: int(leakMinWindowMin),
			Note:          i18n.T(language, "leaks.cleared", nil),
		}
		health := s.health[language]
		health.History = nil
		s.health[language] = health
	}
	s.leakAt = time.Now()
	s.mu.Unlock()

	return nil
}

// Profiles returns the performance profile page in the requested language.
func (s *Sampler) Profiles(lang string) types.ProfilePayload {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{
			At:        time.Now().Unix(),
			ApplyNote: i18n.T(language, "profiles.unavailable", nil),
		}
	}
	return manager.PayloadLang(language)
}

// ApplyProfile switches to a named profile.
func (s *Sampler) ApplyProfile(id, lang string) types.ProfilePayload {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{At: time.Now().Unix(), ApplyNote: i18n.T(language, "profiles.unavailable", nil)}
	}
	return manager.ApplyLang(id, language)
}

// RestoreProfile returns to the plan recorded before any profile change.
func (s *Sampler) RestoreProfile(lang string) types.ProfilePayload {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{At: time.Now().Unix(), ApplyNote: i18n.T(language, "profiles.unavailable", nil)}
	}
	return manager.RestoreLang(language)
}

// ForgetProfileBaseline clears the saved plan.
func (s *Sampler) ForgetProfileBaseline(lang string) types.ProfilePayload {
	language := i18n.Normalize(lang)

	s.mu.RLock()
	manager := s.profiles
	s.mu.RUnlock()

	if manager == nil {
		return types.ProfilePayload{At: time.Now().Unix()}
	}
	return manager.ForgetBaselineLang(language)
}

// SetLeakTracking turns the fingerprint and leak watcher on or off.
func (s *Sampler) SetLeakTracking(enabled bool, lang string) types.LeakReport {
	s.finger.SetEnabled(enabled)
	return s.finger.LeaksLang(i18n.Normalize(lang))
}

// SetLeakThreshold adjusts the alert threshold in megabytes.
func (s *Sampler) SetLeakThreshold(mb float64, lang string) types.LeakReport {
	s.finger.SetThreshold(mb)
	return s.finger.LeaksLang(i18n.Normalize(lang))
}

// ─── Tool accessors: devices and automation ────────────────────────────────

// Drivers returns the cached device and driver report, refreshing it when the
// five-minute window has elapsed.
func (s *Sampler) Drivers() types.DriverReport {
	s.mu.RLock()
	collector := s.drivers
	s.mu.RUnlock()

	if collector == nil {
		return types.DriverReport{At: time.Now().Unix(), Devices: []types.DriverDevice{}}
	}
	return collector.Collect()
}

// Automation returns the rules, the alert history and the live values the rules
// are evaluated against.
func (s *Sampler) Automation() types.AutomationState {
	s.mu.RLock()
	engine := s.automation
	s.mu.RUnlock()

	if engine == nil {
		return types.AutomationState{At: time.Now().Unix(), Values: map[string]float64{}}
	}
	return engine.State()
}

// SaveAutomationRule validates, stores and returns the updated rule set.
func (s *Sampler) SaveAutomationRule(rule types.AutomationRule) types.AutomationState {
	s.mu.RLock()
	engine := s.automation
	s.mu.RUnlock()

	if engine == nil {
		return types.AutomationState{At: time.Now().Unix()}
	}
	return engine.SaveRule(rule)
}

// DeleteAutomationRule removes one rule.
func (s *Sampler) DeleteAutomationRule(id string) types.AutomationState {
	s.mu.RLock()
	engine := s.automation
	s.mu.RUnlock()

	if engine == nil {
		return types.AutomationState{At: time.Now().Unix()}
	}
	return engine.DeleteRule(id)
}

// ClearAutomationAlerts empties the alert history.
func (s *Sampler) ClearAutomationAlerts() types.AutomationState {
	s.mu.RLock()
	engine := s.automation
	s.mu.RUnlock()

	if engine == nil {
		return types.AutomationState{At: time.Now().Unix()}
	}
	return engine.ClearAlerts()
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
