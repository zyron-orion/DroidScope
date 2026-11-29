package monitor

import (
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

// The ACPI thermal query costs about 20ms warm and over a second on the first
// call, so it runs in the background on its own cadence and never on the startup
// path. Temperature moves slowly; checking it every 15 seconds is enough.
const temperatureInterval = 15 * time.Second

type CPUCollector struct {
	mu     sync.Mutex
	perf   *perfCounters
	info   winapi.ProcessorInfo
	infoOK bool

	tempMu        sync.Mutex
	temperature   *float64
	tempSource    string
	tempCheckedAt time.Time
	tempBusy      bool

	lastError error
}

func NewCPUCollector(perf *perfCounters) *CPUCollector {
	return &CPUCollector{perf: perf}
}

func (c *CPUCollector) Collect() types.CPUStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.infoOK {
		// Win32_Processor takes about 1.6s on a cold WMI connection, so it is
		// read once and retried on the next tick if the first attempt fails.
		info, err := winapi.QueryProcessor()
		if err == nil {
			c.info = info
			c.infoOK = true
			c.lastError = nil
		} else {
			c.lastError = err
		}
	}

	stats := types.CPUStats{
		Model:   c.info.Model,
		Vendor:  c.info.Vendor,
		Cores:   c.info.Cores,
		Threads: c.info.Threads,
		BaseMHz: c.info.MaxMHz,
		L2KB:    c.info.L2KB,
		L3KB:    c.info.L3KB,
		Socket:  c.info.Socket,
	}

	// cpu.Percent(0) measures against the previous call, so the polling cadence
	// defines the averaging window and no blocking sleep is needed.
	if percents, err := cpu.Percent(0, true); err == nil && len(percents) > 0 {
		total := 0.0
		stats.CoreLoads = make([]types.CoreLoad, len(percents))
		for index, percent := range percents {
			stats.CoreLoads[index] = types.CoreLoad{Index: index, Load: round1(percent)}
			total += percent
		}
		stats.Usage = round1(total / float64(len(percents)))
		if stats.Threads == 0 {
			stats.Threads = len(percents)
		}
	} else if err != nil {
		c.lastError = err
	}

	if value, ok := c.perf.value(pdhCPUFreq); ok && c.info.MaxMHz > 0 {
		// % Processor Performance is relative to the nominal clock speed.
		stats.CurrentMHz = round1(c.info.MaxMHz * value / 100)
	}
	if value, ok := c.perf.value(pdhQueueLen); ok {
		stats.QueueLength = round1(value)
	}
	if stats.CurrentMHz == 0 {
		stats.CurrentMHz = stats.BaseMHz
	}

	stats.Temperature, stats.TempSource = c.temperatureState()
	c.scheduleTemperature()

	return stats
}

// temperatureState returns the most recent ACPI reading. A nil temperature is
// reported as unavailable rather than filled with a guess.
func (c *CPUCollector) temperatureState() (*float64, string) {
	c.tempMu.Lock()
	defer c.tempMu.Unlock()

	if c.tempSource == "" {
		return nil, "reading"
	}
	return c.temperature, c.tempSource
}

// scheduleTemperature refreshes the ACPI reading in the background. The first
// query can block for several seconds, which would stall the startup snapshot
// if it ran inline, so it is started after the first tick and never blocks.
func (c *CPUCollector) scheduleTemperature() {
	c.tempMu.Lock()
	if c.tempBusy {
		c.tempMu.Unlock()
		return
	}
	if !c.tempCheckedAt.IsZero() && time.Since(c.tempCheckedAt) < temperatureInterval {
		c.tempMu.Unlock()
		return
	}
	c.tempBusy = true
	c.tempCheckedAt = time.Now()
	c.tempMu.Unlock()

	go func() {
		reading, err := winapi.QueryThermalZone()

		c.tempMu.Lock()
		defer c.tempMu.Unlock()
		c.tempBusy = false

		if err != nil {
			c.temperature = nil
			c.tempSource = "unavailable"
			return
		}
		value := round1(reading.Celsius)
		c.temperature = &value
		c.tempSource = reading.Source
	}()
}

func (c *CPUCollector) LastError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastError
}
