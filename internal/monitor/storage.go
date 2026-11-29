package monitor

import (
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// Drive metadata comes from WMI and changes only when hardware is plugged in,
// so it is cached far longer than the usage numbers.
const driveMetadataTTL = 30 * time.Second

type StorageCollector struct {
	mu        sync.Mutex
	perf      *perfCounters
	drives    []types.DriveInfo
	drivesAt  time.Time
	drivesOK  bool
	lastError error
}

func NewStorageCollector(perf *perfCounters) *StorageCollector {
	return &StorageCollector{perf: perf}
}

func (c *StorageCollector) Prime() {
	c.refreshDrives()
}

func (c *StorageCollector) Collect() types.StorageStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.drivesOK || time.Since(c.drivesAt) > driveMetadataTTL {
		c.refreshDrivesLocked()
	}

	// Usage is refreshed every tick from the Win32 API through gopsutil; only
	// the descriptive fields come from the cached WMI result.
	drives := make([]types.DriveInfo, 0, len(c.drives))
	var total, used, free uint64

	for _, cached := range c.drives {
		drive := cached
		if usage, err := disk.Usage(cached.Mount); err == nil && usage.Total > 0 {
			drive.Total = float64(usage.Total) / (1024 * 1024 * 1024)
			drive.Used = float64(usage.Used) / (1024 * 1024 * 1024)
			total += usage.Total
			used += usage.Used
			free += usage.Free
		} else {
			// Fall back to the last known capacity rather than dropping the
			// volume from the list when a drive is briefly unavailable.
			total += uint64(drive.Total * 1024 * 1024 * 1024)
			used += uint64(drive.Used * 1024 * 1024 * 1024)
			free += uint64((drive.Total - drive.Used) * 1024 * 1024 * 1024)
		}
		drives = append(drives, drive)
	}

	stats := types.StorageStats{
		TotalBytes:  total,
		UsedBytes:   used,
		FreeBytes:   free,
		VolumeCount: len(drives),
		Drives:      drives,
		SystemDrive: systemDriveLetter(),
	}
	if total > 0 {
		stats.UsedPercent = round1(float64(used) / float64(total) * 100)
	}

	if value, ok := c.perf.value(pdhDiskRead); ok {
		stats.ReadBps = value
	}
	if value, ok := c.perf.value(pdhDiskWrite); ok {
		stats.WriteBps = value
	}
	if value, ok := c.perf.value(pdhDiskBusy); ok {
		// % Disk Time can exceed 100 on multi-queue NVMe drives because it sums
		// per-request busy time; clamp it to a percentage the UI can draw.
		if value > 100 {
			value = 100
		}
		stats.BusyPercent = round1(value)
	}

	return stats
}

func (c *StorageCollector) refreshDrives() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refreshDrivesLocked()
}

func (c *StorageCollector) refreshDrivesLocked() {
	volumes, err := winapi.QueryLogicalDisks()
	if err != nil {
		c.lastError = err
		return
	}

	diskIndex := winapi.DriveToPhysicalDisk()
	media, mediaErr := winapi.QueryPhysicalDiskMedia()
	physical, physicalErr := winapi.QueryPhysicalDisks()

	// Volumes map to a disk number; the Storage namespace rows carry their own
	// disk number, so build the lookup by index instead of by slice position.
	mediaByIndex := map[uint32]winapi.PhysicalDiskMedia{}
	if mediaErr == nil {
		for _, entry := range media {
			mediaByIndex[entry.Index] = entry
		}
	}

	systemDrive := systemDriveLetter()
	drives := make([]types.DriveInfo, 0, len(volumes))

	for _, volume := range volumes {
		letter := strings.TrimSuffix(volume.DeviceID, ":")
		drive := types.DriveInfo{
			Name:       volume.VolumeName,
			Mount:      volume.DeviceID,
			Total:      float64(volume.Size) / (1024 * 1024 * 1024),
			Used:       float64(volume.Size-volume.FreeSpace) / (1024 * 1024 * 1024),
			FileSystem: volume.FileSystem,
			Health:     "Unknown",
			IsSystem:   letter == systemDrive,
		}
		if drive.Name == "" {
			if drive.IsSystem {
				drive.Name = "System"
			} else {
				drive.Name = "Local Disk"
			}
		}

		index := diskIndex[letter]
		disk, hasDisk := mediaByIndex[index]

		drive.Type = c.describeDrive(hasDisk, disk, physical, physicalErr)
		drive.Health = driveHealth(hasDisk, disk)

		drives = append(drives, drive)
	}

	if len(drives) > 0 {
		c.drives = drives
		c.drivesOK = true
		c.drivesAt = time.Now()
		c.lastError = nil
	}
}

// describeDrive builds a short media label. NVMe, SSD and HDD are the only
// distinctions a user acts on, so the label names the bus and the media.
func (c *StorageCollector) describeDrive(hasDisk bool, disk winapi.PhysicalDiskMedia, physical []winapi.PhysicalDiskInfo, physicalErr error) string {
	if hasDisk {
		bus := busTypeName(disk.BusType)
		mediaType := mediaTypeName(disk.MediaType)

		switch {
		case strings.EqualFold(bus, "NVMe"):
			return "NVMe SSD"
		case mediaType != "" && bus != "":
			return mediaType + " · " + bus
		case mediaType != "":
			return mediaType
		case bus != "":
			return bus
		}
	}

	// Without the Storage namespace, Win32_DiskDrive still names the interface.
	if physicalErr == nil && len(physical) == 1 {
		model := strings.ToUpper(physical[0].Model)
		if strings.Contains(model, "NVME") {
			return "NVMe SSD"
		}
		if strings.Contains(strings.ToLower(physical[0].MediaType), "fixed") {
			return "Fixed disk"
		}
	}

	return "Volume"
}

func driveHealth(hasDisk bool, disk winapi.PhysicalDiskMedia) string {
	if !hasDisk {
		return "Unknown"
	}
	switch disk.HealthStatus {
	case 0:
		return "Healthy"
	case 1:
		return "Warning"
	case 2:
		return "Unhealthy"
	default:
		return "Unknown"
	}
}

func mediaTypeName(mediaType uint16) string {
	// MSFT_PhysicalDisk MediaType: 0 unspecified, 3 HDD, 4 SSD, 5 SCM.
	switch mediaType {
	case 3:
		return "HDD"
	case 4:
		return "SSD"
	case 5:
		return "Storage class memory"
	default:
		return ""
	}
}

func busTypeName(busType uint16) string {
	// MSFT_PhysicalDisk BusType values from the STORAGE_BUS_TYPE enum.
	switch busType {
	case 1:
		return "SCSI"
	case 2:
		return "ATAPI"
	case 3:
		return "ATA"
	case 4:
		return "1394"
	case 5:
		return "SSA"
	case 6:
		return "Fibre Channel"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 9:
		return "iSCSI"
	case 10:
		return "SAS"
	case 11:
		return "SATA"
	case 12:
		return "SD"
	case 13:
		return "MMC"
	case 14:
		return "Virtual"
	case 15:
		return "File backed virtual"
	case 16:
		return "Storage Spaces"
	case 17:
		return "NVMe"
	case 18:
		return "SCM"
	case 19:
		return "UFS"
	default:
		return ""
	}
}

func (c *StorageCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}
