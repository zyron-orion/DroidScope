package monitor

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const hardwareRefreshInterval = 2 * time.Minute

// HardwareCollector gathers the static specification sheet. Every field is
// optional: a locked-down machine can deny one WMI class while the rest still
// resolve, so each lookup records its own failure and the page shows what it
// actually has.
type HardwareCollector struct {
	mu        sync.Mutex
	Info      types.HardwareInfo
	lastAt    time.Time
	loaded    bool
	lastError error
}

func NewHardwareCollector() *HardwareCollector {
	return &HardwareCollector{}
}

func (c *HardwareCollector) Refresh() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadLocked()
}

func (c *HardwareCollector) Collect() types.HardwareInfo {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.loaded || time.Since(c.lastAt) > hardwareRefreshInterval {
		c.loadLocked()
	}
	return c.Info
}

func (c *HardwareCollector) loadLocked() {
	info := types.HardwareInfo{
		DataSource:  "Windows WMI and kernel APIs",
		CollectedAt: time.Now().Format("2006-01-02 15:04:05"),
	}

	var items []types.HardwareItem

	if processor, err := winapi.QueryProcessor(); err == nil {
		detail := fmt.Sprintf("%d cores · %d threads", processor.Cores, processor.Threads)
		if processor.MaxMHz > 0 {
			detail += fmt.Sprintf(" · %.2f GHz base", processor.MaxMHz/1000)
		}
		items = append(items, types.HardwareItem{
			Label:  "Processor",
			Value:  processor.Model,
			Detail: detail,
		})
	} else {
		c.lastError = err
	}

	if memory, err := winapi.QueryMemoryHardware(); err == nil && len(memory.Modules) > 0 {
		totalGB := 0.0
		for _, module := range memory.Modules {
			totalGB += module.CapacityGB
		}
		detailParts := []string{}
		if memory.MemoryType != "" && memory.MemoryType != "Unknown" {
			detailParts = append(detailParts, memory.MemoryType)
		}
		if memory.SpeedMTs > 0 {
			detailParts = append(detailParts, fmt.Sprintf("%d MT/s", memory.SpeedMTs))
		}
		detailParts = append(detailParts, fmt.Sprintf("%d of %d slots used", len(memory.Modules), memory.SlotsTotal))
		items = append(items, types.HardwareItem{
			Label:  "Memory",
			Value:  fmt.Sprintf("%.0f GB", totalGB),
			Detail: strings.Join(detailParts, " · "),
		})
	}

	if board, err := winapi.QueryMotherboard(); err == nil {
		value := strings.Join(nonEmpty(board.Manufacturer, board.Product), " ")
		if value != "" {
			detail := ""
			if board.Version != "" && board.Version != "NO DPK" {
				detail = board.Version
			}
			items = append(items, types.HardwareItem{Label: "Motherboard", Value: value, Detail: detail})
		}
	}

	if gpus, err := winapi.QueryGPU(); err == nil && len(gpus) > 0 {
		names := make([]string, 0, len(gpus))
		details := make([]string, 0, len(gpus))
		for _, gpu := range gpus {
			names = append(names, gpu.Name)
			if gpu.DriverVersion != "" {
				details = append(details, "driver "+gpu.DriverVersion)
			}
		}
		items = append(items, types.HardwareItem{
			Label:  "Graphics",
			Value:  strings.Join(names, " / "),
			Detail: strings.Join(details, " · "),
		})
	}

	if osInfo, err := winapi.QueryOperatingSystem(); err == nil {
		detail := ""
		if osInfo.Build != "" {
			detail = "Build " + osInfo.Build
		}
		items = append(items, types.HardwareItem{Label: "Operating System", Value: osInfo.Caption, Detail: detail})
		if osInfo.Caption != "" {
			info.Platform = osInfo.Caption
		}
	}

	if computer, err := winapi.QueryComputerSystem(); err == nil {
		if computer.SystemType != "" {
			info.SystemType = computer.SystemType
		}
		items = append(items, types.HardwareItem{
			Label:  "System Model",
			Value:  strings.Join(nonEmpty(computer.Manufacturer, computer.Model), " "),
			Detail: computer.SystemType,
		})
	}

	if bios, err := winapi.QueryBIOS(); err == nil {
		info.Firmware = strings.TrimSpace(bios.Manufacturer + " " + bios.Version)
		items = append(items, types.HardwareItem{
			Label:  "BIOS / Firmware",
			Value:  info.Firmware,
			Detail: dateOnly(bios.ReleaseDate),
		})
	}

	if disks, err := winapi.QueryPhysicalDisks(); err == nil {
		// The Storage namespace reports the real bus; Win32_DiskDrive calls every
		// modern drive "SCSI" because that is the driver stack it sits on.
		media, mediaErr := winapi.QueryPhysicalDiskMedia()
		busByDisk := map[uint32]string{}
		if mediaErr == nil {
			for _, entry := range media {
				busByDisk[entry.Index] = busTypeLabel(entry.BusType, entry.MediaType)
			}
		}

		for _, disk := range disks {
			capacity := float64(disk.Size) / (1024 * 1024 * 1024)
			detail := busByDisk[disk.Index]
			if detail == "" {
				detail = disk.InterfaceType
			}
			if detail != "" && capacity > 0 {
				detail += " · "
			}
			if capacity > 0 {
				detail += fmt.Sprintf("%.0f GB", capacity)
			}
			items = append(items, types.HardwareItem{Label: "Storage Device", Value: disk.Model, Detail: detail})
		}
	}

	// Secure Boot is a firmware state, not a WMI field on every machine, so it
	// is reported as unknown unless the registry can be read.
	info.SecureBoot = secureBootState()
	info.Hypervisor = hypervisorState()

	info.Items = items
	c.Info = info
	c.lastAt = time.Now()
	c.loaded = true
}

func (c *HardwareCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}

// dateOnly trims a firmware release date to its day part. The WMI value has no
// meaningful time, so showing 00:00:00 only adds noise.
func dateOnly(value string) string {
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		return value[:10]
	}
	return value
}

// busTypeLabel turns a STORAGE_BUS_TYPE value into the short label the hardware
// card shows, falling back to the media type when the bus is unknown.
func busTypeLabel(busType uint16, mediaType uint16) string {
	switch busType {
	case 17:
		return "NVMe"
	case 11:
		return "SATA"
	case 10:
		return "SAS"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 14:
		return "Virtual"
	}
	return mediaTypeName(mediaType)
}
