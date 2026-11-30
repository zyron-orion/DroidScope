package monitor

import (
	"sort"
	"sync"
	"time"

	"droidscope/internal/i18n"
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
//
// The probe stores facts, not sentences: sensor labels, probe results and the
// clock comparison are recorded in a language-neutral form and turned into prose
// in StateLang, so the same probe can answer in English or Persian.
type ThermalCollector struct {
	mu sync.Mutex

	readings []thermalSensor
	attempts []thermalAttempt
	history  []types.ThermalPoint

	cpuTemp  *float64
	peakTemp *float64

	throttling bool
	throttle   throttleFacts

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
// current state in English.
func (c *ThermalCollector) Collect() types.ThermalState {
	return c.CollectLang(i18n.EN)
}

// CollectLang refreshes the readings if the interval has elapsed, then returns
// the current state with its prose rendered in lang. The probe itself runs in the
// background and records facts, so the language only decides how this return
// value is written.
func (c *ThermalCollector) CollectLang(lang i18n.Lang) types.ThermalState {
	c.mu.Lock()
	due := time.Since(c.lastAt) >= thermalInterval && !c.probing
	if due {
		c.probing = true
	}
	c.mu.Unlock()

	if due {
		go c.probe()
	}

	return c.StateLang(lang)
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
		if reading.kind != "cpu" {
			continue
		}
		value := reading.value
		if cpu == nil || value > *cpu {
			cpu = &value
		}
	}
	for index := range readings {
		reading := readings[index]
		if reading.kind == "fan" {
			continue
		}
		value := reading.value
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

	c.throttling, c.throttle = c.detectThrottleLocked(cpu)
}

// detectThrottleLocked compares the measured clock against the rated clock. A
// sustained clock well below the rating while the processor is busy is the
// signature of thermal or power throttling.
func (c *ThermalCollector) detectThrottleLocked(cpu *float64) (bool, throttleFacts) {
	if cpu == nil {
		return false, throttleFacts{situation: throttleNoSensor}
	}

	// The CPU collector sets CurrentMHz and BaseMHz on the overview; the
	// collector reads them from the shared snapshot instead of duplicating the
	// PDH query.
	return false, throttleFacts{situation: throttleSilent}
}

// throttleSituation names which sentence describes the clock reading. Storing
// the case instead of the finished sentence is what lets UpdateThrottle keep its
// numbers and StateLang write the sentence in the requested language.
type throttleSituation int

const (
	// throttleSilent is the state a probe leaves behind: readings are fresh but
	// no clock comparison has been made yet, so there is no note.
	throttleSilent throttleSituation = iota
	throttleNoSensor
	throttleNoClock
	throttleThermal
	throttleAboveBase
	throttleAtBase
	throttleWarmBelowBase
	throttleIdleBelowBase
)

// throttleFacts is the clock comparison behind the note on the thermal page: the
// case that fired plus the numbers that go into its sentence.
type throttleFacts struct {
	situation  throttleSituation
	currentMHz float64
	baseMHz    float64
	ratio      float64
	tempC      float64
}

// sentence renders the note in lang.
func (f throttleFacts) sentence(lang i18n.Lang) string {
	switch f.situation {
	case throttleNoSensor:
		return i18n.T(lang, "thermal.throttle.noSensor", nil)
	case throttleNoClock:
		return i18n.T(lang, "thermal.throttle.noClock", nil)
	case throttleThermal:
		return i18n.T(lang, "thermal.throttle.thermal", i18n.Args(
			"current", i18n.Fixed(f.currentMHz, 0),
			"base", i18n.Fixed(f.baseMHz, 0),
			"ratio", i18n.Fixed(f.ratio*100, 0),
			"temp", i18n.Fixed(f.tempC, 0)))
	case throttleAboveBase:
		return i18n.T(lang, "thermal.throttle.aboveBase", i18n.Args(
			"current", i18n.Fixed(f.currentMHz, 0),
			"base", i18n.Fixed(f.baseMHz, 0),
			"temp", i18n.Fixed(f.tempC, 0)))
	case throttleAtBase:
		return i18n.T(lang, "thermal.throttle.atBase", i18n.Args(
			"base", i18n.Fixed(f.baseMHz, 0),
			"temp", i18n.Fixed(f.tempC, 0)))
	case throttleWarmBelowBase:
		return i18n.T(lang, "thermal.throttle.warmBelowBase", i18n.Args(
			"temp", i18n.Fixed(f.tempC, 0),
			"current", i18n.Fixed(f.currentMHz, 0),
			"base", i18n.Fixed(f.baseMHz, 0)))
	case throttleIdleBelowBase:
		return i18n.T(lang, "thermal.throttle.idleBelowBase", i18n.Args(
			"current", i18n.Fixed(f.currentMHz, 0),
			"base", i18n.Fixed(f.baseMHz, 0),
			"temp", i18n.Fixed(f.tempC, 0)))
	default:
		return ""
	}
}

// sensorLabel says where a sensor's label comes from. A label this package
// writes can be translated; a name the device reported cannot.
type sensorLabel int

const (
	labelDeviceName sensorLabel = iota
	labelProcessorPackage
	labelACPIZone
)

// thermalSensor is one reading before its label is rendered: the label is kept
// as a case plus the number that belongs in it, never as finished prose.
type thermalSensor struct {
	label  sensorLabel
	name   string
	zone   int
	kind   string
	value  float64
	unit   string
	source string
}

// labelText writes the sensor's label in lang.
func (s thermalSensor) labelText(lang i18n.Lang) string {
	switch s.label {
	case labelProcessorPackage:
		return i18n.T(lang, "thermal.sensor.processorPackage", nil)
	case labelACPIZone:
		return i18n.T(lang, "thermal.sensor.acpiZone", i18n.Args("n", s.zone))
	default:
		return s.name
	}
}

// probeMessage says what one probe attempt reported. The sentences this package
// writes are translated; messageError carries Windows' own text, which is shown
// verbatim in every language.
type probeMessage int

const (
	messageNone probeMessage = iota
	messageError
	messageCelsius
	messageZones
	messageDevices
	messageNoClass
	messageNoDeviceTemperature
	messageNoFanSpeed
)

// thermalAttempt is one source probe before its message is rendered.
type thermalAttempt struct {
	name    string
	ok      bool
	count   int
	message probeMessage
	value   float64 // the reading behind messageCelsius
	err     string  // the operating system's text behind messageError
}

// messageText writes the outcome of one probe in lang.
func (a thermalAttempt) messageText(lang i18n.Lang) string {
	switch a.message {
	case messageError:
		return a.err
	case messageCelsius:
		return i18n.T(lang, "thermal.probe.celsius",
			i18n.Args("value", i18n.Fixed(a.value, 1)))
	case messageZones:
		return i18n.T(lang, "thermal.probe.zones", i18n.Args("n", a.count))
	case messageDevices:
		return i18n.T(lang, "thermal.probe.devices", i18n.Args("n", a.count))
	case messageNoClass:
		return i18n.T(lang, "thermal.probe.noClass", nil)
	case messageNoDeviceTemperature:
		return i18n.T(lang, "thermal.probe.noDeviceTemperature", nil)
	case messageNoFanSpeed:
		return i18n.T(lang, "thermal.probe.noFanSpeed", nil)
	default:
		return ""
	}
}

// State returns the last known thermal state in English without triggering a
// probe.
func (c *ThermalCollector) State() types.ThermalState {
	return c.StateLang(i18n.EN)
}

// StateLang returns the last known thermal state without triggering a probe,
// with every sentence rendered in lang.
func (c *ThermalCollector) StateLang(lang i18n.Lang) types.ThermalState {
	c.mu.Lock()
	defer c.mu.Unlock()

	state := types.ThermalState{
		At:           time.Now().Unix(),
		Sensors:      renderSensors(c.readings, lang),
		CPUTemp:      clonePtr(c.cpuTemp),
		PeakTemp:     clonePtr(c.peakTemp),
		History:      append([]types.ThermalPoint(nil), c.history...),
		SourcesTried: renderAttempts(c.attempts, lang),
		Throttling:   c.throttling,
		ThrottleNote: c.throttle.sentence(lang),
		Available:    len(c.readings) > 0,
	}

	if len(c.readings) == 0 {
		state.Availability = i18n.T(lang, "thermal.availability.none", nil)
		state.Pressure = "unknown"
	} else {
		state.Availability = i18n.T(lang, "thermal.availability.count",
			i18n.Args("n", len(c.readings)))
		state.Pressure, state.PressureScore = thermalPressure(c.peakTemp)
	}

	return state
}

// renderSensors turns the stored readings into the payload, writing each label in
// lang. A name the device reported is passed through unchanged.
func renderSensors(readings []thermalSensor, lang i18n.Lang) []types.SensorReading {
	if len(readings) == 0 {
		return nil
	}
	out := make([]types.SensorReading, 0, len(readings))
	for _, reading := range readings {
		out = append(out, types.SensorReading{
			Label:  reading.labelText(lang),
			Kind:   reading.kind,
			Value:  reading.value,
			Unit:   reading.unit,
			Source: reading.source,
		})
	}
	return out
}

// renderAttempts turns the stored probes into the payload, writing each outcome
// in lang.
func renderAttempts(attempts []thermalAttempt, lang i18n.Lang) []types.SourceAttempt {
	if len(attempts) == 0 {
		return nil
	}
	out := make([]types.SourceAttempt, 0, len(attempts))
	for _, attempt := range attempts {
		out = append(out, types.SourceAttempt{
			Name:    attempt.name,
			OK:      attempt.ok,
			Count:   attempt.count,
			Message: attempt.messageText(lang),
		})
	}
	return out
}

// UpdateThrottle is called by the sampler with the CPU clock readings, since
// those come from the CPU collector's PDH counters. It records the case and the
// numbers; the sentence is written when the state is requested.
func (c *ThermalCollector) UpdateThrottle(currentMHz, baseMHz float64, busy bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cpuTemp == nil {
		c.throttling = false
		c.throttle = throttleFacts{situation: throttleNoSensor}
		return
	}

	if baseMHz <= 0 || currentMHz <= 0 {
		c.throttling = false
		c.throttle = throttleFacts{situation: throttleNoClock}
		return
	}

	ratio := currentMHz / baseMHz
	hot := *c.cpuTemp >= 85

	// Only meaningful while busy: an idle processor legitimately clocks down.
	if busy && hot && ratio < 0.75 {
		c.throttling = true
		c.throttle = throttleFacts{
			situation:  throttleThermal,
			currentMHz: currentMHz,
			baseMHz:    baseMHz,
			ratio:      ratio,
			tempC:      *c.cpuTemp,
		}
		return
	}

	c.throttling = false

	// Phrasing matters here: a ratio above 100% is the boost clock working as
	// intended, while a ratio below 100% is only suspicious when the processor
	// is both busy and hot. Reporting "168% of its rating" told the user nothing.
	facts := throttleFacts{currentMHz: currentMHz, baseMHz: baseMHz, tempC: *c.cpuTemp}
	switch {
	case ratio >= 1.02:
		facts.situation = throttleAboveBase
	case ratio >= 0.98:
		facts.situation = throttleAtBase
	case hot:
		facts.situation = throttleWarmBelowBase
	default:
		facts.situation = throttleIdleBelowBase
	}
	facts.ratio = ratio
	c.throttle = facts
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

// collectSensors probes each source in turn and records the outcome as facts.
func collectSensors() ([]thermalSensor, []thermalAttempt) {
	var readings []thermalSensor
	var attempts []thermalAttempt

	// 1. ACPI thermal zone counter. This is the source that works on most
	//    laptops without elevation.
	if reading, err := winapi.QueryThermalZone(); err == nil {
		readings = append(readings, thermalSensor{
			label:  labelProcessorPackage,
			kind:   "cpu",
			value:  round1(reading.Celsius),
			unit:   "°C",
			source: reading.Source,
		})
		attempts = append(attempts, thermalAttempt{
			name: "ACPI thermal zone counter", ok: true, count: 1,
			message: messageCelsius, value: reading.Celsius,
		})
	} else {
		attempts = append(attempts, thermalAttempt{
			name: "ACPI thermal zone counter", ok: false,
			message: messageError, err: err.Error(),
		})
	}

	// 2. The raw ACPI WMI class. Frequently absent on modern machines, but
	//    present on some, so it is worth one cheap attempt.
	if zones, err := winapi.QueryACPIWarmth(); err == nil && len(zones) > 0 {
		for index, zone := range zones {
			readings = append(readings, thermalSensor{
				label:  labelACPIZone,
				zone:   index + 1,
				kind:   "cpu",
				value:  round1(zone),
				unit:   "°C",
				source: "MSAcpi_ThermalZoneTemperature",
			})
		}
		attempts = append(attempts, thermalAttempt{
			name: "ACPI WMI thermal zones", ok: true, count: len(zones),
			message: messageZones,
		})
	} else {
		attempt := thermalAttempt{
			name: "ACPI WMI thermal zones", ok: false, message: messageNoClass,
		}
		if err != nil {
			attempt.message = messageError
			attempt.err = err.Error()
		}
		attempts = append(attempts, attempt)
	}

	// 3. Storage device temperature, when the driver exposes it. SMART data is
	//    read-only and needs no elevation on NVMe.
	if disks, err := winapi.QueryStorageTemperature(); err == nil && len(disks) > 0 {
		for _, disk := range disks {
			readings = append(readings, thermalSensor{
				label:  labelDeviceName,
				name:   disk.Name,
				kind:   "storage",
				value:  round1(disk.Celsius),
				unit:   "°C",
				source: "Storage reliability counters",
			})
		}
		attempts = append(attempts, thermalAttempt{
			name: "Storage reliability counters", ok: true, count: len(disks),
			message: messageDevices,
		})
	} else {
		attempt := thermalAttempt{
			name: "Storage reliability counters", ok: false, message: messageNoDeviceTemperature,
		}
		if err != nil {
			attempt.message = messageError
			attempt.err = err.Error()
		}
		attempts = append(attempts, attempt)
	}

	// 4. Fans. Windows has no general fan API; the WMI class exists but almost
	//    never returns data on consumer hardware.
	if fans, err := winapi.QueryFanSpeed(); err == nil && len(fans) > 0 {
		for _, fan := range fans {
			readings = append(readings, thermalSensor{
				label:  labelDeviceName,
				name:   fan.Name,
				kind:   "fan",
				value:  round1(fan.RPM),
				unit:   "RPM",
				source: "Win32_Fan",
			})
		}
		attempts = append(attempts, thermalAttempt{
			name: "Fan speed (Win32_Fan)", ok: true, count: len(fans),
			message: messageNone,
		})
	} else {
		attempt := thermalAttempt{
			name: "Fan speed (Win32_Fan)", ok: false, message: messageNoFanSpeed,
		}
		if err != nil {
			attempt.message = messageError
			attempt.err = err.Error()
		}
		attempts = append(attempts, attempt)
	}

	sort.SliceStable(readings, func(i, j int) bool {
		if readings[i].kind != readings[j].kind {
			return kindRank(readings[i].kind) < kindRank(readings[j].kind)
		}
		return readings[i].value > readings[j].value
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
