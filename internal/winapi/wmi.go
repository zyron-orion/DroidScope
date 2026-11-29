//go:build windows

package winapi

import (
	"strconv"
	"strings"

	"github.com/yusufpapurcu/wmi"
)

type win32Processor struct {
	Name                      string
	NumberOfCores             uint32
	NumberOfLogicalProcessors uint32
	MaxClockSpeed             uint32
	L2CacheSize               uint32
	L3CacheSize               uint32
	Manufacturer              string
	Description               string
	SocketDesignation         string
}

type win32PhysicalMemory struct {
	Capacity             uint64
	Speed                uint32
	ConfiguredClockSpeed uint32
	Manufacturer         string
	PartNumber           string
	DeviceLocator        string
	BankLabel            string
	FormFactor           uint16
	SMBIOSMemoryType     uint16
	MemoryType           uint16
}

type win32PhysicalMemoryArray struct {
	MemoryDevices uint32
	MaxCapacity   uint64
}

type win32BaseBoard struct {
	Manufacturer string
	Product      string
	Version      string
}

type win32BIOS struct {
	Manufacturer      string
	SMBIOSBIOSVersion string
	Version           string
	ReleaseDate       string
}

type win32VideoController struct {
	Name                 string
	AdapterRAM           uint32
	DriverVersion        string
	VideoProcessor       string
	AdapterCompatibility string
	Status               string
}

type win32OperatingSystem struct {
	Caption        string
	Version        string
	BuildNumber    string
	OSArchitecture string
	LastBootUpTime string
	RegisteredUser string
	SerialNumber   string
}

type win32ComputerSystem struct {
	Manufacturer        string
	Model               string
	TotalPhysicalMemory uint64
	SystemType          string
	Domain              string
}

type win32LogicalDisk struct {
	DeviceID   string
	VolumeName string
	Size       uint64
	FreeSpace  uint64
	FileSystem string
	DriveType  uint32
}

type win32DiskDrive struct {
	Model         string
	InterfaceType string
	MediaType     string
	Size          uint64
	Index         uint32
}

type win32NetworkAdapter struct {
	Name            string
	NetConnectionID string
	MACAddress      string
	Speed           uint64
	NetEnabled      bool
	AdapterType     string
	PhysicalAdapter bool
}

type win32NetworkAdapterConfiguration struct {
	Index                uint32
	Description          string
	IPAddress            []string
	DefaultIPGateway     []string
	DNSServerSearchOrder []string
	MACAddress           string
	DHCPEnabled          bool
}

type win32LogicalDiskToPartition struct {
	Antecedent string
	Dependent  string
}

type msftPhysicalDisk struct {
	FriendlyName string
	MediaType    uint16
	BusType      uint16
	Size         uint64
	HealthStatus uint16
	DeviceID     string
}

type win32ThermalZone struct {
	Name                     string
	Temperature              uint32
	HighPrecisionTemperature uint32
}

// ProcessorInfo is the static CPU description. The WMI query behind it takes
// over a second on cold start, so callers cache the result.
type ProcessorInfo struct {
	Model   string
	Vendor  string
	Cores   int
	Threads int
	MaxMHz  float64
	L2KB    int
	L3KB    int
	Socket  string
	Family  string
}

func QueryProcessor() (ProcessorInfo, error) {
	var rows []win32Processor
	if err := wmi.Query("SELECT Name, NumberOfCores, NumberOfLogicalProcessors, MaxClockSpeed, L2CacheSize, L3CacheSize, Manufacturer, Description, SocketDesignation FROM Win32_Processor", &rows); err != nil {
		return ProcessorInfo{}, err
	}
	if len(rows) == 0 {
		return ProcessorInfo{}, ErrNoData
	}

	row := rows[0]
	return ProcessorInfo{
		Model:   strings.TrimSpace(row.Name),
		Vendor:  strings.TrimSpace(row.Manufacturer),
		Cores:   int(row.NumberOfCores),
		Threads: int(row.NumberOfLogicalProcessors),
		MaxMHz:  float64(row.MaxClockSpeed),
		L2KB:    int(row.L2CacheSize),
		L3KB:    int(row.L3CacheSize),
		Socket:  strings.TrimSpace(row.SocketDesignation),
		Family:  strings.TrimSpace(row.Description),
	}, nil
}

type MemoryModuleInfo struct {
	Slot         string
	CapacityGB   float64
	SpeedMTs     int
	Manufacturer string
	PartNumber   string
	FormFactor   string
	MemoryType   string
}

type MemoryHardware struct {
	Modules      []MemoryModuleInfo
	SlotsTotal   int
	SpeedMTs     int
	FormFactor   string
	MemoryType   string
	MaxCapacityB uint64
}

func QueryMemoryHardware() (MemoryHardware, error) {
	var modules []win32PhysicalMemory
	if err := wmi.Query("SELECT Capacity, Speed, ConfiguredClockSpeed, Manufacturer, PartNumber, DeviceLocator, BankLabel, FormFactor, SMBIOSMemoryType, MemoryType FROM Win32_PhysicalMemory", &modules); err != nil {
		return MemoryHardware{}, err
	}

	var arrays []win32PhysicalMemoryArray
	// A failure here only costs the slot count, so the modules still count.
	_ = wmi.Query("SELECT MemoryDevices, MaxCapacity FROM Win32_PhysicalMemoryArray", &arrays)

	hardware := MemoryHardware{}
	if len(arrays) > 0 {
		hardware.SlotsTotal = int(arrays[0].MemoryDevices)
		hardware.MaxCapacityB = arrays[0].MaxCapacity * 1024
	}

	fastest := uint32(0)
	for _, module := range modules {
		speed := module.ConfiguredClockSpeed
		if speed == 0 {
			speed = module.Speed
		}
		if speed > fastest {
			fastest = speed
		}

		hardware.Modules = append(hardware.Modules, MemoryModuleInfo{
			Slot:         strings.TrimSpace(module.DeviceLocator + " " + module.BankLabel),
			CapacityGB:   float64(module.Capacity) / (1024 * 1024 * 1024),
			SpeedMTs:     int(speed),
			Manufacturer: strings.TrimSpace(module.Manufacturer),
			PartNumber:   strings.TrimSpace(module.PartNumber),
			FormFactor:   memoryFormFactor(module.FormFactor),
			MemoryType:   memoryTypeName(module.SMBIOSMemoryType, module.MemoryType),
		})
	}

	hardware.SpeedMTs = int(fastest)
	if len(modules) > 0 {
		hardware.FormFactor = memoryFormFactor(modules[0].FormFactor)
		hardware.MemoryType = memoryTypeName(modules[0].SMBIOSMemoryType, modules[0].MemoryType)
	}

	if hardware.SlotsTotal == 0 {
		hardware.SlotsTotal = len(modules)
	}

	return hardware, nil
}

func memoryFormFactor(code uint16) string {
	switch code {
	case 0:
		return "Unknown"
	case 1:
		return "Other"
	case 2:
		return "SIP"
	case 3:
		return "DIP"
	case 4:
		return "ZIP"
	case 5:
		return "SOJ"
	case 6:
		return "Proprietary"
	case 7:
		return "SIMM"
	case 8:
		return "DIMM"
	case 9:
		return "TSOP"
	case 10:
		return "PGA"
	case 11:
		return "RIMM"
	case 12:
		return "SODIMM"
	case 13:
		return "SRIMM"
	case 14:
		return "SMD"
	case 15:
		return "SSMP"
	case 16:
		return "QFP"
	case 17:
		return "TQFP"
	case 18:
		return "SOIC"
	case 19:
		return "LCC"
	case 20:
		return "PLCC"
	case 21:
		return "BGA"
	case 22:
		return "FPBGA"
	case 23:
		return "LGA"
	default:
		return "Unknown"
	}
}

// SMBIOS memory type codes come from the DDR generation table; the older
// MemoryType field only distinguishes DRAM, SDRAM and similar.
func memoryTypeName(smbios uint16, legacy uint16) string {
	switch smbios {
	case 0:
		break
	case 20:
		return "DDR"
	case 21:
		return "DDR2"
	case 22:
		return "DDR2 FB-DIMM"
	case 24:
		return "DDR3"
	case 26:
		return "DDR4"
	case 27:
		return "LPDDR"
	case 28:
		return "LPDDR2"
	case 29:
		return "LPDDR3"
	case 30:
		return "LPDDR4"
	case 34:
		return "DDR5"
	case 35:
		return "LPDDR5"
	}

	switch legacy {
	case 0:
		return "Unknown"
	case 1:
		return "Other"
	case 2:
		return "DRAM"
	case 3:
		return "Synchronous DRAM"
	case 4:
		return "Cache DRAM"
	case 5:
		return "EDO"
	case 6:
		return "EDRAM"
	case 7:
		return "VRAM"
	case 8:
		return "SRAM"
	case 9:
		return "RAM"
	case 10:
		return "ROM"
	case 11:
		return "Flash"
	case 12:
		return "EEPROM"
	case 13:
		return "FEPROM"
	case 14:
		return "EPROM"
	case 15:
		return "CDRAM"
	case 16:
		return "3DRAM"
	case 17:
		return "SDRAM"
	case 18:
		return "SGRAM"
	case 19:
		return "RDRAM"
	case 20:
		return "DDR"
	case 21:
		return "DDR2"
	case 22:
		return "DDR2 FB-DIMM"
	default:
		return "Unknown"
	}
}

type BoardInfo struct {
	Manufacturer string
	Product      string
	Version      string
}

func QueryMotherboard() (BoardInfo, error) {
	var rows []win32BaseBoard
	if err := wmi.Query("SELECT Manufacturer, Product, Version FROM Win32_BaseBoard", &rows); err != nil {
		return BoardInfo{}, err
	}
	if len(rows) == 0 {
		return BoardInfo{}, ErrNoData
	}
	return BoardInfo{
		Manufacturer: strings.TrimSpace(rows[0].Manufacturer),
		Product:      strings.TrimSpace(rows[0].Product),
		Version:      strings.TrimSpace(rows[0].Version),
	}, nil
}

type BIOSInfo struct {
	Manufacturer string
	Version      string
	ReleaseDate  string
}

func QueryBIOS() (BIOSInfo, error) {
	var rows []win32BIOS
	if err := wmi.Query("SELECT Manufacturer, SMBIOSBIOSVersion, Version, ReleaseDate FROM Win32_BIOS", &rows); err != nil {
		return BIOSInfo{}, err
	}
	if len(rows) == 0 {
		return BIOSInfo{}, ErrNoData
	}

	version := strings.TrimSpace(rows[0].SMBIOSBIOSVersion)
	if version == "" {
		version = strings.TrimSpace(rows[0].Version)
	}

	return BIOSInfo{
		Manufacturer: strings.TrimSpace(rows[0].Manufacturer),
		Version:      version,
		ReleaseDate:  parseCIMDate(rows[0].ReleaseDate),
	}, nil
}

type OSInfo struct {
	Caption        string
	Version        string
	Build          string
	Architecture   string
	LastBootTime   string
	RegisteredUser string
	SerialNumber   string
}

func QueryOperatingSystem() (OSInfo, error) {
	var rows []win32OperatingSystem
	if err := wmi.Query("SELECT Caption, Version, BuildNumber, OSArchitecture, LastBootUpTime, RegisteredUser, SerialNumber FROM Win32_OperatingSystem", &rows); err != nil {
		return OSInfo{}, err
	}
	if len(rows) == 0 {
		return OSInfo{}, ErrNoData
	}

	row := rows[0]
	return OSInfo{
		Caption:        strings.TrimSpace(row.Caption),
		Version:        strings.TrimSpace(row.Version),
		Build:          strings.TrimSpace(row.BuildNumber),
		Architecture:   strings.TrimSpace(row.OSArchitecture),
		LastBootTime:   parseCIMDate(row.LastBootUpTime),
		RegisteredUser: strings.TrimSpace(row.RegisteredUser),
		SerialNumber:   strings.TrimSpace(row.SerialNumber),
	}, nil
}

type ComputerInfo struct {
	Manufacturer string
	Model        string
	SystemType   string
	Domain       string
	TotalMemory  uint64
}

func QueryComputerSystem() (ComputerInfo, error) {
	var rows []win32ComputerSystem
	if err := wmi.Query("SELECT Manufacturer, Model, TotalPhysicalMemory, SystemType, Domain FROM Win32_ComputerSystem", &rows); err != nil {
		return ComputerInfo{}, err
	}
	if len(rows) == 0 {
		return ComputerInfo{}, ErrNoData
	}

	row := rows[0]
	return ComputerInfo{
		Manufacturer: strings.TrimSpace(row.Manufacturer),
		Model:        strings.TrimSpace(row.Model),
		SystemType:   strings.TrimSpace(row.SystemType),
		Domain:       strings.TrimSpace(row.Domain),
		TotalMemory:  row.TotalPhysicalMemory,
	}, nil
}

type GPUInfo struct {
	Name          string
	DriverVersion string
	AdapterRAM    uint64
	Status        string
}

func QueryGPU() ([]GPUInfo, error) {
	var rows []win32VideoController
	if err := wmi.Query("SELECT Name, AdapterRAM, DriverVersion, VideoProcessor, AdapterCompatibility, Status FROM Win32_VideoController", &rows); err != nil {
		return nil, err
	}

	gpus := make([]GPUInfo, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" {
			continue
		}
		gpus = append(gpus, GPUInfo{
			Name:          name,
			DriverVersion: strings.TrimSpace(row.DriverVersion),
			AdapterRAM:    uint64(row.AdapterRAM),
			Status:        strings.TrimSpace(row.Status),
		})
	}
	return gpus, nil
}

type VolumeInfo struct {
	DeviceID   string
	VolumeName string
	Size       uint64
	FreeSpace  uint64
	FileSystem string
	DriveType  uint32
}

func QueryLogicalDisks() ([]VolumeInfo, error) {
	var rows []win32LogicalDisk
	if err := wmi.Query("SELECT DeviceID, VolumeName, Size, FreeSpace, FileSystem, DriveType FROM Win32_LogicalDisk", &rows); err != nil {
		return nil, err
	}

	volumes := make([]VolumeInfo, 0, len(rows))
	for _, row := range rows {
		if row.Size == 0 {
			continue
		}
		volumes = append(volumes, VolumeInfo{
			DeviceID:   strings.TrimSpace(row.DeviceID),
			VolumeName: strings.TrimSpace(row.VolumeName),
			Size:       row.Size,
			FreeSpace:  row.FreeSpace,
			FileSystem: strings.TrimSpace(row.FileSystem),
			DriveType:  row.DriveType,
		})
	}
	return volumes, nil
}

type PhysicalDiskInfo struct {
	Model         string
	InterfaceType string
	MediaType     string
	Size          uint64
	Index         uint32
}

func QueryPhysicalDisks() ([]PhysicalDiskInfo, error) {
	var rows []win32DiskDrive
	if err := wmi.Query("SELECT Model, InterfaceType, MediaType, Size, Index FROM Win32_DiskDrive", &rows); err != nil {
		return nil, err
	}

	disks := make([]PhysicalDiskInfo, 0, len(rows))
	for _, row := range rows {
		disks = append(disks, PhysicalDiskInfo{
			Model:         strings.TrimSpace(row.Model),
			InterfaceType: strings.TrimSpace(row.InterfaceType),
			MediaType:     strings.TrimSpace(row.MediaType),
			Size:          row.Size,
			Index:         row.Index,
		})
	}
	return disks, nil
}

// DriveToPhysicalDisk maps a drive letter to its physical disk index using the
// CIM association, so a volume can report whether it sits on an SSD or an HDD.
func DriveToPhysicalDisk() map[string]uint32 {
	var associations []win32LogicalDiskToPartition
	if err := wmi.Query("SELECT Antecedent, Dependent FROM Win32_LogicalDiskToPartition", &associations); err != nil {
		return nil
	}

	partitionToDisk := map[string]uint32{}
	var partitions []struct {
		DeviceID  string
		DiskIndex uint32
	}
	if err := wmi.Query("SELECT DeviceID, DiskIndex FROM Win32_DiskPartition", &partitions); err == nil {
		for _, partition := range partitions {
			partitionToDisk[partition.DeviceID] = partition.DiskIndex
		}
	}

	mapping := map[string]uint32{}
	for _, association := range associations {
		partitionID := extractCIMKey(association.Antecedent, "DeviceID")
		driveID := extractCIMKey(association.Dependent, "DeviceID")
		if partitionID == "" || driveID == "" {
			continue
		}
		if index, ok := partitionToDisk[partitionID]; ok {
			mapping[strings.TrimSuffix(driveID, ":")] = index
		}
	}
	return mapping
}

// extractCIMKey pulls the quoted value of a key from a CIM object path.
func extractCIMKey(path string, key string) string {
	marker := key + "=\""
	index := strings.Index(path, marker)
	if index < 0 {
		return ""
	}
	rest := path[index+len(marker):]
	end := strings.Index(rest, "\"")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

type PhysicalDiskMedia struct {
	Index        uint32
	MediaType    uint16
	BusType      uint16
	HealthStatus uint16
	FriendlyName string
	Size         uint64
}

// QueryPhysicalDiskMedia reads the Storage namespace, which is the only source
// that distinguishes NVMe, SSD and HDD reliably. It needs no elevation but is
// slower than Win32_DiskDrive, so the result is cached.
//
// Each row carries its own disk number in DeviceID; the rows do not arrive in
// disk order, so callers must match on Index rather than slice position.
func QueryPhysicalDiskMedia() ([]PhysicalDiskMedia, error) {
	var rows []msftPhysicalDisk
	err := wmi.QueryNamespace("SELECT FriendlyName, MediaType, BusType, Size, HealthStatus, DeviceID FROM MSFT_PhysicalDisk", &rows, `root\Microsoft\Windows\Storage`)
	if err != nil {
		return nil, err
	}

	disks := make([]PhysicalDiskMedia, 0, len(rows))
	for _, row := range rows {
		index, convErr := strconv.ParseUint(strings.TrimSpace(row.DeviceID), 10, 32)
		if convErr != nil {
			continue
		}
		disks = append(disks, PhysicalDiskMedia{
			Index:        uint32(index),
			MediaType:    row.MediaType,
			BusType:      row.BusType,
			HealthStatus: row.HealthStatus,
			FriendlyName: strings.TrimSpace(row.FriendlyName),
			Size:         row.Size,
		})
	}
	return disks, nil
}

type TemperatureReading struct {
	Celsius float64
	Source  string
}

// QueryThermalZone reads the ACPI thermal zone counter. Many machines expose
// only a chassis sensor, and a locked-down system returns access denied; both
// cases surface as an error so the caller can report "unavailable" instead of
// inventing a number.
func QueryThermalZone() (TemperatureReading, error) {
	var rows []win32ThermalZone
	if err := wmi.Query("SELECT Name, Temperature, HighPrecisionTemperature FROM Win32_PerfFormattedData_Counters_ThermalZoneInformation", &rows); err != nil {
		return TemperatureReading{}, err
	}

	for _, row := range rows {
		// HighPrecisionTemperature is tenths of a Kelvin; Temperature is Kelvin.
		if row.HighPrecisionTemperature > 0 {
			celsius := float64(row.HighPrecisionTemperature)/10 - 273.15
			if celsius > -40 && celsius < 150 {
				return TemperatureReading{Celsius: celsius, Source: "ACPI thermal zone"}, nil
			}
		}
		if row.Temperature > 0 {
			celsius := float64(row.Temperature) - 273.15
			if celsius > -40 && celsius < 150 {
				return TemperatureReading{Celsius: celsius, Source: "ACPI thermal zone"}, nil
			}
		}
	}

	return TemperatureReading{}, ErrNoData
}

type AdapterDetail struct {
	Name        string
	Description string
	MAC         string
	IPv4        string
	Gateway     string
	DNS         []string
	LinkMbps    float64
	Connected   bool
	Physical    bool
	Type        string
	RecvBps     float64
	SendBps     float64
}

// QueryNetworkAdapters joins Win32_NetworkAdapter with its configuration class
// to get addresses, gateway and DNS next to the link speed.
func QueryNetworkAdapters() ([]AdapterDetail, error) {
	var adapters []win32NetworkAdapter
	if err := wmi.Query("SELECT Name, NetConnectionID, MACAddress, Speed, NetEnabled, AdapterType, PhysicalAdapter FROM Win32_NetworkAdapter WHERE PhysicalAdapter = TRUE", &adapters); err != nil {
		return nil, err
	}

	var configurations []win32NetworkAdapterConfiguration
	_ = wmi.Query("SELECT Index, Description, IPAddress, DefaultIPGateway, DNSServerSearchOrder, MACAddress, DHCPEnabled FROM Win32_NetworkAdapterConfiguration WHERE IPEnabled = TRUE", &configurations)

	byMAC := map[string]win32NetworkAdapterConfiguration{}
	for _, configuration := range configurations {
		if configuration.MACAddress != "" {
			byMAC[strings.ToUpper(configuration.MACAddress)] = configuration
		}
	}

	details := make([]AdapterDetail, 0, len(adapters))
	for _, adapter := range adapters {
		detail := AdapterDetail{
			Name:        strings.TrimSpace(adapter.NetConnectionID),
			Description: strings.TrimSpace(adapter.Name),
			MAC:         strings.ToUpper(strings.TrimSpace(adapter.MACAddress)),
			Connected:   adapter.NetEnabled,
			Physical:    adapter.PhysicalAdapter,
			Type:        adapterType(adapter.Name),
		}
		if detail.Name == "" {
			detail.Name = detail.Description
		}

		// Speed is reported as uint64 max for disconnected adapters.
		if adapter.Speed > 0 && adapter.Speed < 1<<60 {
			detail.LinkMbps = float64(adapter.Speed) / 1e6
		}

		if configuration, ok := byMAC[detail.MAC]; ok {
			for _, address := range configuration.IPAddress {
				if ipv4 := strings.TrimSpace(address); isIPv4(ipv4) {
					detail.IPv4 = ipv4
					break
				}
			}
			if len(configuration.DefaultIPGateway) > 0 {
				detail.Gateway = strings.TrimSpace(configuration.DefaultIPGateway[0])
			}
			for _, server := range configuration.DNSServerSearchOrder {
				if server = strings.TrimSpace(server); server != "" {
					detail.DNS = append(detail.DNS, server)
				}
			}
		}

		details = append(details, detail)
	}

	return details, nil
}

func adapterType(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "wi-fi") || strings.Contains(lower, "wireless") || strings.Contains(lower, "wlan"):
		return "Wi-Fi"
	case strings.Contains(lower, "ethernet"):
		return "Ethernet"
	case strings.Contains(lower, "bluetooth"):
		return "Bluetooth"
	case strings.Contains(lower, "virtual") || strings.Contains(lower, "hyper-v") || strings.Contains(lower, "tap"):
		return "Virtual"
	default:
		return "Network"
	}
}
