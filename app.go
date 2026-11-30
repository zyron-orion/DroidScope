package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/monitor"
	"droidscope/internal/report"
	"droidscope/internal/store"
	"droidscope/internal/types"
)

// App is the only type bound to the frontend. Every method returns a complete,
// already-typed value so the UI never has to assemble a reading from parts.
type App struct {
	ctx     context.Context
	cancel  context.CancelFunc
	sampler *monitor.Sampler

	store     *store.Store
	storeErr  string
	startOnce sync.Once

	reportMu   sync.Mutex
	lastReport types.ReportResult

	// lang is the interface language the user picked. The engines render every
	// supported language ahead of time; this only selects which rendering the
	// bound methods return, so no call has to carry it.
	lang atomic.Value
}

func NewApp(version string, build string, elevated bool) *App {
	app := &App{
		sampler: monitor.NewSampler(version, build, elevated),
	}
	app.lang.Store(i18n.EN)
	return app
}

// SetLanguage selects the language the engines' prose is returned in. It is a
// display setting only: stored findings and the PDF report stay English.
func (a *App) SetLanguage(lang string) {
	a.lang.Store(i18n.Normalize(lang))
}

func (a *App) language() string {
	if value, ok := a.lang.Load().(i18n.Lang); ok {
		return string(value)
	}
	return string(i18n.EN)
}

// startup runs before the window is shown. Priming every collector takes about
// two seconds because WMI has to open a connection and a few classes are slow on
// first use, so the sampler starts on its own goroutine: the window paints
// immediately and the first snapshot arrives a moment later.
//
// The database opens on the same goroutine for the same reason. If it fails the
// app keeps running with in-memory history and reports the reason, because a
// missing database must not stop live monitoring.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	samplerCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel

	a.startOnce.Do(func() {
		go func() {
			if st, err := store.Open(); err != nil {
				a.storeErr = err.Error()
			} else {
				a.store = st
				a.sampler.AttachStore(st)
			}
			a.sampler.Start(samplerCtx)
		}()
	})
}

func (a *App) shutdown(ctx context.Context) {
	if a.cancel != nil {
		a.cancel()
	}

	// The sampler closes the database after its writer drains, so it must go
	// first.
	a.sampler.Close()
}

// ─── Live data ─────────────────────────────────────────────────────────────

// GetOverview returns every live reading in one call. The UI polls this on a
// single timer instead of calling one method per panel, which keeps the number
// of cross-boundary calls constant no matter how many pages are open.
func (a *App) GetOverview() types.Overview {
	return a.sampler.Overview()
}

// GetProcesses returns the full process table.
func (a *App) GetProcesses() []types.ProcessInfo {
	return a.sampler.Processes()
}

// GetMetrics returns the in-memory load history for a chart range.
func (a *App) GetMetrics(rangeID string, core int) []types.MetricPoint {
	return a.sampler.Metrics(rangeID, core)
}

// GetTraffic returns the in-memory network history for a chart range.
func (a *App) GetTraffic(rangeID string) []types.NetworkPoint {
	return a.sampler.Traffic(rangeID)
}

// GetHardware returns the cached specification sheet.
func (a *App) GetHardware() types.HardwareInfo {
	return a.sampler.Hardware(a.language())
}

// KillProcess terminates a process by PID. The returned string is empty on
// success and holds a display-ready message on failure.
func (a *App) KillProcess(pid int32) string {
	if pid <= 0 {
		return i18n.T(i18n.Normalize(a.language()), "app.invalidPid", nil)
	}

	if err := a.sampler.KillProcess(pid, a.language()); err != nil {
		return err.Error()
	}
	return ""
}

// GetAppInfo describes the running build for the About page.
func (a *App) GetAppInfo() types.AppInfo {
	return a.sampler.App()
}

// ─── 1. System Detective ───────────────────────────────────────────────────

// GetDiagnosis runs the rule engine over the current sample.
func (a *App) GetDiagnosis() types.Diagnosis {
	return a.sampler.Diagnosis(a.language())
}

// ─── 2. Performance Timeline ───────────────────────────────────────────────

// GetTimeline returns stored history for a range such as "1h" or "30d".
func (a *App) GetTimeline(rangeID string) []types.TimelinePoint {
	return a.sampler.Timeline(rangeID)
}

// GetTimelineStats describes what history is stored and where.
func (a *App) GetTimelineStats() types.TimelineStats {
	return a.sampler.TimelineStats(a.language())
}

// ClearHistory deletes every stored sample and profile.
func (a *App) ClearHistory() string {
	if err := a.sampler.PurgeHistory(); err != nil {
		return err.Error()
	}
	return ""
}

// ─── 3. App Behavior Fingerprint ───────────────────────────────────────────

// GetAppFingerprints returns the per-application resource profiles.
func (a *App) GetAppFingerprints() types.AppFingerprintPayload {
	return a.sampler.Fingerprints(a.language())
}

// ─── 4. Thermal Intelligence ───────────────────────────────────────────────

// GetThermal returns the thermal state and the probe log.
func (a *App) GetThermal() types.ThermalState {
	return a.sampler.Thermal(a.language())
}

// ─── 5. Network Detective ──────────────────────────────────────────────────

// GetNetworkDetail returns per-process attribution and the socket table.
func (a *App) GetNetworkDetail() types.NetworkDetectivePayload {
	return a.sampler.NetworkDetail(a.language())
}

// ─── 6. Bottleneck Detector ────────────────────────────────────────────────

// GetBottleneck returns the current bottleneck verdict.
func (a *App) GetBottleneck() types.BottleneckVerdict {
	return a.sampler.Bottleneck(a.language())
}

// ─── 7. Resource Leak Watcher ──────────────────────────────────────────────

// GetLeaks returns the leak analysis.
func (a *App) GetLeaks() types.LeakReport {
	return a.sampler.Leaks(a.language())
}

// SetLeakTracking turns leak tracking on or off.
func (a *App) SetLeakTracking(enabled bool) types.LeakReport {
	return a.sampler.SetLeakTracking(enabled, a.language())
}

// SetLeakThreshold sets the alert threshold in megabytes.
func (a *App) SetLeakThreshold(mb float64) types.LeakReport {
	return a.sampler.SetLeakThreshold(mb, a.language())
}

// ─── 8. Smart Performance Profiles ─────────────────────────────────────────

// GetProfiles returns the available profiles and the current power plan.
func (a *App) GetProfiles() types.ProfilePayload {
	return a.sampler.Profiles(a.language())
}

// ApplyProfile switches Windows to the profile's power plan.
func (a *App) ApplyProfile(id string) types.ProfilePayload {
	return a.sampler.ApplyProfile(id, a.language())
}

// RestoreProfile returns to the plan recorded before any change.
func (a *App) RestoreProfile() types.ProfilePayload {
	return a.sampler.RestoreProfile(a.language())
}

// ─── 9. System Health Score ────────────────────────────────────────────────

// GetHealth returns the scored health report.
func (a *App) GetHealth() types.HealthReport {
	return a.sampler.Health(a.language())
}

// ─── 10. Diagnostic Report ─────────────────────────────────────────────────

// GenerateReport writes a PDF report. An empty path uses the default location
// under Documents.
func (a *App) GenerateReport(options types.ReportOptions, path string) types.ReportResult {
	a.reportMu.Lock()
	defer a.reportMu.Unlock()

	if path == "" {
		defaultPath, err := report.DefaultPath()
		if err != nil {
			return types.ReportResult{Error: err.Error()}
		}
		path = defaultPath
	}

	data := report.Data{
		Generated:  time.Now(),
		App:        a.sampler.App(),
		Overview:   a.sampler.Overview(),
		Hardware:   a.sampler.Hardware(a.language()),
		Processes:  a.sampler.Processes(),
		Diagnosis:  a.sampler.Diagnosis(a.language()),
		Bottleneck: a.sampler.Bottleneck(a.language()),
		Health:     a.sampler.Health(a.language()),
		Thermal:    a.sampler.Thermal(a.language()),
		Network:    a.sampler.NetworkDetail(a.language()),
		Apps:       a.sampler.Fingerprints(a.language()).Apps,
		Timeline:   a.sampler.Timeline("24h"),
		Leaks:      a.sampler.Leaks(a.language()),
	}

	stats := a.sampler.StorageStats(a.language())
	data.StorePath = stats.Path
	data.StoreSize = stats.SizeBytes
	data.SampleCount = stats.SampleCount

	result, err := report.Generate(data, report.Options{
		IncludeTimeline: options.IncludeTimeline,
		IncludeApps:     options.IncludeApps,
		IncludeThermal:  options.IncludeThermal,
		IncludeNetwork:  options.IncludeNetwork,
		IncludeHealth:   options.IncludeHealth,
		IncludeProcs:    options.IncludeProcs,
	}, path, i18n.Normalize(a.language()))

	if err != nil {
		return types.ReportResult{Error: err.Error()}
	}
	a.lastReport = result
	return result
}

// DefaultReportPath returns where a report would be written, so the UI can show
// the destination before generating.
func (a *App) DefaultReportPath() string {
	path, err := report.DefaultPath()
	if err != nil {
		return ""
	}
	return path
}

// OpenReportFolder reveals the report in Explorer. Uses the shell so it works
// without any extra dependency.
func (a *App) OpenReportFolder() string {
	a.reportMu.Lock()
	path := a.lastReport.Path
	a.reportMu.Unlock()

	if path == "" {
		defaultPath, err := report.DefaultPath()
		if err != nil {
			return err.Error()
		}
		path = defaultPath
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err.Error()
	}
	return openInExplorer(dir)
}

// ─── Diagnostics about DroidScope itself ───────────────────────────────────

// GetSelfUsage reports DroidScope's own CPU, memory and handle count.
func (a *App) GetSelfUsage() types.SelfUsage {
	return a.sampler.SelfUsage()
}

// GetStorageStats returns database statistics.
func (a *App) GetStorageStats() store.Stats {
	stats := a.sampler.StorageStats(a.language())
	if stats.Path == "" && a.storeErr != "" {
		stats.LastError = i18n.T(i18n.Normalize(a.language()), "storage.unavailable",
			i18n.Args("detail", a.storeErr))
	}
	return stats
}

// ─── 11. Smart Disk Analyzer ───────────────────────────────────────────────

// ScanDisk analyses one folder tree on demand. It is read-only: DroidScope
// never deletes, moves or modifies a file here.
func (a *App) ScanDisk(root string) types.DiskScan {
	root = strings.TrimSpace(root)
	if root == "" {
		if home, err := os.UserHomeDir(); err == nil {
			root = home
		}
	}
	return monitor.ScanDisk(root)
}

// OpenPath reveals a file or folder in Explorer, the only action a scan result
// offers.
func (a *App) OpenPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "no path given"
	}
	if _, err := os.Stat(path); err != nil {
		return err.Error()
	}
	return openInExplorer(path)
}

// ─── 12. Driver & Device Intelligence ──────────────────────────────────────

// GetDrivers returns the cached device tree with the driver state of each
// device. The query costs a couple of seconds, so it is cached for five
// minutes.
func (a *App) GetDrivers() types.DriverReport {
	return a.sampler.Drivers()
}

// ─── 13. Smart Automation Rules ────────────────────────────────────────────

// GetAutomation returns the rules, the alert history and the live values.
func (a *App) GetAutomation() types.AutomationState {
	return a.sampler.Automation()
}

// SaveAutomationRule creates or updates one rule.
func (a *App) SaveAutomationRule(rule types.AutomationRule) types.AutomationState {
	return a.sampler.SaveAutomationRule(rule)
}

// DeleteAutomationRule removes one rule.
func (a *App) DeleteAutomationRule(id string) types.AutomationState {
	return a.sampler.DeleteAutomationRule(id)
}

// ClearAutomationAlerts empties the alert history.
func (a *App) ClearAutomationAlerts() types.AutomationState {
	return a.sampler.ClearAutomationAlerts()
}
