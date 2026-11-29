package monitor

import (
	"sync"
	"time"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// Memory hardware details never change at runtime, so they are read once and
// reused. WMI returns them in about 50ms, but there is no reason to pay that
// cost on every tick.
const memoryHardwareTTL = 10 * time.Minute

type MemoryCollector struct {
	mu        sync.Mutex
	perf      *perfCounters
	hardware  winapi.MemoryHardware
	hwOK      bool
	hwAt      time.Time
	lastError error
}

func NewMemoryCollector(perf *perfCounters) *MemoryCollector {
	return &MemoryCollector{perf: perf}
}

func (c *MemoryCollector) Collect() types.MemoryStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	status, err := winapi.GlobalMemory()
	if err != nil {
		c.lastError = err
		return types.MemoryStats{}
	}

	stats := types.MemoryStats{
		Total:       status.TotalPhys,
		Available:   status.AvailPhys,
		Used:        status.TotalPhys - status.AvailPhys,
		UsedPercent: round1(status.LoadPercent),
	}

	// Committed bytes exceed physical RAM on every Windows machine because the
	// commit limit includes the page file. Read it from PDH, which reports both.
	if value, ok := c.perf.value(pdhCommitted); ok {
		stats.Committed = uint64(value)
	}
	if value, ok := c.perf.value(pdhCommitLimit); ok {
		stats.CommitLimit = uint64(value)
	}

	// Standby and modified pages are reclaimable cache: the part of "used"
	// Windows would hand back under pressure.
	cached := 0.0
	for _, counter := range []string{pdhStandbyNorm, pdhStandbyRes, pdhStandbyCore, pdhModified} {
		if value, ok := c.perf.value(counter); ok {
			cached += value
		}
	}
	if cached > 0 {
		stats.Cached = uint64(cached)
	}
	if value, ok := c.perf.value(pdhFreeZero); ok && stats.Available == 0 {
		stats.Available = uint64(value)
	}

	// Firmware-reserved memory is the gap between installed modules and what
	// Windows can address. It only appears when module sizes are known.
	c.ensureHardware()
	installed := uint64(0)
	for _, module := range c.hardware.Modules {
		installed += uint64(module.CapacityGB * 1024 * 1024 * 1024)
	}
	if installed > stats.Total {
		stats.HardwareReserved = installed - stats.Total
	}

	stats.SpeedMTs = c.hardware.SpeedMTs
	stats.SlotsUsed = len(c.hardware.Modules)
	stats.SlotsTotal = c.hardware.SlotsTotal
	stats.FormFactor = c.hardware.FormFactor
	stats.MemoryType = c.hardware.MemoryType
	stats.Modules = make([]types.MemoryModule, 0, len(c.hardware.Modules))
	for _, module := range c.hardware.Modules {
		stats.Modules = append(stats.Modules, types.MemoryModule{
			Slot:         module.Slot,
			CapacityGB:   round2(module.CapacityGB),
			SpeedMTs:     module.SpeedMTs,
			Manufacturer: module.Manufacturer,
			PartNumber:   module.PartNumber,
		})
	}

	c.lastError = nil
	return stats
}

func (c *MemoryCollector) ensureHardware() {
	if c.hwOK && time.Since(c.hwAt) < memoryHardwareTTL {
		return
	}
	hardware, err := winapi.QueryMemoryHardware()
	if err != nil {
		c.lastError = err
		return
	}
	c.hardware = hardware
	c.hwOK = true
	c.hwAt = time.Now()
}

func (c *MemoryCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}
