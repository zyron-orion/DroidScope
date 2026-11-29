package types

// ─── Findings, shared by every rule-based engine ───────────────────────────

// Finding is one diagnosis. Evidence holds the measured values the rule looked
// at, so the UI can show why something was flagged instead of just asserting it.
type Finding struct {
	At     int64  `json:"at"`
	Source string `json:"source"`
	// Key identifies the condition independently of the words used to describe
	// it. Titles carry live numbers ("Memory is 87% full"), so storing on the
	// title alone would record the same ongoing problem as a new finding every
	// time the number changed.
	Key      string   `json:"key"`
	Severity string   `json:"severity"` // critical, warning, notice, info
	Title    string   `json:"title"`
	Detail   string   `json:"detail"`
	Evidence []string `json:"evidence"`
	Advice   string   `json:"advice"`
}

// HealthPoint is one health evaluation stored over time.
type HealthPoint struct {
	At        int64  `json:"at"`
	Score     int    `json:"score"`
	Grade     string `json:"grade"`
	CPU       int    `json:"cpu"`
	Memory    int    `json:"memory"`
	Storage   int    `json:"storage"`
	Thermal   int    `json:"thermal"`
	Stability int    `json:"stability"`
}

// ─── 1. System Detective ───────────────────────────────────────────────────

// Diagnosis is the output of the detective engine.
type Diagnosis struct {
	At         int64     `json:"at"`
	Headline   string    `json:"headline"`
	Summary    string    `json:"summary"`
	Findings   []Finding `json:"findings"`
	Healthy    bool      `json:"healthy"`
	RulesRun   int       `json:"rulesRun"`
	RulesFired int       `json:"rulesFired"`
}

// ─── 2. Performance Timeline ───────────────────────────────────────────────

// TimelinePoint is one aggregated point of stored history.
type TimelinePoint struct {
	At      int64    `json:"at"`
	Label   string   `json:"label"`
	CPU     float64  `json:"cpu"`
	Memory  float64  `json:"memory"`
	Disk    float64  `json:"disk"`
	Network float64  `json:"network"`
	CPUTemp *float64 `json:"cpuTemp"`
	Samples int      `json:"samples"`
}

// TimelineStats summarises stored history for the timeline page.
type TimelineStats struct {
	Path        string `json:"path"`
	SizeBytes   int64  `json:"sizeBytes"`
	SampleCount int64  `json:"sampleCount"`
	HourlyCount int64  `json:"hourlyCount"`
	OldestAt    int64  `json:"oldestAt"`
	NewestAt    int64  `json:"newestAt"`
	Coverage    string `json:"coverage"`
	LastError   string `json:"lastError"`
	Retention   string `json:"retention"`
}

// ─── 3. App Behavior Fingerprint ───────────────────────────────────────────

// AppProfile is the measured resource fingerprint of one executable name.
type AppProfile struct {
	Name      string      `json:"name"`
	FirstSeen int64       `json:"firstSeen"`
	LastSeen  int64       `json:"lastSeen"`
	CPUAvg    float64     `json:"cpuAvg"`
	CPUPeak   float64     `json:"cpuPeak"`
	MemAvg    float64     `json:"memAvg"`
	MemPeak   float64     `json:"memPeak"`
	MemFirst  float64     `json:"memFirst"`
	MemLast   float64     `json:"memLast"`
	DiskRead  uint64      `json:"diskRead"`
	DiskWrite uint64      `json:"diskWrite"`
	Samples   int         `json:"samples"`
	Runs      int         `json:"runs"`
	LastPID   int32       `json:"lastPid"`
	Running   bool        `json:"running"`
	Trend     string      `json:"trend"` // rising, falling, steady, new
	History   []AppSample `json:"history"`
	Category  string      `json:"category"` // inferred role, see classifyApp
}

// AppSample is one point of an application's resource history.
type AppSample struct {
	At      int64   `json:"at"`
	CPU     float64 `json:"cpu"`
	Memory  float64 `json:"memory"`
	Threads int32   `json:"threads"`
	Handles int32   `json:"handles"`
}

// AppFingerprintPayload is the whole fingerprint page.
type AppFingerprintPayload struct {
	Apps        []AppProfile `json:"apps"`
	Tracked     int          `json:"tracked"`
	WindowHours int          `json:"windowHours"`
	Note        string       `json:"note"`
}

// ─── 4. Thermal Intelligence ───────────────────────────────────────────────

// SensorReading is one temperature or fan source that actually responded.
type SensorReading struct {
	Label    string   `json:"label"`
	Kind     string   `json:"kind"` // cpu, gpu, storage, motherboard, fan
	Value    float64  `json:"value"`
	Unit     string   `json:"unit"`
	Source   string   `json:"source"`
	Max      *float64 `json:"max"`
	Critical *float64 `json:"critical"`
}

// ThermalState is the thermal intelligence payload.
type ThermalState struct {
	At            int64           `json:"at"`
	Sensors       []SensorReading `json:"sensors"`
	Available     bool            `json:"available"`
	Availability  string          `json:"availability"`
	CPUTemp       *float64        `json:"cpuTemp"`
	PeakTemp      *float64        `json:"peakTemp"`
	Throttling    bool            `json:"throttling"`
	ThrottleNote  string          `json:"throttleNote"`
	Pressure      string          `json:"pressure"` // cool, warm, hot, critical, unknown
	PressureScore int             `json:"pressureScore"`
	History       []ThermalPoint  `json:"history"`
	Findings      []Finding       `json:"findings"`
	SourcesTried  []SourceAttempt `json:"sourcesTried"`
}

// ThermalPoint is one point of temperature history.
type ThermalPoint struct {
	At   int64   `json:"at"`
	CPU  float64 `json:"cpu"`
	Peak float64 `json:"peak"`
}

// SourceAttempt records that a sensor source was probed, and what happened.
// Showing this is how the app proves it did not invent a missing reading.
type SourceAttempt struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Count   int    `json:"count"`
	Message string `json:"message"`
}

// ─── 5. Network Detective ──────────────────────────────────────────────────

// ConnectionEntry is one socket with its owning process.
type ConnectionEntry struct {
	Protocol    string `json:"protocol"`
	LocalAddr   string `json:"localAddr"`
	LocalPort   uint16 `json:"localPort"`
	RemoteAddr  string `json:"remoteAddr"`
	RemotePort  uint16 `json:"remotePort"`
	State       string `json:"state"`
	PID         uint32 `json:"pid"`
	ProcessName string `json:"processName"`
}

// NetworkAppUsage is per-process network attribution.
type NetworkAppUsage struct {
	Name    string  `json:"name"`
	PID     uint32  `json:"pid"`
	RecvBps float64 `json:"recvBps"`
	SendBps float64 `json:"sendBps"`
	Recv    uint64  `json:"recv"`
	Send    uint64  `json:"send"`
	Conns   int     `json:"conns"`
	Share   float64 `json:"share"`
}

// NetworkDetectivePayload is the network detective page.
type NetworkDetectivePayload struct {
	At              int64             `json:"at"`
	DownloadBps     float64           `json:"downloadBps"`
	UploadBps       float64           `json:"uploadBps"`
	TotalRecv       uint64            `json:"totalRecv"`
	TotalSent       uint64            `json:"totalSent"`
	LatencyMs       *float64          `json:"latencyMs"`
	LatencySource   string            `json:"latencySource"`
	ActiveAdapter   string            `json:"activeAdapter"`
	Apps            []NetworkAppUsage `json:"apps"`
	Connections     []ConnectionEntry `json:"connections"`
	ConnectionCount int               `json:"connectionCount"`
	Established     int               `json:"established"`
	Listening       int               `json:"listening"`
	PerProcessNote  string            `json:"perProcessNote"`
	ConnectionsNote string            `json:"connectionsNote"`
	Findings        []Finding         `json:"findings"`
	History         []NetworkPoint    `json:"history"`
	AdapterUsage    []AdapterInfo     `json:"adapterUsage"`
}

// ─── 6. Bottleneck Detector ────────────────────────────────────────────────

// BottleneckSignal is one subsystem's measured pressure.
type BottleneckSignal struct {
	Name      string   `json:"name"`
	Value     float64  `json:"value"`
	Unit      string   `json:"unit"`
	Pressure  float64  `json:"pressure"` // 0-100, how saturated it looks
	Detail    string   `json:"detail"`
	Available bool     `json:"available"`
	Evidence  []string `json:"evidence"`
}

// BottleneckVerdict is the engine's conclusion.
type BottleneckVerdict struct {
	At          int64              `json:"at"`
	Primary     string             `json:"primary"`
	PrimaryNote string             `json:"primaryNote"`
	Confidence  string             `json:"confidence"` // high, medium, low, none
	Signals     []BottleneckSignal `json:"signals"`
	Combination bool               `json:"combination"`
	Explanation string             `json:"explanation"`
	Advice      []string           `json:"advice"`
	WindowSec   int                `json:"windowSec"`
	SamplesUsed int                `json:"samplesUsed"`
}

// ─── 7. Resource Leak Watcher ──────────────────────────────────────────────

// LeakSuspect is one process whose memory grew steadily.
type LeakSuspect struct {
	Name          string      `json:"name"`
	PID           int32       `json:"pid"`
	FirstMB       float64     `json:"firstMb"`
	CurrentMB     float64     `json:"currentMb"`
	GrowthMB      float64     `json:"growthMb"`
	GrowthPct     float64     `json:"growthPct"`
	SlopeMBPerMin float64     `json:"slopeMbPerMin"`
	DurationMin   float64     `json:"durationMin"`
	Samples       int         `json:"samples"`
	Confidence    string      `json:"confidence"` // high, medium, low
	Evidence      []string    `json:"evidence"`
	History       []AppSample `json:"history"`
	Advice        string      `json:"advice"`
}

// LeakReport is the leak watcher payload.
type LeakReport struct {
	At            int64         `json:"at"`
	Suspects      []LeakSuspect `json:"suspects"`
	Tracked       int           `json:"tracked"`
	WindowMinutes int           `json:"windowMinutes"`
	ThresholdMB   float64       `json:"thresholdMb"`
	Note          string        `json:"note"`
	Enabled       bool          `json:"enabled"`
	TotalGrowthMB float64       `json:"totalGrowthMb"`
}

// ─── 8. Smart Performance Profiles ─────────────────────────────────────────

// ProfileOption is one setting a profile would change.
type ProfileOption struct {
	Key           string `json:"key"`
	Label         string `json:"label"`
	Current       string `json:"current"`
	Target        string `json:"target"`
	Changes       bool   `json:"changes"`
	RequiresAdmin bool   `json:"requiresAdmin"`
	Supported     bool   `json:"supported"`
	Note          string `json:"note"`
}

// PerformanceProfile is one selectable profile and its plan.
type PerformanceProfile struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Options     []ProfileOption `json:"options"`
	Applies     bool            `json:"applies"`
	Active      bool            `json:"active"`
	Warnings    []string        `json:"warnings"`
}

// ProfilePayload is the profiles page.
type ProfilePayload struct {
	At             int64                `json:"at"`
	ActiveScheme   string               `json:"activeScheme"`
	ActiveSchemeID string               `json:"activeSchemeId"`
	Elevated       bool                 `json:"elevated"`
	Profiles       []PerformanceProfile `json:"profiles"`
	BaselineSet    bool                 `json:"baselineSet"`
	BaselineScheme string               `json:"baselineScheme"`
	CanApply       bool                 `json:"canApply"`
	ApplyNote      string               `json:"applyNote"`
	LastResult     string               `json:"lastResult"`
}

// ─── 9. System Health Score ────────────────────────────────────────────────

// HealthCategory is one scored dimension with its own explanation.
type HealthCategory struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Score     int      `json:"score"`
	Weight    float64  `json:"weight"`
	Available bool     `json:"available"`
	Detail    string   `json:"detail"`
	Factors   []string `json:"factors"`
}

// HealthReport is the health page.
type HealthReport struct {
	At         int64            `json:"at"`
	Score      int              `json:"score"`
	Grade      string           `json:"grade"`
	GradeNote  string           `json:"gradeNote"`
	Categories []HealthCategory `json:"categories"`
	TopIssues  []string         `json:"topIssues"`
	Advice     []string         `json:"advice"`
	History    []HealthPoint    `json:"history"`
	Available  int              `json:"available"`
	Total      int              `json:"total"`
	Confidence string           `json:"confidence"`
}

// ─── 10. One-Click Diagnostic Report ───────────────────────────────────────

// ReportResult describes a generated report file.
type ReportResult struct {
	OK        bool   `json:"ok"`
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	Pages     int    `json:"pages"`
	Sections  int    `json:"sections"`
	Error     string `json:"error"`
	Generated int64  `json:"generated"`
}

// ReportOptions lets the UI choose what to include.
type ReportOptions struct {
	IncludeTimeline bool `json:"includeTimeline"`
	IncludeApps     bool `json:"includeApps"`
	IncludeThermal  bool `json:"includeThermal"`
	IncludeNetwork  bool `json:"includeNetwork"`
	IncludeHealth   bool `json:"includeHealth"`
	IncludeProcs    bool `json:"includeProcs"`
}

// SelfUsage is DroidScope's own footprint, shown so the monitor can be held to
// the same standard as what it measures.
type SelfUsage struct {
	CPUPercent  float64 `json:"cpuPercent"`
	MemoryMB    float64 `json:"memoryMb"`
	Handles     uint32  `json:"handles"`
	UptimeSec   int64   `json:"uptimeSec"`
	Goroutines  int     `json:"goroutines"`
	StoreQueued int     `json:"storeQueued"`
}
