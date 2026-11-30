package monitor

import (
	"sort"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
)

// A bottleneck verdict needs enough history to describe a trend. Five samples
// of a one-second series is the minimum before any conclusion is drawn.
const bottleneckMinSamples = 15

// bottleneckWindow is how many recent samples the analysis averages over. Thirty
// seconds is long enough to ignore a single spike and short enough to describe
// what is happening now.
const bottleneckWindow = 60

// Signal weights. The engine compares weighted pressure, not raw percentages,
// because 80% disk busy is far more limiting than 80% CPU busy.
const (
	weightCPU     = 1.0
	weightMemory  = 1.15
	weightDisk    = 1.1
	weightNetwork = 0.55
)

// DetectBottleneck identifies the component most likely limiting the system.
//
// The method is deliberately conservative: each subsystem is scored from its
// average over a real window, a single instantaneous peak never decides the
// verdict, and a conclusion is only drawn when the leader is clearly ahead of
// the runner-up. Otherwise the answer is "no single bottleneck", which is the
// honest result on a healthy machine.
//
// This is the English entry point. The interface calls DetectBottleneckLang with
// the language the user chose; staying English by default keeps the stored
// verdict and the PDF independent of an interface setting.
func DetectBottleneck(input Input) types.BottleneckVerdict {
	return DetectBottleneckLang(input, i18n.EN)
}

// DetectBottleneckLang ranks the subsystems and writes the verdict in lang. The
// ranking, the thresholds and the signal names are the same in every language;
// only the sentences around them are looked up in the catalog.
func DetectBottleneckLang(input Input, lang i18n.Lang) types.BottleneckVerdict {
	verdict := types.BottleneckVerdict{
		At:        input.At.Unix(),
		WindowSec: bottleneckWindow,
		Signals:   []types.BottleneckSignal{},
	}

	history := input.History
	if len(history) > bottleneckWindow {
		history = history[len(history)-bottleneckWindow:]
	}
	verdict.SamplesUsed = len(history)

	cpuSignal := signalCPU(input, history, lang)
	memorySignal := signalMemory(input, history, lang)
	diskSignal := signalDisk(input, history, lang)
	networkSignal := signalNetwork(input, history, lang)
	gpuSignal := signalGPU(input, lang)

	verdict.Signals = []types.BottleneckSignal{
		cpuSignal, memorySignal, diskSignal, networkSignal, gpuSignal,
	}

	if len(history) < bottleneckMinSamples {
		verdict.Primary = "unknown"
		verdict.Confidence = "none"
		verdict.PrimaryNote = i18n.T(lang, "bottleneck.primaryNote.collecting", nil)
		verdict.Explanation = i18n.T(lang, "bottleneck.explanation.collecting",
			i18n.Args("needed", bottleneckMinSamples, "available", len(history)))
		verdict.Advice = []string{i18n.T(lang, "bottleneck.advice.collecting", nil)}
		return verdict
	}

	// Weighted pressure decides the ranking.
	type scored struct {
		name     string
		pressure float64
		signal   types.BottleneckSignal
	}

	ranked := make([]scored, 0, 4)
	for _, signal := range verdict.Signals {
		if !signal.Available || signal.Name == "GPU" {
			continue
		}
		weight := weightCPU
		switch signal.Name {
		case "Memory":
			weight = weightMemory
		case "Disk":
			weight = weightDisk
		case "Network":
			weight = weightNetwork
		}
		ranked = append(ranked, scored{
			name:     signal.Name,
			pressure: signal.Pressure * weight,
			signal:   signal,
		})
	}

	sort.Slice(ranked, func(i, j int) bool { return ranked[i].pressure > ranked[j].pressure })

	if len(ranked) == 0 {
		verdict.Primary = "none"
		verdict.Confidence = "low"
		verdict.Explanation = i18n.T(lang, "bottleneck.explanation.noData", nil)
		return verdict
	}

	leader := ranked[0]
	runnerUp := 0.0
	if len(ranked) > 1 {
		runnerUp = ranked[1].pressure
	}

	// Below this, nothing is actually constrained.
	if leader.signal.Pressure < 55 {
		verdict.Primary = "none"
		verdict.Confidence = "high"
		verdict.PrimaryNote = i18n.T(lang, "bottleneck.primaryNote.none", nil)
		verdict.Explanation = i18n.T(lang, "bottleneck.explanation.headroom", i18n.Args(
			"name", signalLabel(lang, leader.name),
			"pct", i18n.Fixed(leader.signal.Pressure, 0)))
		verdict.Advice = []string{
			i18n.T(lang, "bottleneck.advice.checkProcesses", nil),
			i18n.T(lang, "bottleneck.advice.diskLatency", nil),
		}
		return verdict
	}

	// A clear winner needs a margin over the runner-up, otherwise two
	// components are jointly limiting and naming one would be misleading.
	margin := leader.pressure - runnerUp
	share := 1.0
	if leader.pressure > 0 {
		share = margin / leader.pressure
	}

	verdict.Primary = leader.name
	verdict.PrimaryNote = leader.signal.Detail
	verdict.Combination = share < 0.18 && runnerUp >= 50

	switch {
	case leader.signal.Pressure >= 85 && share >= 0.25:
		verdict.Confidence = "high"
	case leader.signal.Pressure >= 70 && share >= 0.12:
		verdict.Confidence = "medium"
	default:
		verdict.Confidence = "low"
	}

	if verdict.Combination {
		verdict.Explanation = i18n.T(lang, "bottleneck.explanation.combination", i18n.Args(
			"a", signalLabel(lang, leader.name),
			"b", signalLabel(lang, ranked[1].name),
			"pa", i18n.Fixed(leader.signal.Pressure, 0),
			"pb", i18n.Fixed(ranked[1].signal.Pressure, 0)))
	} else {
		verdict.Explanation = i18n.T(lang, "bottleneck.explanation.single", i18n.Args(
			"name", signalLabel(lang, leader.name),
			"pct", i18n.Fixed(leader.signal.Pressure, 0),
			"n", verdict.SamplesUsed,
			"detail", leader.signal.Detail))
	}

	verdict.Advice = adviceFor(leader.name, lang)
	if verdict.Combination && len(ranked) > 1 {
		verdict.Advice = append(verdict.Advice, adviceFor(ranked[1].name, lang)...)
	}

	return verdict
}

// signalLabel is the name of a subsystem as it appears in a sentence. The
// signal's Name field stays an identifier; only prose uses this.
func signalLabel(lang i18n.Lang, name string) string {
	switch name {
	case "CPU":
		return i18n.T(lang, "bottleneck.name.cpu", nil)
	case "Memory":
		return i18n.T(lang, "bottleneck.name.memory", nil)
	case "Disk":
		return i18n.T(lang, "bottleneck.name.disk", nil)
	case "Network":
		return i18n.T(lang, "bottleneck.name.network", nil)
	case "GPU":
		return i18n.T(lang, "bottleneck.name.gpu", nil)
	}
	return name
}

func signalCPU(input Input, history []types.MetricPoint, lang i18n.Lang) types.BottleneckSignal {
	cpu := input.Overview.CPU
	average, count := averageCPU(history)

	signal := types.BottleneckSignal{
		Name:      "CPU",
		Value:     round1(average),
		Unit:      "%",
		Available: count > 0,
		Evidence: []string{
			i18n.T(lang, "bottleneck.cpu.ev.average",
				i18n.Args("pct", i18n.Fixed(average, 1), "n", count)),
			i18n.T(lang, "bottleneck.cpu.ev.current",
				i18n.Args("pct", i18n.Fixed(cpu.Usage, 1))),
			i18n.T(lang, "bottleneck.cpu.ev.queue",
				i18n.Args("q", i18n.Fixed(cpu.QueueLength, 1))),
			i18n.T(lang, "bottleneck.cpu.ev.processors",
				i18n.Args("n", cpu.Threads)),
		},
	}

	if count == 0 {
		signal.Detail = i18n.T(lang, "bottleneck.signal.noSamples", nil)
		return signal
	}

	// Utilisation alone understates a CPU limit: a queue means work is waiting
	// even when the percentage is not at 100.
	queuePressure := 0.0
	if cpu.Threads > 0 {
		queuePressure = cpu.QueueLength / float64(cpu.Threads) * 50
		if queuePressure > 100 {
			queuePressure = 100
		}
	}

	signal.Pressure = clamp(average*0.8+queuePressure*0.2, 0, 100)
	signal.Detail = i18n.T(lang, "bottleneck.cpu.detail", i18n.Args(
		"pct", i18n.Fixed(average, 0),
		"threads", i18n.Fixed(cpu.QueueLength/float64(max(cpu.Threads, 1)), 1)))
	return signal
}

func signalMemory(input Input, history []types.MetricPoint, lang i18n.Lang) types.BottleneckSignal {
	memory := input.Overview.Memory
	average, count := averageMemory(history)

	signal := types.BottleneckSignal{
		Name:      "Memory",
		Value:     round1(average),
		Unit:      "%",
		Available: count > 0 && memory.Total > 0,
		Evidence: []string{
			i18n.T(lang, "bottleneck.memory.ev.average",
				i18n.Args("pct", i18n.Fixed(average, 1), "n", count)),
			i18n.T(lang, "bottleneck.memory.ev.current",
				i18n.Args("pct", i18n.Fixed(memory.UsedPercent, 1))),
			i18n.T(lang, "bottleneck.memory.ev.available",
				i18n.Args("gb", i18n.Fixed(toGB(memory.Available), 1))),
			i18n.T(lang, "bottleneck.memory.ev.commit",
				i18n.Args("used", i18n.Fixed(toGB(memory.Committed), 1),
					"limit", i18n.Fixed(toGB(memory.CommitLimit), 1))),
		},
	}

	if count == 0 || memory.Total == 0 {
		signal.Detail = i18n.T(lang, "bottleneck.signal.noSamples", nil)
		return signal
	}

	// Memory pressure is non-linear: below 80% it costs nothing, and past 95%
	// the machine is paging constantly. Map that curve rather than using the
	// raw percentage.
	pressure := 0.0
	switch {
	case average >= 95:
		pressure = 100
	case average >= 85:
		pressure = 60 + (average-85)/10*40
	case average >= 70:
		pressure = (average - 70) / 15 * 60
	default:
		pressure = average / 70 * 20
	}

	signal.Pressure = clamp(pressure, 0, 100)
	signal.Detail = i18n.T(lang, "bottleneck.memory.detail", i18n.Args(
		"used", i18n.Fixed(toGB(memory.Used), 1),
		"total", i18n.Fixed(toGB(memory.Total), 1),
		"available", i18n.Fixed(toGB(memory.Available), 1)))
	return signal
}

func signalDisk(input Input, history []types.MetricPoint, lang i18n.Lang) types.BottleneckSignal {
	storage := input.Overview.Storage
	average, count := averageDisk(history)

	signal := types.BottleneckSignal{
		Name:      "Disk",
		Value:     round1(average),
		Unit:      "% busy",
		Available: count > 0,
		Evidence: []string{
			i18n.T(lang, "bottleneck.disk.ev.average",
				i18n.Args("pct", i18n.Fixed(average, 1), "n", count)),
			i18n.T(lang, "bottleneck.disk.ev.current",
				i18n.Args("pct", i18n.Fixed(storage.BusyPercent, 1))),
			i18n.T(lang, "bottleneck.disk.ev.read",
				i18n.Args("rate", i18n.Fixed(storage.ReadBps/(1024*1024), 1))),
			i18n.T(lang, "bottleneck.disk.ev.write",
				i18n.Args("rate", i18n.Fixed(storage.WriteBps/(1024*1024), 1))),
		},
	}

	if count == 0 {
		signal.Detail = i18n.T(lang, "bottleneck.signal.noSamples", nil)
		return signal
	}

	// Disk busy time is the clearest saturation signal in the system: at 100%
	// every I/O waits in a queue no matter how fast the device is.
	signal.Pressure = clamp(average, 0, 100)
	signal.Detail = i18n.T(lang, "bottleneck.disk.detail", i18n.Args(
		"pct", i18n.Fixed(average, 0),
		"read", i18n.Fixed(storage.ReadBps/(1024*1024), 1),
		"write", i18n.Fixed(storage.WriteBps/(1024*1024), 1)))
	return signal
}

func signalNetwork(input Input, history []types.MetricPoint, lang i18n.Lang) types.BottleneckSignal {
	network := input.Overview.Network

	// Find the link speed of the active adapter; a rate is only meaningful
	// against the capacity actually available.
	linkMbps := 0.0
	for _, adapter := range network.Adapters {
		if adapter.Active && adapter.LinkMbps > linkMbps {
			linkMbps = adapter.LinkMbps
		}
	}

	signal := types.BottleneckSignal{
		Name:      "Network",
		Value:     round1((network.DownloadBps + network.UploadBps) / (1024 * 1024)),
		Unit:      "MB/s",
		Available: linkMbps > 0,
		Evidence: []string{
			i18n.T(lang, "bottleneck.network.ev.download",
				i18n.Args("rate", i18n.Fixed(network.DownloadBps/(1024*1024), 2))),
			i18n.T(lang, "bottleneck.network.ev.upload",
				i18n.Args("rate", i18n.Fixed(network.UploadBps/(1024*1024), 2))),
			i18n.T(lang, "bottleneck.network.ev.link",
				i18n.Args("mbps", i18n.Fixed(linkMbps, 0))),
			i18n.T(lang, "bottleneck.network.ev.adapter",
				i18n.Args("adapter", network.ActiveAdapter)),
		},
	}

	if linkMbps <= 0 {
		signal.Detail = i18n.T(lang, "bottleneck.network.detailNoLink", nil)
		return signal
	}

	// Convert the link capacity to bytes and compare with the current rate.
	capacity := linkMbps * 1000 * 1000 / 8
	current := network.DownloadBps + network.UploadBps
	utilisation := 0.0
	if capacity > 0 {
		utilisation = current / capacity * 100
	}

	signal.Pressure = clamp(utilisation, 0, 100)
	signal.Value = round1(utilisation)
	signal.Unit = "% of link"
	signal.Detail = i18n.T(lang, "bottleneck.network.detail", i18n.Args(
		"pct", i18n.Fixed(utilisation, 0), "mbps", i18n.Fixed(linkMbps, 0)))
	return signal
}

func signalGPU(input Input, lang i18n.Lang) types.BottleneckSignal {
	// Windows exposes no per-adapter utilisation counter through a documented,
	// non-vendor API. Reporting a number here would mean inventing one, so the
	// signal is explicitly unavailable and the engine excludes it.
	names := input.Overview.System.GPU
	detail := i18n.T(lang, "bottleneck.gpu.detail", nil)
	if len(names) > 0 {
		detail = i18n.T(lang, "bottleneck.gpu.detailAdapter",
			i18n.Args("adapter", names[0], "body", detail))
	}

	return types.BottleneckSignal{
		Name:      "GPU",
		Value:     0,
		Unit:      "",
		Available: false,
		Pressure:  0,
		Detail:    detail,
		Evidence:  []string{i18n.T(lang, "bottleneck.gpu.evidence", nil)},
	}
}

func adviceFor(name string, lang i18n.Lang) []string {
	switch name {
	case "CPU":
		return []string{
			i18n.T(lang, "bottleneck.advice.cpu1", nil),
			i18n.T(lang, "bottleneck.advice.cpu2", nil),
		}
	case "Memory":
		return []string{
			i18n.T(lang, "bottleneck.advice.memory1", nil),
			i18n.T(lang, "bottleneck.advice.memory2", nil),
		}
	case "Disk":
		return []string{
			i18n.T(lang, "bottleneck.advice.disk1", nil),
			i18n.T(lang, "bottleneck.advice.disk2", nil),
		}
	case "Network":
		return []string{
			i18n.T(lang, "bottleneck.advice.network1", nil),
			i18n.T(lang, "bottleneck.advice.network2", nil),
		}
	}
	return nil
}

func clamp(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// bottleneckSampleAge is used by tests to describe how stale a verdict is.
func bottleneckSampleAge(input Input) time.Duration {
	if input.At.IsZero() {
		return 0
	}
	return time.Since(input.At)
}
