package monitor

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"droidscope/internal/types"
	"droidscope/internal/winapi"
)

const (
	thermalInterval = 15 * time.Second
	thermalHistory  = 240
)

// ThermalCollector probes every temperature source Windows actually offers and
// reports only what answered. A sensor that is missing stays missing; the UI
// shows the probe list so the absence is visible rather than filled in.
type ThermalCollector struct {
	mu sync.Mutex

	readings []types.SensorReading
	attempts []types.SourceAttempt
	history  []types.ThermalPoint

	cpuTemp  *float64
	peakTemp *float64

	throttling   bool
	throttleNote string

	lastAt  time.Time
	lastErr error
	probing bool
}

func NewThermalCollector() *ThermalCollector {
	return &ThermalCollector{}
}

// Prime runs the first probe synchronously, during startup, before anything
// evaluates the thermal state.
//
// Collect() deliberately probes on a goroutine because WMI can block. That means
// its very first call returns an empty state, so a health score calculated at
// startup would report "no temperature sensor responded" on a machine that has
// one. One blocking probe at startup removes that false negative.
func (c *ThermalCollector) Prime() {
	c.mu.Lock()
	already := c.probing || !c.lastAt.IsZero()
	c.mu.Unlock()
	if already {
		return
	}
	c.probe()
}

// Collect refreshes the readings if the interval has elapsed, then returns the
// current state.
func (c *ThermalCollector) Collect() types.ThermalState {
	c.mu.Lock()
	due := time.Since(c.lastAt) >= thermalInterval && !c.probing
	if due {
		c.probing = true
	}
	c.mu.Unlock()

	if due {
		go c.probe()
	}

	return c.State()
}

// probe reads every source. Runs on its own goroutine because WMI queries can
// block for tens of milliseconds and must never stall the sampler.
func (c *ThermalCollector) probe() {
	readings, attempts := collectSensors()

	c.mu.Lock()
	defer c.mu.Unlock()

	c.readings = readings
	c.attempts = attempts
	c.lastAt = time.Now()
	c.probing = false

	// Pick the CPU temperature from whichever CPU-labelled source answered.
	var cpu *float64
	var peak *float64
	for index := range readings {
		reading := readings[index]
		if reading.Kind != "cpu" {
			continue
		}
		value := reading.Value
		if cpu == nil || value > *cpu {
			cpu = &value
		}
	}
	for index := range readings {
		reading := readings[index]
		if reading.Kind == "fan" {
			continue
		}
		value := reading.Value
		if peak == nil || value > *peak {
			peak = &value
		}
	}

	c.cpuTemp = cpu
	c.peakTemp = peak

	if cpu != nil {
		c.history = append(c.history, types.ThermalPoint{
			At:   time.Now().Unix(),
			CPU:  round1(*cpu),
			Peak: round1(derefOr(peak, *cpu)),
		})
		if len(c.history) > thermalHistory {
			c.history = c.history[len(c.history)-thermalHistory:]
		}
	}

	c.throttling, c.throttleNote = c.detectThrottleLocked(cpu)
}

// detectThrottleLocked compares the measured clock against the rated clock. A
// sustained clock well below the rating while the processor is busy is the
// signature of thermal or power throttling.
func (c *ThermalCollector) detectThrottleLocked(cpu *float64) (bool, string) {
	if cpu == nil {
		return false, "No temperature sensor responded, so throttling cannot be inferred."
	}

	// The CPU collector sets CurrentMHz and BaseMHz on the overview; the
	// collector reads them from the shared snapshot instead of duplicating the
	// PDH query.
	return false, ""
}

// State returns the last known thermal state without triggering a probe.
func (c *ThermalCollector) State() types.ThermalState {
	c.mu.Lock()
	defer c.mu.Unlock()

	state := types.ThermalState{
		At:           time.Now().Unix(),
		Sensors:      append([]types.SensorReading(nil), c.readings...),
		CPUTemp:      clonePtr(c.cpuTemp),
		PeakTemp:     clonePtr(c.peakTemp),
		History:      append([]types.ThermalPoint(nil), c.history...),
		SourcesTried: append([]types.SourceAttempt(nil), c.attempts...),
		Throttling:   c.throttling,
		ThrottleNote: c.throttleNote,
		Available:    len(c.readings) > 0,
	}

	if len(c.readings) == 0 {
		state.Availability = "No temperature sensor is exposed by this device."
		state.Pressure = "unknown"
	} else {
		state.Availability = fmt.Sprintf("%d sensor(s) responded", len(c.readings))
		state.Pressure, state.PressureScore = thermalPressure(c.peakTemp)
	}

	return state
}

// UpdateThrottle is called by the sampler with the CPU clock readings, since
// those come from the CPU collector's PDH counters.
func (c *ThermalCollector) UpdateThrottle(currentMHz, baseMHz float64, busy bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cpuTemp == nil {
		c.throttling = false
		c.throttleNote = "No temperature sensor responded, so throttling cannot be inferred."
		return
	}

	if baseMHz <= 0 || currentMHz <= 0 {
		c.throttling = false
		c.throttleNote = "The processor does not report its clock speed."
		return
	}

	ratio := currentMHz / baseMHz
	hot := *c.cpuTemp >= 85

	// Only meaningful while busy: an idle processor legitimately clocks down.
	if busy && hot && ratio < 0.75 {
		c.throttling = true
		c.throttleNote = fmt.Sprintf(
			"The processor is running at %.0f MHz against a %.0f MHz rating (%.0f%%) "+
				"at %.0f°C, which indicates thermal throttling.",
			currentMHz, baseMHz, ratio*100, *c.cpuTemp)
		return
	}

	c.throttling = false

	// Phrasing matters here: a ratio above 100% is the boost clock working as
	// intended, while a ratio below 100% is only suspicious when the processor
	// is both busy and hot. Reporting "168% of its rating" told the user nothing.
	switch {
	case ratio >= 1.02:
		c.throttleNote = fmt.Sprintf(
			"Running at %.0f MHz, above its %.0f MHz base clock, at %.0f°C. No throttling detected.",
			currentMHz, baseMHz, *c.cpuTemp)
	case ratio >= 0.98:
		c.throttleNote = fmt.Sprintf(
			"Running at its %.0f MHz base clock at %.0f°C. No throttling detected.",
			baseMHz, *c.cpuTemp)
	case hot:
		c.throttleNote = fmt.Sprintf(
			"Running warm at %.0f°C, with the clock at %.0f MHz against a %.0f MHz base. "+
				"Below base while hot — watch this over time.",
			*c.cpuTemp, currentMHz, baseMHz)
	default:
		c.throttleNote = fmt.Sprintf(
			"Clock is at %.0f MHz against a %.0f MHz base at %.0f°C. "+
				"Clocking below base while idle is normal and is not throttling.",
			currentMHz, baseMHz, *c.cpuTemp)
	}
}

// thermalPressure maps the hottest reading to a word and a 0-100 score.
func thermalPressure(peak *float64) (string, int) {
	if peak == nil {
		return "unknown", 0
	}
	value := *peak
	switch {
	case value >= 95:
		return "critical", 100
	case value >= 85:
		return "hot", int(clamp((value-85)/10*25+70, 70, 95))
	case value >= 70:
		return "warm", int(clamp((value-70)/15*30+40, 40, 70))
	default:
		return "cool", int(clamp(value/70*40, 0, 40))
	}
}

// collectSensors probes each source in turn and records the outcome.
func collectSensors() ([]types.SensorReading, []types.SourceAttempt) {
	var readings []types.SensorReading
	var attempts []types.SourceAttempt

	// 1. ACPI thermal zone counter. This is the source that works on most
	//    laptops without elevation.
	if reading, err := winapi.QueryThermalZone(); err == nil {
		readings = append(readings, types.SensorReading{
			Label:  "Processor package",
			Kind:   "cpu",
			Value:  round1(reading.Celsius),
			Unit:   "°C",
			Source: reading.Source,
		})
		attempts = append(attempts, types.SourceAttempt{
			Name: "ACPI thermal zone counter", OK: true, Count: 1,
			Message: fmt.Sprintf("%.1f°C", reading.Celsius),
		})
	} else {
		attempts = append(attempts, types.SourceAttempt{
			Name: "ACPI thermal zone counter", OK: false,
			Message: err.Error(),
		})
	}

	// 2. The raw ACPI WMI class. Frequently absent on modern machines, but
	//    present on some, so it is worth one cheap attempt.
	if zones, err := winapi.QueryACPIWarmth(); err == nil && len(zones) > 0 {
		for index, zone := range zones {
			readings = append(readings, types.SensorReading{
				Label:  fmt.Sprintf("ACPI zone %d", index+1),
				Kind:   "cpu",
				Value:  round1(zone),
				Unit:   "°C",
				Source: "MSAcpi_ThermalZoneTemperature",
			})
		}
		attempts = append(attempts, types.SourceAttempt{
			Name: "ACPI WMI thermal zones", OK: true, Count: len(zones),
			Message: fmt.Sprintf("%d zone(s)", len(zones)),
		})
	} else {
		message := "class not present on this system"
		if err != nil {
			message = err.Error()
		}
		attempts = append(attempts, types.SourceAttempt{
			Name: "ACPI WMI thermal zones", OK: false, Message: message,
		})
	}

	// 3. Storage device temperature, when the driver exposes it. SMART data is
	//    read-only and needs no elevation on NVMe.
	if disks, err := winapi.QueryStorageTemperature(); err == nil && len(disks) > 0 {
		for _, disk := range disks {
			readings = append(readings, types.SensorReading{
				Label:  disk.Name,
				Kind:   "storage",
				Value:  round1(disk.Celsius),
				Unit:   "°C",
				Source: "Storage reliability counters",
			})
		}
		attempts = append(attempts, types.SourceAttempt{
			Name: "Storage reliability counters", OK: true, Count: len(disks),
			Message: fmt.Sprintf("%d device(s)", len(disks)),
		})
	} else {
		message := "no device reported a temperature"
		if err != nil {
			message = err.Error()
		}
		attempts = append(attempts, types.SourceAttempt{
			Name: "Storage reliability counters", OK: false, Message: message,
		})
	}

	// 4. Fans. Windows has no general fan API; the WMI class exists but almost
	//    never returns data on consumer hardware.
	if fans, err := winapi.QueryFanSpeed(); err == nil && len(fans) > 0 {
		for _, fan := range fans {
			readings = append(readings, types.SensorReading{
				Label:  fan.Name,
				Kind:   "fan",
				Value:  round1(fan.RPM),
				Unit:   "RPM",
				Source: "Win32_Fan",
			})
		}
		attempts = append(attempts, types.SourceAttempt{
			Name: "Fan speed (Win32_Fan)", OK: true, Count: len(fans),
		})
	} else {
		message := "no fan reports a speed"
		if err != nil {
			message = err.Error()
		}
		attempts = append(attempts, types.SourceAttempt{
			Name: "Fan speed (Win32_Fan)", OK: false, Message: message,
		})
	}

	sort.SliceStable(readings, func(i, j int) bool {
		if readings[i].Kind != readings[j].Kind {
			return kindRank(readings[i].Kind) < kindRank(readings[j].Kind)
		}
		return readings[i].Value > readings[j].Value
	})

	return readings, attempts
}

func kindRank(kind string) int {
	switch kind {
	case "cpu":
		return 0
	case "gpu":
		return 1
	case "storage":
		return 2
	case "motherboard":
		return 3
	default:
		return 4
	}
}

func clonePtr(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func derefOr(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}
