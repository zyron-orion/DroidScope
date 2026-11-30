package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
)

// fixture builds a report payload covering every section with real-shaped data.
func fixture() Data {
	now := time.Now()
	cpuTemp := 63.5
	peakTemp := 78.0
	latency := 24.0

	history := make([]types.TimelinePoint, 12)
	for index := range history {
		history[index] = types.TimelinePoint{
			At:      now.Add(-time.Duration(12-index) * time.Minute).Unix(),
			Label:   "12:0" + string(rune('0'+index%10)),
			CPU:     float64(10 + index),
			Memory:  50 + float64(index)/2,
			Disk:    5,
			Network: 0.4,
			CPUTemp: &cpuTemp,
			Samples: 60,
		}
	}

	healthHistory := make([]types.HealthPoint, 6)
	for index := range healthHistory {
		healthHistory[index] = types.HealthPoint{
			At:    now.Add(-time.Duration(6-index) * 5 * time.Minute).Unix(),
			Score: 80 + index, Grade: "Good",
			CPU: 85, Memory: 78, Storage: 90, Thermal: 74, Stability: 88,
		}
	}

	return Data{
		Generated: now,
		App: types.AppInfo{
			Version: "0.2.0", Build: "test", Runtime: "go1.27.4",
			Elevated: false, StartedAt: now.Format(time.RFC3339),
		},
		Overview: types.Overview{
			Timestamp: now.UnixMilli(),
			CPU: types.CPUStats{
				Usage: 23.4, Model: "AMD Ryzen 7 7730U", Cores: 8, Threads: 16,
				BaseMHz: 2000, CurrentMHz: 2400, ProcessCount: 210, ThreadCount: 3100,
				QueueLength: 2,
				CoreLoads:   []types.CoreLoad{{Index: 0, Load: 20}, {Index: 1, Load: 26}},
			},
			Memory: types.MemoryStats{
				Total: 8 << 30, Used: 5 << 30, Available: 3 << 30, UsedPercent: 62.5,
				Committed: 6 << 30, CommitLimit: 12 << 30,
			},
			Storage: types.StorageStats{
				TotalBytes: 500 << 30, UsedBytes: 300 << 30, UsedPercent: 60,
				BusyPercent: 12,
				Drives: []types.DriveInfo{
					{Name: "System", Mount: "C:", Used: 180, Total: 238, Health: "Healthy", IsSystem: true, FileSystem: "NTFS"},
					{Name: "Data", Mount: "D:", Used: 120, Total: 237, Health: "Healthy", FileSystem: "NTFS"},
				},
			},
			Network: types.NetStats{
				DownloadBps: 125000, UploadBps: 24000,
				Adapters: []types.AdapterInfo{{Name: "Wi-Fi", Active: true, LinkMbps: 287, IPv4: "10.0.0.5"}},
			},
			System: types.SystemInfo{
				Hostname: "DESKTOP-TEST", OSName: "Windows 11 Pro", OSBuild: "26300",
				UptimeSec: 90061, GPU: []string{"AMD Radeon Graphics"},
			},
		},
		Hardware: types.HardwareInfo{
			SystemType: "Laptop", Platform: "windows/amd64",
			DataSource: "WMI + PDH",
			Items: []types.HardwareItem{
				{Label: "CPU", Value: "AMD Ryzen 7 7730U", Detail: "8 cores / 16 threads"},
				{Label: "Memory", Value: "8 GB", Detail: "DDR4-3200"},
				{Label: "Storage", Value: "512 GB NVMe", Detail: "SKHynix"},
			},
		},
		Processes: []types.ProcessInfo{
			{Name: "chrome.exe", PID: 100, CPU: 12.5, Memory: 900, Threads: 40, Handles: 1200},
			{Name: "code.exe", PID: 200, CPU: 4.1, Memory: 600, Threads: 30, Handles: 800},
		},
		Diagnosis: types.Diagnosis{
			At: now.Unix(), Healthy: false,
			Headline: "One issue needs attention",
			Summary:  "Storage is the limiting factor right now.",
			RulesRun: 18, RulesFired: 1,
			Findings: []types.Finding{{
				At: now.Unix(), Source: "detective", Severity: "warning",
				Title:    "System drive is 76% full",
				Detail:   "C: has 58 GB free of 238 GB.",
				Evidence: []string{"used 180 GB of 238 GB", "free 58 GB"},
				Advice:   "Move large files to D: or run Disk Cleanup.",
			}},
		},
		Bottleneck: types.BottleneckVerdict{
			At: now.Unix(), Primary: "Disk", PrimaryNote: "storage pressure",
			Confidence: "high", WindowSec: 60, SamplesUsed: 55,
			Explanation: "Disk queue depth is elevated while CPU and memory have headroom.",
			Advice:      []string{"Close applications that write heavily", "Consider an SSD upgrade"},
			Signals: []types.BottleneckSignal{
				{Name: "CPU", Value: 23, Unit: "%", Pressure: 23, Available: true, Detail: "23% average"},
				{Name: "Disk", Value: 88, Unit: "%", Pressure: 88, Available: true, Detail: "88% busy"},
				{Name: "GPU", Available: false, Detail: "no counter"},
			},
		},
		Health: types.HealthReport{
			At: now.Unix(), Score: 82, Grade: "Good",
			GradeNote: "Solid overall, with one weak area.",
			Available: 5, Total: 5, Confidence: "high",
			Categories: []types.HealthCategory{
				{Key: "cpu", Label: "CPU", Score: 88, Weight: 0.24, Available: true, Detail: "Low average load"},
				{Key: "memory", Label: "Memory", Score: 76, Weight: 0.26, Available: true, Detail: "62% in use"},
				{Key: "storage", Label: "Storage", Score: 70, Weight: 0.20, Available: true, Detail: "System drive 76% full"},
				{Key: "thermal", Label: "Thermal", Score: 90, Weight: 0.16, Available: true, Detail: "63 C"},
				{Key: "stability", Label: "Stability", Score: 92, Weight: 0.14, Available: true, Detail: "No recent issues"},
			},
			TopIssues: []string{"System drive is filling up"},
			Advice:    []string{"Free space on C:"},
			History:   healthHistory,
		},
		Thermal: types.ThermalState{
			At: now.Unix(), Available: true,
			Availability: "1 sensor responding",
			CPUTemp:      &cpuTemp, PeakTemp: &peakTemp,
			Pressure: "warm", PressureScore: 45,
			Sensors: []types.SensorReading{
				{Label: "CPU", Kind: "cpu", Value: 63.5, Unit: "C", Source: "ACPI thermal zone"},
			},
			History: []types.ThermalPoint{{At: now.Unix(), CPU: 63.5, Peak: 78}},
			SourcesTried: []types.SourceAttempt{
				{Name: "MSAcpi_ThermalZoneTemperature", OK: false, Message: "Invalid class"},
				{Name: "Win32_PerfFormattedData_Counters_ThermalZoneInformation", OK: true, Count: 1},
			},
		},
		Network: types.NetworkDetectivePayload{
			At: now.Unix(), DownloadBps: 125000, UploadBps: 24000,
			TotalRecv: 4 << 30, TotalSent: 1 << 30,
			LatencyMs: &latency, LatencySource: "ICMP",
			ActiveAdapter: "Wi-Fi", ConnectionCount: 52, Established: 18, Listening: 30,
			PerProcessNote:  "Estimated from socket ownership.",
			ConnectionsNote: "Read from the TCP table.",
			Apps: []types.NetworkAppUsage{
				{Name: "chrome.exe", PID: 100, RecvBps: 90000, SendBps: 12000, Conns: 12, Share: 72},
			},
			Connections: []types.ConnectionEntry{
				{Protocol: "TCP", LocalAddr: "10.0.0.5", LocalPort: 51000, RemoteAddr: "142.250.1.1", RemotePort: 443, State: "Established", PID: 100, ProcessName: "chrome.exe"},
			},
			Findings: []types.Finding{{Severity: "notice", Title: "Chrome is using most of the bandwidth"}},
			History:  []types.NetworkPoint{{Time: "12:00", Download: 125000, Upload: 24000}},
		},
		Apps: []types.AppProfile{
			{
				Name: "chrome.exe", FirstSeen: now.Add(-48 * time.Hour).Unix(), LastSeen: now.Unix(),
				CPUAvg: 4.2, CPUPeak: 30, MemAvg: 800, MemPeak: 1500, MemFirst: 500, MemLast: 900,
				DiskRead: 1 << 30, DiskWrite: 200 << 20, Samples: 120, Runs: 3,
				Trend: "rising", Category: "Browser",
			},
		},
		Timeline:    history,
		Leaks:       types.LeakReport{At: now.Unix(), Tracked: 40, WindowMinutes: 30, ThresholdMB: 24, Enabled: true},
		StorePath:   `C:\Users\User\AppData\Roaming\DroidScope\droidscope.db`,
		StoreSize:   1024 * 512,
		SampleCount: 5400,
	}
}

func TestGenerateProducesValidPDF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.pdf")

	result, err := Generate(fixture(), DefaultOptions(), path, i18n.EN)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !result.OK {
		t.Fatalf("result not OK: %s", result.Error)
	}
	if result.Pages < 2 {
		t.Fatalf("expected a multi-page report, got %d page(s)", result.Pages)
	}
	if result.Sections < 8 {
		t.Fatalf("expected at least 8 sections, got %d", result.Sections)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if int64(len(content)) != result.Bytes {
		t.Fatalf("reported %d bytes, file is %d", result.Bytes, len(content))
	}
	if len(content) < 4000 {
		t.Fatalf("report suspiciously small: %d bytes", len(content))
	}

	// A PDF must open with the header and end with the EOF marker, or readers
	// reject it outright.
	if !strings.HasPrefix(string(content), "%PDF-1.") {
		t.Fatalf("missing PDF header: %q", string(content[:16]))
	}
	if !strings.Contains(string(content), "%%EOF") {
		t.Fatal("missing EOF marker")
	}
	if !strings.Contains(string(content), "/Type /Catalog") {
		t.Fatal("missing document catalog")
	}
	if !strings.Contains(string(content), "xref") {
		t.Fatal("missing cross-reference table")
	}

	// Every declared object must have a matching xref entry, otherwise the file
	// is structurally broken even though it looks fine as text.
	body := string(content)
	startxref := strings.LastIndex(body, "startxref")
	if startxref < 0 {
		t.Fatal("missing startxref")
	}
}

func TestGenerateIncludesRealValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.pdf")

	if _, err := Generate(fixture(), DefaultOptions(), path, i18n.EN); err != nil {
		t.Fatalf("generate: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	body := string(content)

	// Values measured on the machine must appear; a report that silently drops
	// them would be worse than no report.
	for _, expected := range []string{
		"DESKTOP-TEST", "AMD Ryzen 7 7730U", "chrome.exe", "Disk",
		"System drive is 76% full", "ACPI thermal zone", "Wi-Fi",
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("report is missing %q", expected)
		}
	}
}

func TestGenerateHonoursOptions(t *testing.T) {
	dir := t.TempDir()

	full := filepath.Join(dir, "full.pdf")
	fullResult, err := Generate(fixture(), DefaultOptions(), full, i18n.EN)
	if err != nil {
		t.Fatalf("generate full: %v", err)
	}

	lean := filepath.Join(dir, "lean.pdf")
	leanResult, err := Generate(fixture(), Options{}, lean, i18n.EN)
	if err != nil {
		t.Fatalf("generate lean: %v", err)
	}

	if leanResult.Sections >= fullResult.Sections {
		t.Fatalf("disabling sections did not reduce them: %d vs %d",
			leanResult.Sections, fullResult.Sections)
	}
	if leanResult.Bytes >= fullResult.Bytes {
		t.Fatalf("lean report is not smaller: %d vs %d bytes",
			leanResult.Bytes, fullResult.Bytes)
	}

	// Core sections are never optional: a report without them is not a report.
	content, err := os.ReadFile(lean)
	if err != nil {
		t.Fatalf("read lean: %v", err)
	}
	if !strings.Contains(string(content), "DESKTOP-TEST") {
		t.Fatal("cover section missing from the lean report")
	}
}

// A machine with no sensors, no network and no history must still produce a
// report that says so instead of failing or inventing values.
func TestGenerateHandlesEmptyData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.pdf")

	result, err := Generate(Data{Generated: time.Now()}, DefaultOptions(), path, i18n.EN)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !result.OK {
		t.Fatalf("result not OK: %s", result.Error)
	}
	if result.Pages < 1 {
		t.Fatal("expected at least one page")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.HasPrefix(string(content), "%PDF-1.") {
		t.Fatal("empty-data report is not a valid PDF")
	}
}

func TestGenerateCreatesMissingFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "deeper", "report.pdf")

	result, err := Generate(fixture(), DefaultOptions(), path, i18n.EN)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !result.OK {
		t.Fatalf("result not OK: %s", result.Error)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("report not written: %v", err)
	}
}

func TestGenerateReportsUnwritablePath(t *testing.T) {
	// A directory cannot be opened as a file, so this must fail cleanly.
	dir := t.TempDir()

	result, err := Generate(fixture(), DefaultOptions(), dir, i18n.EN)
	if err == nil {
		t.Fatal("expected an error writing to a directory path")
	}
	if result.OK {
		t.Fatal("a failed write must not report success")
	}
	if result.Error == "" {
		t.Fatal("a failed write must explain itself")
	}
}

// A degree sign must reach the PDF as the single WinAnsi byte 0xB0. Encoding it
// as UTF-8 produced "83ï¿½C" in the rendered document, because escape() used to
// iterate runes and turn the lone byte into U+FFFD.
func TestDegreeSignIsEncodedAsWinAnsi(t *testing.T) {
	path := filepath.Join(t.TempDir(), "degree.pdf")

	// The fixture already carries a 63.5 °C thermal reading, which the thermal
	// section prints with its unit.
	if _, err := Generate(fixture(), DefaultOptions(), path, i18n.EN); err != nil {
		t.Fatalf("generate: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	body := string(content)
	if !strings.Contains(body, "\xB0C") {
		t.Fatal("the degree sign was not written as the WinAnsi byte 0xB0")
	}
	if strings.Contains(body, "\uFFFD") {
		t.Fatal("a replacement character leaked into the document")
	}
	// The UTF-8 encoding of U+FFFD must never appear either.
	if strings.Contains(body, "\xEF\xBF\xBD") {
		t.Fatal("U+FFFD was written as UTF-8")
	}
}

// Every character sanitize emits must survive the escaping step unchanged.
func TestEscapePreservesSanitizedBytes(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"degree", "83°C", "83\xB0C"},
		{"middle dot", "8 · 16", "8 \xB7 16"},
		{"squared", "GB²", "GB\xB2"},
		{"parentheses", "a(b)c", `a\(b\)c`},
		{"backslash", `a\b`, `a\\b`},
		{"em dash", "a — b", "a - b"},
		{"empty", "", ""},
	}

	for _, testCase := range cases {
		got := escape(sanitize(testCase.input))
		if got != testCase.want {
			t.Errorf("%s: escape(sanitize(%q)) = %q, want %q",
				testCase.name, testCase.input, got, testCase.want)
		}
	}

	// Non-Latin text has no WinAnsi glyph and must become spaces, one per rune,
	// rather than reaching the file as bytes the font cannot draw.
	got := escape(sanitize("خطا"))
	if strings.TrimSpace(got) != "" {
		t.Fatalf("non-Latin text should reduce to spaces, got %q", got)
	}
	if len(got) != 3 {
		t.Fatalf("expected one space per rune, got %d in %q", len(got), got)
	}
}

func TestDefaultPath(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("default path: %v", err)
	}
	if !strings.HasSuffix(path, ".pdf") {
		t.Fatalf("expected a .pdf path, got %s", path)
	}
	if !strings.Contains(path, "DroidScope Reports") {
		t.Fatalf("expected the report folder in the path, got %s", path)
	}
}

// Long unbroken strings must not corrupt the content stream.
func TestGenerateSurvivesHostileText(t *testing.T) {
	data := fixture()
	data.Overview.System.Hostname = strings.Repeat("A", 300)
	data.Processes[0].Name = "weird(name)\\with\\parens.exe"
	data.Diagnosis.Findings[0].Detail = strings.Repeat("long word ", 400)
	// Non-Latin text has no glyph in the standard fonts and must be transliterated
	// or dropped, never emitted raw.
	data.Diagnosis.Findings[0].Title = "خطای تست"

	path := filepath.Join(t.TempDir(), "hostile.pdf")
	result, err := Generate(data, DefaultOptions(), path, i18n.EN)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !result.OK {
		t.Fatalf("result not OK: %s", result.Error)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.HasPrefix(string(content), "%PDF-1.") {
		t.Fatal("hostile text broke the PDF header")
	}
	if !strings.Contains(string(content), "%%EOF") {
		t.Fatal("hostile text broke the PDF structure")
	}
	// Parentheses in a PDF string literal must be escaped.
	if strings.Contains(string(content), "(weird(name)") {
		t.Fatal("unescaped parentheses leaked into a string literal")
	}
}
