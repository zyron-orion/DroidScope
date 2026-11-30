package monitor

import (
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const (
	// How often the process table is folded into the per-application profiles.
	// This is driven by the leak loop, which must stay tight enough to see a
	// leak develop; aggregating a few hundred processes costs well under a
	// millisecond, so half a minute is affordable.
	fingerprintInterval = 30 * time.Second

	// How many samples of one application are kept for its chart. At the
	// interval above this is two hours of history.
	fingerprintHistory = 240

	// A leak is only reported when memory grew by at least this much, over at
	// least this long, monotonically enough to not be ordinary caching.
	leakMinGrowthMB  = 24.0
	leakMinWindowMin = 6.0
	leakMinSamples   = 4

	// Growth is measured against the best-fit line, so a single spike does not
	// look like a leak. This is the R² needed to call it steady growth.
	leakMinRSquared = 0.55
)

// appTrack is the in-memory working set for one executable.
type appTrack struct {
	name      string
	firstSeen time.Time
	lastSeen  time.Time
	cpuSum    float64
	cpuPeak   float64
	cpuCount  int
	memSum    float64
	memPeak   float64
	memFirst  float64
	memLast   float64
	diskRead  uint64
	diskWrite uint64
	samples   int
	runs      int
	lastPID   int32
	seenAt    time.Time
	// running is set on every collection for names present in the process
	// table. A transition from false to true is a new run of the application.
	running bool

	history []types.AppSample
	// Growing window used by the leak detector, independent of the chart
	// history so a long-running app still has its recent shape.
	leakWindow []types.AppSample
}

// Fingerprinter builds per-application resource profiles and watches for
// memory that only ever grows.
type Fingerprinter struct {
	mu      sync.RWMutex
	apps    map[string]*appTrack
	enabled bool
	lastErr error

	// Cumulative disk bytes per process, used to turn the kernel's monotonic
	// counters into per-app totals without re-reading every process each tick.
	diskSeen map[int32]winapi.ProcessIO

	thresholdMB float64
}

func NewFingerprinter() *Fingerprinter {
	return &Fingerprinter{
		apps:        map[string]*appTrack{},
		diskSeen:    map[int32]winapi.ProcessIO{},
		enabled:     true,
		thresholdMB: leakMinGrowthMB,
	}
}

// SetEnabled turns tracking on or off from the settings page.
func (f *Fingerprinter) SetEnabled(enabled bool) {
	f.mu.Lock()
	f.enabled = enabled
	f.mu.Unlock()
}

// SetThreshold adjusts the leak alert threshold in megabytes.
func (f *Fingerprinter) SetThreshold(mb float64) {
	if mb < 1 {
		mb = 1
	}
	f.mu.Lock()
	f.thresholdMB = mb
	f.mu.Unlock()
}

// Threshold reports the current leak threshold.
func (f *Fingerprinter) Threshold() float64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.thresholdMB
}

// Enabled reports whether tracking is active.
func (f *Fingerprinter) Enabled() bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.enabled
}

// Collect folds the current process list into the profiles. Called from the
// sampler's slow loop, never per tick.
//
// An "application" is a name, not a PID: Chrome runs a dozen processes, and
// counting each one separately would report fifteen samples and fifteen runs per
// collection. So the processes sharing a name are summed into a single sample,
// which is also what a user means by "Chrome is using 2 GB".
func (f *Fingerprinter) Collect(processes []types.ProcessInfo, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if !f.enabled {
		return
	}

	type group struct {
		cpu     float64
		memory  float64
		threads int32
		handles int32
		count   int
		// pid is the largest instance, which is the one worth naming: it is what
		// a user would end from the process manager.
		pid     int32
		largest float64
	}

	groups := make(map[string]*group, len(processes))
	order := make([]string, 0, len(processes))

	for _, process := range processes {
		name := normalizeAppName(process.Name)
		if name == "" {
			continue
		}

		current, ok := groups[name]
		if !ok {
			current = &group{pid: process.PID, largest: -1}
			groups[name] = current
			order = append(order, name)
		}

		current.cpu += process.CPU
		current.memory += process.Memory
		current.threads += process.Threads
		current.handles += process.Handles
		current.count++

		if process.Memory > current.largest {
			current.largest = process.Memory
			current.pid = process.PID
		}
	}

	for _, name := range order {
		group := groups[name]

		track, exists := f.apps[name]
		if !exists {
			track = &appTrack{name: name, firstSeen: now, memFirst: group.memory}
			f.apps[name] = track
		} else if !track.running {
			// It was not running at the last collection, so this is a new run.
			track.runs++
		}

		track.running = true
		track.lastPID = group.pid
		track.lastSeen = now
		track.seenAt = now

		track.cpuSum += group.cpu
		track.cpuCount++
		if group.cpu > track.cpuPeak {
			track.cpuPeak = group.cpu
		}
		track.memSum += group.memory
		if group.memory > track.memPeak {
			track.memPeak = group.memory
		}
		track.memLast = group.memory
		track.samples++

		sample := types.AppSample{
			At:      now.Unix(),
			CPU:     round2(group.cpu),
			Memory:  round2(group.memory),
			Threads: group.threads,
			Handles: group.handles,
		}

		track.history = append(track.history, sample)
		if len(track.history) > fingerprintHistory {
			track.history = track.history[len(track.history)-fingerprintHistory:]
		}
		track.leakWindow = append(track.leakWindow, sample)
		if len(track.leakWindow) > fingerprintHistory {
			track.leakWindow = track.leakWindow[len(track.leakWindow)-fingerprintHistory:]
		}
	}

	// Processes that vanished keep their profile: that history is the point of
	// a fingerprint. They are simply no longer marked running.
	for name, track := range f.apps {
		if _, ok := groups[name]; !ok {
			track.running = false
			if now.Sub(track.seenAt) > 3*fingerprintInterval {
				track.lastPID = 0
			}
		}
	}

	// Disk counters: only for processes we could open. A denial is normal and
	// must not be reported as an error.
	f.collectDisk(processes)
}

// collectDisk adds each process's cumulative I/O to its application total. The
// counters reset when a process exits, so the delta is taken against the last
// value seen for that PID and clamped at zero.
func (f *Fingerprinter) collectDisk(processes []types.ProcessInfo) {
	seen := make(map[int32]winapi.ProcessIO, len(processes))

	for _, process := range processes {
		counter, err := winapi.ProcessIOFor(process.PID)
		if err != nil {
			continue
		}
		seen[process.PID] = counter

		previous, ok := f.diskSeen[process.PID]
		if !ok {
			continue
		}

		readDelta := int64(counter.ReadBytes) - int64(previous.ReadBytes)
		writeDelta := int64(counter.WriteBytes) - int64(previous.WriteBytes)
		if readDelta < 0 {
			readDelta = 0
		}
		if writeDelta < 0 {
			writeDelta = 0
		}

		if name := normalizeAppName(process.Name); name != "" {
			if track, exists := f.apps[name]; exists {
				track.diskRead = addSaturating(track.diskRead, uint64(readDelta))
				track.diskWrite = addSaturating(track.diskWrite, uint64(writeDelta))
			}
		}
	}

	f.diskSeen = seen
}

func addSaturating(base, delta uint64) uint64 {
	sum := base + delta
	if sum < base {
		return math.MaxUint64
	}
	return sum
}

// Snapshot returns the current profiles, ordered by memory peak, in English.
// The interface calls SnapshotLang with the language the user chose; staying
// English by default keeps the API and the PDF report independent of a UI
// setting.
func (f *Fingerprinter) Snapshot() types.AppFingerprintPayload {
	return f.SnapshotLang(i18n.EN)
}

// SnapshotLang returns the current profiles, ordered by memory peak, with the
// page note in the requested language. Only apps that have been seen at least
// twice are included: one sample is not a profile.
//
// Application names, PIDs and the category and trend identifiers are not
// translated: the interface maps those to its own labels.
func (f *Fingerprinter) SnapshotLang(lang i18n.Lang) types.AppFingerprintPayload {
	f.mu.RLock()
	defer f.mu.RUnlock()

	apps := make([]types.AppProfile, 0, len(f.apps))
	now := time.Now()

	for _, track := range f.apps {
		if track.samples < 2 {
			continue
		}

		profile := types.AppProfile{
			Name:      track.name,
			FirstSeen: track.firstSeen.Unix(),
			LastSeen:  track.lastSeen.Unix(),
			CPUPeak:   round2(track.cpuPeak),
			MemPeak:   round2(track.memPeak),
			MemFirst:  round2(track.memFirst),
			MemLast:   round2(track.memLast),
			DiskRead:  track.diskRead,
			DiskWrite: track.diskWrite,
			Samples:   track.samples,
			Runs:      track.runs + 1,
			LastPID:   track.lastPID,
			Running:   track.lastPID != 0 && now.Sub(track.seenAt) < 3*fingerprintInterval,
			Trend:     appTrend(track),
			Category:  classifyApp(track.name),
			History:   append([]types.AppSample(nil), track.history...),
		}

		if track.cpuCount > 0 {
			profile.CPUAvg = round2(track.cpuSum / float64(track.cpuCount))
		}
		if track.samples > 0 {
			profile.MemAvg = round2(track.memSum / float64(track.samples))
		}
		apps = append(apps, profile)
	}

	sort.Slice(apps, func(i, j int) bool {
		if apps[i].Running != apps[j].Running {
			return apps[i].Running
		}
		return apps[i].MemPeak > apps[j].MemPeak
	})

	return types.AppFingerprintPayload{
		Apps:        apps,
		Tracked:     len(apps),
		WindowHours: int(fingerprintHistory * fingerprintInterval / time.Hour),
		Note:        i18n.T(lang, "apps.note", nil),
	}
}

// Reset forgets every profile. Used when the user clears history, so the page
// stops showing applications that are no longer recorded anywhere.
func (f *Fingerprinter) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.apps = make(map[string]*appTrack)
}

// Seed loads profiles saved by a previous session. They are marked not running
// until the process table confirms them, so a stale entry cannot look live.
func (f *Fingerprinter) Seed(apps []types.AppProfile) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, app := range apps {
		name := normalizeAppName(app.Name)
		if name == "" {
			continue
		}
		if _, exists := f.apps[name]; exists {
			continue
		}

		f.apps[name] = &appTrack{
			name:      name,
			firstSeen: time.Unix(app.FirstSeen, 0),
			lastSeen:  time.Unix(app.LastSeen, 0),
			cpuSum:    app.CPUAvg,
			cpuPeak:   app.CPUPeak,
			cpuCount:  1,
			memSum:    app.MemAvg,
			memPeak:   app.MemPeak,
			memFirst:  app.MemFirst,
			memLast:   app.MemLast,
			diskRead:  app.DiskRead,
			diskWrite: app.DiskWrite,
			samples:   app.Samples,
			runs:      app.Runs - 1,
			lastPID:   0,
		}
	}
}

// appTrend compares the recent half of the history with the earlier half.
func appTrend(track *appTrack) string {
	if len(track.history) < 4 {
		return "new"
	}

	half := len(track.history) / 2
	var early, late float64
	for _, sample := range track.history[:half] {
		early += sample.Memory
	}
	for _, sample := range track.history[half:] {
		late += sample.Memory
	}
	early /= float64(half)
	late /= float64(len(track.history) - half)

	if early <= 0 {
		return "new"
	}
	change := (late - early) / early * 100

	switch {
	case change > 8:
		return "rising"
	case change < -8:
		return "falling"
	default:
		return "steady"
	}
}

// classifyApp labels an executable by role. This is a naming heuristic, shown
// as a hint, never as a measurement.
func classifyApp(name string) string {
	lower := strings.ToLower(name)

	browsers := []string{"chrome", "msedge", "firefox", "brave", "opera", "vivaldi", "iexplore"}
	for _, match := range browsers {
		if strings.Contains(lower, match) {
			return "Browser"
		}
	}

	development := []string{"code", "devenv", "goland", "idea", "pycharm", "webstorm", "rider", "clion", "sublime", "notepad++", "vim", "emacs", "cursor", "zed"}
	for _, match := range development {
		if strings.Contains(lower, match) {
			return "Development"
		}
	}

	if strings.Contains(lower, "node") || strings.Contains(lower, "python") ||
		strings.Contains(lower, "java") || strings.Contains(lower, "dotnet") ||
		strings.Contains(lower, "go.exe") || strings.Contains(lower, "ruby") {
		return "Runtime"
	}

	games := []string{"steam", "epicgames", "battle.net", "riot", "minecraft", "gta", "cs2", "valorant", "fortnite"}
	for _, match := range games {
		if strings.Contains(lower, match) {
			return "Game"
		}
	}

	media := []string{"vlc", "spotify", "mpc", "foobar", "obs", "audacity", "photoshop", "illustrator", "premiere", "davinci", "figma", "blender"}
	for _, match := range media {
		if strings.Contains(lower, match) {
			return "Media"
		}
	}

	communication := []string{"discord", "slack", "teams", "zoom", "skype", "telegram", "whatsapp", "signal"}
	for _, match := range communication {
		if strings.Contains(lower, match) {
			return "Communication"
		}
	}

	security := []string{"defender", "msmpeng", "avast", "avira", "kaspersky", "bitdefender", "norton", "malwarebytes", "eset"}
	for _, match := range security {
		if strings.Contains(lower, match) {
			return "Security"
		}
	}

	system := []string{"system", "svchost", "csrss", "wininit", "winlogon", "services", "lsass", "smss", "dwm", "explorer", "registry", "fontdrvhost", "runtimebroker", "searchhost", "sihost", "taskhostw", "conhost", "dllhost", "spoolsv", "ctfmon"}
	for _, match := range system {
		if strings.Contains(lower, match) {
			return "Windows"
		}
	}

	return "Application"
}

// normalizeAppName lowercases the executable name so two versions of the same
// binary do not get separate profiles.
func normalizeAppName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	lower := strings.ToLower(name)
	// A bare "." or a name that is only an extension is noise from the kernel
	// table, not an application.
	if lower == "." || strings.HasPrefix(lower, ".") {
		return ""
	}
	return lower
}

// Leaks analyses the tracked windows and returns processes whose memory grew
// steadily, in English. It deliberately says "possible" — a rising working set
// is evidence, not proof.
func (f *Fingerprinter) Leaks() types.LeakReport {
	return f.LeaksLang(i18n.EN)
}

// LeaksLang analyses the tracked windows and returns processes whose memory grew
// steadily, with every sentence in the requested language.
//
// Only the prose is translated. Executable names, PIDs and the confidence
// identifier stay as they are: the interface maps "high", "medium" and "low" to
// its own labels, and a process name is data, not wording.
func (f *Fingerprinter) LeaksLang(lang i18n.Lang) types.LeakReport {
	f.mu.RLock()
	defer f.mu.RUnlock()

	report := types.LeakReport{
		At:            time.Now().Unix(),
		Enabled:       f.enabled,
		ThresholdMB:   round1(f.thresholdMB),
		WindowMinutes: int(leakMinWindowMin),
		Note:          i18n.T(lang, "leaks.note", nil),
	}

	if !f.enabled {
		report.Note = i18n.T(lang, "leaks.note.disabled", nil)
		return report
	}

	suspects := make([]types.LeakSuspect, 0, 8)
	tracked := 0
	var totalGrowth float64

	for _, track := range f.apps {
		if len(track.leakWindow) < leakMinSamples {
			continue
		}
		tracked++

		window := track.leakWindow
		first := window[0]
		last := window[len(window)-1]
		durationMin := float64(last.At-first.At) / 60
		if durationMin < leakMinWindowMin {
			continue
		}

		growth := last.Memory - first.Memory
		if growth < f.thresholdMB {
			continue
		}

		slope, rSquared := linearFit(window)
		if rSquared < leakMinRSquared {
			continue
		}

		// A process that grew but also dropped sharply is behaving like a
		// cache, not a leak. Require most samples to be above the start.
		above := 0
		for _, sample := range window[1:] {
			if sample.Memory >= first.Memory {
				above++
			}
		}
		if float64(above)/float64(len(window)-1) < 0.75 {
			continue
		}

		growthPct := 0.0
		if first.Memory > 0 {
			growthPct = growth / first.Memory * 100
		}

		confidence := "low"
		switch {
		case rSquared >= 0.8 && growth >= f.thresholdMB*2:
			confidence = "high"
		case rSquared >= 0.65:
			confidence = "medium"
		}

		history := window
		if len(history) > 60 {
			history = history[len(history)-60:]
		}

		suspects = append(suspects, types.LeakSuspect{
			Name:          track.name,
			PID:           track.lastPID,
			FirstMB:       round2(first.Memory),
			CurrentMB:     round2(last.Memory),
			GrowthMB:      round2(growth),
			GrowthPct:     round2(growthPct),
			SlopeMBPerMin: round2(slope * 60),
			DurationMin:   round1(durationMin),
			Samples:       len(window),
			Confidence:    confidence,
			History:       append([]types.AppSample(nil), history...),
			Evidence: []string{
				i18n.T(lang, "leaks.evidence1", i18n.Args(
					"from", i18n.Fixed(first.Memory, 1),
					"to", i18n.Fixed(last.Memory, 1),
					"minutes", i18n.Fixed(durationMin, 0))),
				i18n.T(lang, "leaks.evidence2", i18n.Args(
					"rate", i18n.Fixed(slope*60, 2),
					"r2", i18n.Fixed(rSquared, 2))),
				i18n.T(lang, "leaks.evidence3", i18n.Args(
					"above", above, "total", len(window)-1)),
			},
			Advice: i18n.T(lang, "leaks.suspect.advice", nil),
		})
		totalGrowth += growth
	}

	sort.Slice(suspects, func(i, j int) bool {
		return suspects[i].GrowthMB > suspects[j].GrowthMB
	})

	report.Suspects = suspects
	report.Tracked = tracked
	report.TotalGrowthMB = round1(totalGrowth)
	return report
}

// linearFit returns the slope in MB per second and the coefficient of
// determination for memory over time.
func linearFit(samples []types.AppSample) (float64, float64) {
	n := float64(len(samples))
	if n < 2 {
		return 0, 0
	}

	base := samples[0].At
	var sumX, sumY, sumXY, sumXX, sumYY float64

	for _, sample := range samples {
		x := float64(sample.At - base)
		y := sample.Memory
		sumX += x
		sumY += y
		sumXY += x * y
		sumXX += x * x
		sumYY += y * y
	}

	denominator := n*sumXX - sumX*sumX
	if denominator == 0 {
		return 0, 0
	}
	slope := (n*sumXY - sumX*sumY) / denominator

	// R² = (n*Σxy - ΣxΣy)² / ((nΣx² - (Σx)²)(nΣy² - (Σy)²))
	yDenominator := n*sumYY - sumY*sumY
	if yDenominator == 0 {
		return slope, 0
	}
	numerator := n*sumXY - sumX*sumY
	rSquared := (numerator * numerator) / (denominator * yDenominator)

	if rSquared < 0 {
		rSquared = 0
	}
	if rSquared > 1 {
		rSquared = 1
	}
	return slope, rSquared
}

// Flush writes the app profiles to the database so fingerprints survive a
// restart. Called on shutdown and periodically.
func (f *Fingerprinter) Flush(store AppStore) error {
	if store == nil {
		return nil
	}

	f.mu.RLock()
	apps := make([]types.AppProfile, 0, len(f.apps))
	for _, track := range f.apps {
		if track.samples < 2 {
			continue
		}
		profile := types.AppProfile{
			Name:      track.name,
			FirstSeen: track.firstSeen.Unix(),
			LastSeen:  track.lastSeen.Unix(),
			CPUPeak:   round2(track.cpuPeak),
			MemPeak:   round2(track.memPeak),
			MemFirst:  round2(track.memFirst),
			MemLast:   round2(track.memLast),
			DiskRead:  track.diskRead,
			DiskWrite: track.diskWrite,
			Samples:   track.samples,
			Runs:      track.runs + 1,
			LastPID:   track.lastPID,
			History:   append([]types.AppSample(nil), track.history...),
		}
		if track.cpuCount > 0 {
			profile.CPUAvg = round2(track.cpuSum / float64(track.cpuCount))
		}
		if track.samples > 0 {
			profile.MemAvg = round2(track.memSum / float64(track.samples))
		}
		apps = append(apps, profile)
	}
	f.mu.RUnlock()

	return store.SaveApps(apps)
}

// AppStore is the persistence surface the fingerprinter needs. Declared here so
// the monitor package does not depend on the store's concrete type.
type AppStore interface {
	SaveApps([]types.AppProfile) error
}
