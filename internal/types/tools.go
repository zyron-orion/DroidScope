package types

// ─── Smart disk analyser ───────────────────────────────────────────────────

// DiskEntry is one child of the scanned folder, aggregated recursively.
type DiskEntry struct {
	Path    string  `json:"path"`
	Name    string  `json:"name"`
	Size    int64   `json:"size"`
	IsDir   bool    `json:"isDir"`
	ModTime int64   `json:"modTime"`
	Share   float64 `json:"share"` // percentage of the scanned total
}

// DiskFile is one large file found during the scan.
type DiskFile struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
}

// DiskSuggestion names a known folder that often grows without being useful.
// It is informational only: DroidScope never deletes anything.
type DiskSuggestion struct {
	Kind string `json:"kind"` // temp, windows-temp, update-cache, recycle-bin, installers, logs, cache
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// DiskScan is the result of one on-demand folder scan.
type DiskScan struct {
	Root        string           `json:"root"`
	At          int64            `json:"at"`
	TotalBytes  int64            `json:"totalBytes"`
	Files       int              `json:"files"`
	Dirs        int              `json:"dirs"`
	Entries     []DiskEntry      `json:"entries"`
	LargeFiles  []DiskFile       `json:"largeFiles"`
	Suggestions []DiskSuggestion `json:"suggestions"`
	Truncated   bool             `json:"truncated"`
	Skipped     int              `json:"skipped"`
	DurationMs  int64            `json:"durationMs"`
	Error       string           `json:"error"`
}

// ─── Driver and device intelligence ────────────────────────────────────────

// DriverDevice is one plug-and-play device together with its driver state.
type DriverDevice struct {
	Name          string `json:"name"`
	Class         string `json:"class"`
	Manufacturer  string `json:"manufacturer"`
	DeviceID      string `json:"deviceId"`
	Status        string `json:"status"`
	ErrorCode     uint32 `json:"errorCode"`
	Problem       bool   `json:"problem"`
	Unknown       bool   `json:"unknown"`
	Signed        bool   `json:"signed"`
	DriverVersion string `json:"driverVersion"`
	DriverDate    int64  `json:"driverDate"`
	InfName       string `json:"infName"`
}

// DriverReport summarises the device tree and its drivers.
type DriverReport struct {
	At            int64          `json:"at"`
	Total         int            `json:"total"`
	ProblemCount  int            `json:"problemCount"`
	UnknownCount  int            `json:"unknownCount"`
	UnsignedCount int            `json:"unsignedCount"`
	Devices       []DriverDevice `json:"devices"`
	Error         string         `json:"error"`
}

// ─── Smart automation rules ────────────────────────────────────────────────

// AutomationRule is one threshold rule evaluated against the live sample.
type AutomationRule struct {
	ID          string  `json:"id"`
	Enabled     bool    `json:"enabled"`
	Metric      string  `json:"metric"`   // cpu, memory, temperature, diskBusy, diskFree
	Operator    string  `json:"operator"` // gt, gte, lt, lte
	Threshold   float64 `json:"threshold"`
	DurationSec int     `json:"durationSec"`
	CooldownSec int     `json:"cooldownSec"`
	Label       string  `json:"label"`
	CreatedAt   int64   `json:"createdAt"`
}

// AutomationAlert is one fired rule. It is stored as data, not as a sentence,
// so the interface can phrase it in either language.
type AutomationAlert struct {
	ID        string  `json:"id"`
	RuleID    string  `json:"ruleId"`
	At        int64   `json:"at"`
	Metric    string  `json:"metric"`
	Operator  string  `json:"operator"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	Severity  string  `json:"severity"`
}

// AutomationState is the automation page payload.
type AutomationState struct {
	At           int64              `json:"at"`
	Rules        []AutomationRule   `json:"rules"`
	Alerts       []AutomationAlert  `json:"alerts"`
	Values       map[string]float64 `json:"values"`
	StorageError string             `json:"storageError"`
}
