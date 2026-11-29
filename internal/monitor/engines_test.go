package monitor

import (
	"testing"
	"time"

	"droidscope/internal/types"
)

// sampleInput builds an input with a configurable recent history so the rules
// can be exercised without a live machine.
func sampleInput() Input {
	now := time.Now()
	overview := types.Overview{
		Timestamp: now.UnixMilli(),
		CPU: types.CPUStats{
			Usage: 12, Model: "Test CPU", Cores: 8, Threads: 16,
			BaseMHz: 2000, CurrentMHz: 2400, ProcessCount: 200, ThreadCount: 3000,
		},
		Memory: types.MemoryStats{
			Total: 16 << 30, Used: 8 << 30, Available: 8 << 30, UsedPercent: 50,
			Committed: 9 << 30, CommitLimit: 20 << 30,
		},
		Storage: types.StorageStats{
			TotalBytes: 500 << 30, UsedBytes: 200 << 30, UsedPercent: 40,
			Drives: []types.DriveInfo{
				{Name: "System", Mount: "C:", Used: 200, Total: 500, Health: "Healthy", IsSystem: true, FileSystem: "NTFS"},
			},
		},
		Network: types.NetStats{
			DownloadBps: 1024, UploadBps: 512,
			Adapters: []types.AdapterInfo{{Name: "Wi-Fi", Active: true, LinkMbps: 300}},
		},
		System: types.SystemInfo{Hostname: "TEST", UptimeSec: 3600, GPU: []string{"Test GPU"}},
	}

	history := make([]types.MetricPoint, 30)
	for index := range history {
		history[index] = types.MetricPoint{CPU: 12, Memory: 50, Disk: 10, Network: 0.01}
	}

	return Input{
		At:       now,
		Overview: overview,
		History:  history,
	}
}

func TestDetectiveCleanSystem(t *testing.T) {
	diagnosis := newDetective().Diagnose(sampleInput())

	if !diagnosis.Healthy {
		t.Fatalf("expected a healthy verdict, got %d findings: %v",
			len(diagnosis.Findings), diagnosis.Findings)
	}
	if diagnosis.RulesRun != len(allRules()) {
		t.Fatalf("expected %d rules run, got %d", len(allRules()), diagnosis.RulesRun)
	}
	if diagnosis.Headline == "" {
		t.Fatal("headline must not be empty")
	}
}

func TestDetectiveFlagsSustainedCPU(t *testing.T) {
	input := sampleInput()
	input.Overview.CPU.Usage = 97
	for index := range input.History {
		input.History[index].CPU = 96
	}

	diagnosis := newDetective().Diagnose(input)
	found := false
	for _, finding := range diagnosis.Findings {
		if finding.Severity == "critical" && contains(finding.Title, "busy") {
			found = true
			if len(finding.Evidence) == 0 {
				t.Error("a finding must carry evidence")
			}
			if finding.Advice == "" {
				t.Error("a finding must carry advice")
			}
		}
	}
	if !found {
		t.Fatalf("expected a critical CPU finding, got %v", titles(diagnosis.Findings))
	}
}

// A single busy instant must not be enough: the rule needs sustained load.
func TestDetectiveIgnoresSingleSpike(t *testing.T) {
	input := sampleInput()
	input.Overview.CPU.Usage = 99
	// History stays at 12%.

	diagnosis := newDetective().Diagnose(input)
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "consistently busy") {
			t.Fatalf("a single spike produced a sustained-load finding: %s", finding.Title)
		}
	}
}

func TestDetectiveFlagsMemoryPressure(t *testing.T) {
	input := sampleInput()
	input.Overview.Memory.UsedPercent = 96
	input.Overview.Memory.Available = 512 << 20
	for index := range input.History {
		input.History[index].Memory = 95
	}

	diagnosis := newDetective().Diagnose(input)
	found := false
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "Memory is") && finding.Severity == "critical" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a critical memory finding, got %v", titles(diagnosis.Findings))
	}
}

func TestDetectiveFlagsFullDrive(t *testing.T) {
	input := sampleInput()
	input.Overview.Storage.Drives = []types.DriveInfo{
		{Name: "System", Mount: "C:", Used: 490, Total: 500, Health: "Healthy", IsSystem: true},
	}

	diagnosis := newDetective().Diagnose(input)
	found := false
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "full") && finding.Severity == "critical" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a critical full-drive finding, got %v", titles(diagnosis.Findings))
	}
}

func TestDetectiveFlagsUnhealthyDrive(t *testing.T) {
	input := sampleInput()
	input.Overview.Storage.Drives[0].Health = "Unhealthy"

	diagnosis := newDetective().Diagnose(input)
	found := false
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "health") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a drive-health finding, got %v", titles(diagnosis.Findings))
	}
}

func TestDetectiveNoThermalSensorIsNotAFinding(t *testing.T) {
	input := sampleInput()
	// Thermal state with no sensor at all.
	input.Thermal = types.ThermalState{Available: false}

	diagnosis := newDetective().Diagnose(input)
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "temperature") || contains(finding.Title, "throttl") {
			t.Fatalf("missing sensor produced a thermal finding: %s", finding.Title)
		}
	}
}

func TestDetectiveThermalThrottle(t *testing.T) {
	input := sampleInput()
	hot := 96.0
	input.Thermal = types.ThermalState{
		Available:    true,
		CPUTemp:      &hot,
		PeakTemp:     &hot,
		Throttling:   true,
		ThrottleNote: "Clocked down",
		Pressure:     "critical",
	}

	diagnosis := newDetective().Diagnose(input)
	var hasTemp, hasThrottle bool
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "temperature") {
			hasTemp = true
		}
		if contains(finding.Title, "throttl") {
			hasThrottle = true
		}
	}
	if !hasTemp || !hasThrottle {
		t.Fatalf("expected both thermal findings, got %v", titles(diagnosis.Findings))
	}
}

func TestDetectiveLeakFinding(t *testing.T) {
	input := sampleInput()
	input.Leaks = types.LeakReport{
		Suspects: []types.LeakSuspect{
			{
				Name: "leaky.exe", Confidence: "high", GrowthMB: 120,
				Evidence: []string{"grew from 100 to 220 MB"},
				Advice:   "restart it",
			},
		},
	}

	diagnosis := newDetective().Diagnose(input)
	found := false
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "leaky") {
			found = true
			if finding.Severity != "warning" {
				t.Errorf("high-confidence leak should be a warning, got %s", finding.Severity)
			}
		}
	}
	if !found {
		t.Fatalf("expected a leak finding, got %v", titles(diagnosis.Findings))
	}
}

func TestDetectiveLowConfidenceLeakIsNotReported(t *testing.T) {
	input := sampleInput()
	input.Leaks = types.LeakReport{
		Suspects: []types.LeakSuspect{{Name: "maybe.exe", Confidence: "low", GrowthMB: 30}},
	}

	diagnosis := newDetective().Diagnose(input)
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "maybe") {
			t.Fatal("a low-confidence suspect should not reach the detective")
		}
	}
}

func TestDetectiveNoNetworkAdapter(t *testing.T) {
	input := sampleInput()
	input.Overview.Network.Adapters = []types.AdapterInfo{{Name: "Wi-Fi", Active: false}}

	diagnosis := newDetective().Diagnose(input)
	found := false
	for _, finding := range diagnosis.Findings {
		if contains(finding.Title, "No network adapter") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a no-adapter finding, got %v", titles(diagnosis.Findings))
	}
}

// ─── Bottleneck ────────────────────────────────────────────────────────────

func TestBottleneckNeedsHistory(t *testing.T) {
	input := sampleInput()
	input.History = input.History[:3]

	verdict := DetectBottleneck(input)
	if verdict.Confidence != "none" {
		t.Fatalf("expected confidence none with 3 samples, got %s", verdict.Confidence)
	}
	if verdict.Primary != "unknown" {
		t.Fatalf("expected primary unknown, got %s", verdict.Primary)
	}
}

func TestBottleneckHealthySystemHasNoBottleneck(t *testing.T) {
	verdict := DetectBottleneck(sampleInput())

	if verdict.Primary != "none" {
		t.Fatalf("expected no bottleneck on a healthy system, got %s (%s)",
			verdict.Primary, verdict.Explanation)
	}
	if verdict.Confidence != "high" {
		t.Fatalf("expected high confidence, got %s", verdict.Confidence)
	}
}

func TestBottleneckIdentifiesDisk(t *testing.T) {
	input := sampleInput()
	input.Overview.Storage.BusyPercent = 98
	for index := range input.History {
		input.History[index].Disk = 97
	}

	verdict := DetectBottleneck(input)
	if verdict.Primary != "Disk" {
		t.Fatalf("expected Disk, got %s (%s)", verdict.Primary, verdict.Explanation)
	}
	if verdict.Confidence != "high" {
		t.Fatalf("expected high confidence, got %s", verdict.Confidence)
	}
	if len(verdict.Advice) == 0 {
		t.Fatal("a bottleneck must come with advice")
	}
}

func TestBottleneckIdentifiesCPU(t *testing.T) {
	input := sampleInput()
	input.Overview.CPU.Usage = 99
	input.Overview.CPU.QueueLength = 30
	for index := range input.History {
		input.History[index].CPU = 98
	}

	verdict := DetectBottleneck(input)
	if verdict.Primary != "CPU" {
		t.Fatalf("expected CPU, got %s (%s)", verdict.Primary, verdict.Explanation)
	}
}

func TestBottleneckIdentifiesMemory(t *testing.T) {
	input := sampleInput()
	input.Overview.Memory.UsedPercent = 97
	input.Overview.Memory.Available = 200 << 20
	for index := range input.History {
		input.History[index].Memory = 96
	}

	verdict := DetectBottleneck(input)
	if verdict.Primary != "Memory" {
		t.Fatalf("expected Memory, got %s (%s)", verdict.Primary, verdict.Explanation)
	}
}

// GPU has no documented utilisation counter, so it must never be named.
func TestBottleneckNeverNamesGPU(t *testing.T) {
	verdict := DetectBottleneck(sampleInput())

	for _, signal := range verdict.Signals {
		if signal.Name == "GPU" && signal.Available {
			t.Fatal("GPU must not be reported as available without a counter")
		}
	}
	if verdict.Primary == "GPU" {
		t.Fatal("GPU must never be the primary bottleneck")
	}
}

// ─── Health ────────────────────────────────────────────────────────────────

func TestHealthHealthySystem(t *testing.T) {
	report := ScoreHealth(sampleInput(), nil)

	if report.Score < 90 {
		t.Fatalf("expected a high score on a healthy system, got %d (%v)",
			report.Score, report.TopIssues)
	}
	if report.Grade != "Excellent" {
		t.Fatalf("expected Excellent, got %s", report.Grade)
	}
	// No thermal sensor in sampleInput, so that category must be unavailable.
	var thermal *types.HealthCategory
	for index := range report.Categories {
		if report.Categories[index].Key == "thermal" {
			thermal = &report.Categories[index]
		}
	}
	if thermal == nil {
		t.Fatal("thermal category must always be present")
	}
	if thermal.Available {
		t.Fatal("thermal must be unavailable when no sensor responded")
	}
}

func TestHealthMissingSensorDoesNotLowerScore(t *testing.T) {
	withSensor := sampleInput()
	hot := 55.0
	withSensor.Thermal = types.ThermalState{
		Available: true, CPUTemp: &hot, PeakTemp: &hot, Pressure: "cool",
	}

	withoutSensor := sampleInput()
	withoutSensor.Thermal = types.ThermalState{Available: false}

	a := ScoreHealth(withSensor, nil)
	b := ScoreHealth(withoutSensor, nil)

	// A missing sensor must not be scored as a zero; the two scores should be
	// close because the weight is redistributed rather than lost.
	delta := a.Score - b.Score
	if delta < 0 {
		delta = -delta
	}
	if delta > 12 {
		t.Fatalf("missing sensor changed the score by %d points (%d vs %d)",
			delta, a.Score, b.Score)
	}
	if b.Confidence == "high" {
		t.Fatalf("confidence should drop when a category is missing, got %s", b.Confidence)
	}
}

func TestHealthScoreIsBounded(t *testing.T) {
	input := sampleInput()
	// Push everything to the worst possible state.
	input.Overview.Memory.UsedPercent = 100
	input.Overview.Memory.Available = 0
	input.Overview.Memory.Committed = input.Overview.Memory.CommitLimit
	input.Overview.Storage.Drives[0].Used = 500
	input.Overview.Storage.Drives[0].Health = "Unhealthy"
	for index := range input.History {
		input.History[index].CPU = 100
		input.History[index].Memory = 100
		input.History[index].Disk = 100
	}
	input.Overview.CPU.QueueLength = 100
	input.Overview.System.UptimeSec = 90 * 86400
	hot := 100.0
	input.Thermal = types.ThermalState{Available: true, CPUTemp: &hot, PeakTemp: &hot, Throttling: true}

	report := ScoreHealth(input, nil)
	if report.Score < 0 || report.Score > 100 {
		t.Fatalf("score out of range: %d", report.Score)
	}
	for _, category := range report.Categories {
		if category.Score < 0 || category.Score > 100 {
			t.Fatalf("category %s out of range: %d", category.Key, category.Score)
		}
	}
	if len(report.TopIssues) == 0 {
		t.Fatal("a poor score must explain itself")
	}
	if len(report.Advice) == 0 {
		t.Fatal("a poor score must come with advice")
	}
}

// ─── Leak detection ────────────────────────────────────────────────────────

func TestLinearFitDetectsSteadyGrowth(t *testing.T) {
	base := time.Now().Unix()
	samples := make([]types.AppSample, 10)
	for index := range samples {
		samples[index] = types.AppSample{
			At:     base + int64(index*60),
			Memory: 100 + float64(index)*10,
		}
	}

	slope, rSquared := linearFit(samples)
	// 10 MB per 60 seconds.
	expected := 10.0 / 60.0
	if slope < expected*0.99 || slope > expected*1.01 {
		t.Fatalf("expected slope %.4f, got %.4f", expected, slope)
	}
	if rSquared < 0.99 {
		t.Fatalf("a perfect line should have R² near 1, got %.3f", rSquared)
	}
}

func TestLinearFitFlatIsNotALeak(t *testing.T) {
	base := time.Now().Unix()
	samples := make([]types.AppSample, 10)
	for index := range samples {
		samples[index] = types.AppSample{At: base + int64(index*60), Memory: 100}
	}

	slope, _ := linearFit(samples)
	if slope > 0.001 {
		t.Fatalf("a flat series must have zero slope, got %.4f", slope)
	}
}

func TestLeakDetectorFindsGrowingProcess(t *testing.T) {
	finger := NewFingerprinter()
	start := time.Now()

	// Ten samples, two minutes apart, growing 30 MB each time.
	for step := 0; step < 10; step++ {
		at := start.Add(time.Duration(step) * 2 * time.Minute)
		finger.Collect([]types.ProcessInfo{
			{Name: "leaky.exe", PID: 100, CPU: 1, Memory: 100 + float64(step)*30},
			{Name: "stable.exe", PID: 200, CPU: 1, Memory: 50},
		}, at)
	}

	report := finger.Leaks()
	if len(report.Suspects) == 0 {
		t.Fatal("expected a leak suspect")
	}

	suspect := report.Suspects[0]
	if suspect.Name != "leaky.exe" {
		t.Fatalf("expected leaky.exe, got %s", suspect.Name)
	}
	if suspect.GrowthMB < 200 {
		t.Fatalf("expected at least 200 MB growth, got %.1f", suspect.GrowthMB)
	}
	if len(suspect.Evidence) == 0 {
		t.Fatal("a leak suspect must carry evidence")
	}
	if suspect.Confidence == "low" {
		t.Fatalf("a perfectly linear leak should not be low confidence")
	}

	// The stable process must not be flagged.
	for _, candidate := range report.Suspects {
		if candidate.Name == "stable.exe" {
			t.Fatal("a flat process was reported as a leak")
		}
	}
}

func TestLeakDetectorIgnoresSpike(t *testing.T) {
	finger := NewFingerprinter()
	start := time.Now()

	// Mostly flat with one spike: not a leak.
	for step := 0; step < 10; step++ {
		memory := 100.0
		if step == 5 {
			memory = 400
		}
		at := start.Add(time.Duration(step) * 2 * time.Minute)
		finger.Collect([]types.ProcessInfo{
			{Name: "spiky.exe", PID: 100, CPU: 1, Memory: memory},
		}, at)
	}

	report := finger.Leaks()
	for _, suspect := range report.Suspects {
		if suspect.Name == "spiky.exe" {
			t.Fatal("a single spike was reported as a leak")
		}
	}
}

func TestLeakDetectorRespectsThreshold(t *testing.T) {
	finger := NewFingerprinter()
	finger.SetThreshold(500)
	start := time.Now()

	for step := 0; step < 10; step++ {
		at := start.Add(time.Duration(step) * 2 * time.Minute)
		finger.Collect([]types.ProcessInfo{
			{Name: "small.exe", PID: 100, CPU: 1, Memory: 100 + float64(step)*20},
		}, at)
	}

	report := finger.Leaks()
	if len(report.Suspects) != 0 {
		t.Fatalf("growth below the threshold must not be reported, got %d", len(report.Suspects))
	}
}

func TestFingerprintProfilesApplications(t *testing.T) {
	finger := NewFingerprinter()
	start := time.Now()

	for step := 0; step < 5; step++ {
		at := start.Add(time.Duration(step) * 2 * time.Minute)
		finger.Collect([]types.ProcessInfo{
			{Name: "Chrome.exe", PID: 100, CPU: 10, Memory: 500, Threads: 30, Handles: 900},
		}, at)
	}

	payload := finger.Snapshot()
	if len(payload.Apps) != 1 {
		t.Fatalf("expected one profile, got %d", len(payload.Apps))
	}

	app := payload.Apps[0]
	if app.Name != "chrome.exe" {
		t.Fatalf("expected a normalised lowercase name, got %s", app.Name)
	}
	if app.Category != "Browser" {
		t.Fatalf("expected Browser category, got %s", app.Category)
	}
	if app.Samples != 5 {
		t.Fatalf("expected 5 samples, got %d", app.Samples)
	}
	if app.CPUAvg != 10 {
		t.Fatalf("expected CPU average 10, got %.1f", app.CPUAvg)
	}
	if app.MemPeak != 500 {
		t.Fatalf("expected memory peak 500, got %.1f", app.MemPeak)
	}
}

func TestFingerprintSingleSampleIsNotAProfile(t *testing.T) {
	finger := NewFingerprinter()
	finger.Collect([]types.ProcessInfo{{Name: "once.exe", PID: 1, Memory: 10}}, time.Now())

	payload := finger.Snapshot()
	if len(payload.Apps) != 0 {
		t.Fatalf("one sample must not produce a profile, got %d", len(payload.Apps))
	}
}

func TestFingerprintDisabled(t *testing.T) {
	finger := NewFingerprinter()
	finger.SetEnabled(false)

	start := time.Now()
	for step := 0; step < 5; step++ {
		finger.Collect([]types.ProcessInfo{
			{Name: "app.exe", PID: 1, Memory: 100},
		}, start.Add(time.Duration(step)*time.Minute))
	}

	if len(finger.Snapshot().Apps) != 0 {
		t.Fatal("a disabled fingerprinter must not record profiles")
	}

	report := finger.Leaks()
	if report.Enabled {
		t.Fatal("report should say tracking is disabled")
	}
	if len(report.Suspects) != 0 {
		t.Fatal("a disabled tracker must not report suspects")
	}
}

// A browser runs many processes under one name. Each collection must produce
// one sample for that application, with the resources summed, not one sample
// per process.
func TestFingerprintAggregatesMultiProcessApps(t *testing.T) {
	finger := NewFingerprinter()
	start := time.Now()

	// Fifteen Chrome processes plus one other app, as on a real desktop.
	processes := make([]types.ProcessInfo, 0, 16)
	for index := 0; index < 15; index++ {
		processes = append(processes, types.ProcessInfo{
			Name: "chrome.exe", PID: int32(1000 + index),
			CPU: 1, Memory: 40, Threads: 10, Handles: 200,
		})
	}
	processes = append(processes, types.ProcessInfo{
		Name: "notepad.exe", PID: 5000, CPU: 2, Memory: 20,
	})

	for step := 0; step < 3; step++ {
		finger.Collect(processes, start.Add(time.Duration(step)*2*time.Minute))
	}

	payload := finger.Snapshot()
	if len(payload.Apps) != 2 {
		t.Fatalf("expected 2 applications, got %d", len(payload.Apps))
	}

	var chrome *types.AppProfile
	for index := range payload.Apps {
		if payload.Apps[index].Name == "chrome.exe" {
			chrome = &payload.Apps[index]
		}
	}
	if chrome == nil {
		t.Fatal("chrome.exe missing from the profiles")
	}

	// Three collections, so three samples — not forty-five.
	if chrome.Samples != 3 {
		t.Fatalf("expected 3 samples for 3 collections, got %d", chrome.Samples)
	}
	if len(chrome.History) != 3 {
		t.Fatalf("expected 3 history points, got %d", len(chrome.History))
	}

	// One run, not fifteen.
	if chrome.Runs != 1 {
		t.Fatalf("expected 1 run, got %d", chrome.Runs)
	}

	// Memory is the sum across instances: 15 x 40 MB.
	if chrome.MemLast != 600 {
		t.Fatalf("expected 600 MB summed across instances, got %.1f", chrome.MemLast)
	}
	if chrome.MemPeak != 600 {
		t.Fatalf("expected peak 600 MB, got %.1f", chrome.MemPeak)
	}
	if chrome.CPUAvg != 15 {
		t.Fatalf("expected 15%% summed CPU, got %.1f", chrome.CPUAvg)
	}
}

// An app that stops and starts again is a new run.
func TestFingerprintCountsNewRuns(t *testing.T) {
	finger := NewFingerprinter()
	start := time.Now()

	withApp := []types.ProcessInfo{{Name: "app.exe", PID: 100, Memory: 50}}
	without := []types.ProcessInfo{{Name: "other.exe", PID: 200, Memory: 10}}

	finger.Collect(withApp, start)
	finger.Collect(without, start.Add(2*time.Minute))
	finger.Collect(withApp, start.Add(4*time.Minute))
	finger.Collect(without, start.Add(6*time.Minute))
	finger.Collect(withApp, start.Add(8*time.Minute))

	for _, app := range finger.Snapshot().Apps {
		if app.Name != "app.exe" {
			continue
		}
		if app.Runs != 3 {
			t.Fatalf("expected 3 runs across the stop-start cycle, got %d", app.Runs)
		}
		return
	}
	t.Fatal("app.exe missing from the profiles")
}

// ─── Helpers ───────────────────────────────────────────────────────────────

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for index := 0; index+len(needle) <= len(haystack); index++ {
		if haystack[index:index+len(needle)] == needle {
			return index
		}
	}
	return -1
}

func titles(findings []types.Finding) []string {
	result := make([]string, 0, len(findings))
	for _, finding := range findings {
		result = append(result, finding.Title)
	}
	return result
}
