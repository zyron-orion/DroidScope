package types

// MetricPoint is one sample of the rolling performance history.
type MetricPoint struct {
	Time    string  `json:"time"`
	CPU     float64 `json:"cpu"`
	Memory  float64 `json:"memory"`
	Disk    float64 `json:"disk"`
	Network float64 `json:"network"`
}

type ProcessInfo struct {
	PID     int32   `json:"pid"`
	Name    string  `json:"name"`
	Icon    string  `json:"icon"`
	CPU     float64 `json:"cpu"`
	Memory  float64 `json:"memory"`
	Status  string  `json:"status"`
	Threads int32   `json:"threads"`
	Handles int32   `json:"handles"`
}

type DriveInfo struct {
	Name       string  `json:"name"`
	Mount      string  `json:"mount"`
	Used       float64 `json:"used"`
	Total      float64 `json:"total"`
	Type       string  `json:"type"`
	FileSystem string  `json:"fileSystem"`
	Health     string  `json:"health"`
	IsSystem   bool    `json:"isSystem"`
}

type NetworkPoint struct {
	Time     string  `json:"time"`
	Download float64 `json:"download"`
	Upload   float64 `json:"upload"`
}

type HardwareItem struct {
	Label  string `json:"label"`
	Value  string `json:"value"`
	Detail string `json:"detail,omitempty"`
}

type CoreLoad struct {
	Index int     `json:"index"`
	Load  float64 `json:"load"`
}

type CPUStats struct {
	Usage        float64    `json:"usage"`
	Model        string     `json:"model"`
	Vendor       string     `json:"vendor"`
	Cores        int        `json:"cores"`
	Threads      int        `json:"threads"`
	BaseMHz      float64    `json:"baseMhz"`
	CurrentMHz   float64    `json:"currentMhz"`
	L2KB         int        `json:"l2Kb"`
	L3KB         int        `json:"l3Kb"`
	Socket       string     `json:"socket"`
	Temperature  *float64   `json:"temperature"`
	TempSource   string     `json:"tempSource"`
	CoreLoads    []CoreLoad `json:"coreLoads"`
	ProcessCount int        `json:"processCount"`
	ThreadCount  int        `json:"threadCount"`
	QueueLength  float64    `json:"queueLength"`
}

type MemoryModule struct {
	Slot         string  `json:"slot"`
	CapacityGB   float64 `json:"capacityGb"`
	SpeedMTs     int     `json:"speedMts"`
	Manufacturer string  `json:"manufacturer"`
	PartNumber   string  `json:"partNumber"`
}

type MemoryStats struct {
	Total            uint64         `json:"total"`
	Used             uint64         `json:"used"`
	Available        uint64         `json:"available"`
	UsedPercent      float64        `json:"usedPercent"`
	Cached           uint64         `json:"cached"`
	Committed        uint64         `json:"committed"`
	CommitLimit      uint64         `json:"commitLimit"`
	HardwareReserved uint64         `json:"hardwareReserved"`
	SpeedMTs         int            `json:"speedMts"`
	SlotsUsed        int            `json:"slotsUsed"`
	SlotsTotal       int            `json:"slotsTotal"`
	FormFactor       string         `json:"formFactor"`
	MemoryType       string         `json:"memoryType"`
	Modules          []MemoryModule `json:"modules"`
}

type StorageStats struct {
	TotalBytes  uint64      `json:"totalBytes"`
	UsedBytes   uint64      `json:"usedBytes"`
	FreeBytes   uint64      `json:"freeBytes"`
	UsedPercent float64     `json:"usedPercent"`
	VolumeCount int         `json:"volumeCount"`
	BusyPercent float64     `json:"busyPercent"`
	ReadBps     float64     `json:"readBps"`
	WriteBps    float64     `json:"writeBps"`
	SystemDrive string      `json:"systemDrive"`
	Drives      []DriveInfo `json:"drives"`
}

type AdapterInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	MAC         string   `json:"mac"`
	IPv4        string   `json:"ipv4"`
	Gateway     string   `json:"gateway"`
	DNS         []string `json:"dns"`
	LinkMbps    float64  `json:"linkMbps"`
	Type        string   `json:"type"`
	Active      bool     `json:"active"`
	RecvBps     float64  `json:"recvBps"`
	SendBps     float64  `json:"sendBps"`
}

type NetStats struct {
	DownloadBps   float64       `json:"downloadBps"`
	UploadBps     float64       `json:"uploadBps"`
	TotalRecv     uint64        `json:"totalRecv"`
	TotalSent     uint64        `json:"totalSent"`
	Connections   int           `json:"connections"`
	LatencyMs     *float64      `json:"latencyMs"`
	LatencySource string        `json:"latencySource"`
	ActiveAdapter string        `json:"activeAdapter"`
	Adapters      []AdapterInfo `json:"adapters"`
}

type SystemInfo struct {
	Hostname     string   `json:"hostname"`
	OSName       string   `json:"osName"`
	OSVersion    string   `json:"osVersion"`
	OSBuild      string   `json:"osBuild"`
	Architecture string   `json:"architecture"`
	Manufacturer string   `json:"manufacturer"`
	Model        string   `json:"model"`
	Motherboard  string   `json:"motherboard"`
	BIOS         string   `json:"bios"`
	BIOSDate     string   `json:"biosDate"`
	GPU          []string `json:"gpu"`
	UptimeSec    uint64   `json:"uptimeSec"`
	BootTime     string   `json:"bootTime"`
	Username     string   `json:"username"`
}

type HardwareInfo struct {
	Items       []HardwareItem `json:"items"`
	SystemType  string         `json:"systemType"`
	Platform    string         `json:"platform"`
	Firmware    string         `json:"firmware"`
	SecureBoot  string         `json:"secureBoot"`
	Hypervisor  string         `json:"hypervisor"`
	DataSource  string         `json:"dataSource"`
	CollectedAt string         `json:"collectedAt"`
}

type Overview struct {
	Timestamp    int64         `json:"timestamp"`
	CPU          CPUStats      `json:"cpu"`
	Memory       MemoryStats   `json:"memory"`
	Storage      StorageStats  `json:"storage"`
	Network      NetStats      `json:"network"`
	System       SystemInfo    `json:"system"`
	TopProcesses []ProcessInfo `json:"topProcesses"`
	Point        MetricPoint   `json:"point"`
	Errors       []string      `json:"errors"`
}

type AppInfo struct {
	Version   string `json:"version"`
	Build     string `json:"build"`
	Runtime   string `json:"runtime"`
	Elevated  bool   `json:"elevated"`
	StartedAt string `json:"startedAt"`
}
