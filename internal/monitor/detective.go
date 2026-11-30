package monitor

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
)

// Input is everything the rule engines may look at. Passing one struct keeps
// the rules pure: no rule reaches out for data of its own, so every diagnosis
// can be reproduced from the values shown next to it.
type Input struct {
	At        time.Time
	Overview  types.Overview
	Processes []types.ProcessInfo
	History   []types.MetricPoint
	Thermal   types.ThermalState
	Network   types.NetworkDetectivePayload
	Leaks     types.LeakReport
}

// rule is one check. Each returns zero or more findings.
type rule struct {
	id     string
	source string
	check  func(Input, i18n.Lang) []types.Finding
}

// detective runs every rule and turns the results into one diagnosis.
type detective struct {
	rules []rule
}

func newDetective() *detective {
	return &detective{rules: allRules()}
}

// Diagnose evaluates every rule in English. The interface calls DiagnoseLang
// with the language the user chose; staying English by default keeps the stored
// findings and the PDF report independent of an interface setting.
func (d *detective) Diagnose(input Input) types.Diagnosis {
	return d.DiagnoseLang(input, i18n.EN)
}

// DiagnoseLang evaluates every rule. The result carries the count of rules that
// were actually applicable, so "nothing found" is distinguishable from
// "nothing checked".
func (d *detective) DiagnoseLang(input Input, lang i18n.Lang) types.Diagnosis {
	var findings []types.Finding
	fired := 0

	for _, r := range d.rules {
		produced := r.check(input, lang)
		if len(produced) > 0 {
			fired++
			for index := range produced {
				if produced[index].Source == "" {
					produced[index].Source = r.source
				}
				// The key is the rule that fired, so a condition keeps one
				// identity no matter how the numbers in its title change.
				if produced[index].Key == "" {
					produced[index].Key = r.id
				}
				produced[index].At = input.At.Unix()
			}
			findings = append(findings, produced...)
		}
	}

	sortFindings(findings)

	diagnosis := types.Diagnosis{
		At:         input.At.Unix(),
		Findings:   findings,
		RulesRun:   len(d.rules),
		RulesFired: fired,
		Healthy:    len(findings) == 0,
	}

	diagnosis.Headline, diagnosis.Summary = summarise(findings, input, lang)
	return diagnosis
}

// severityRank orders findings so the worst appear first.
func severityRank(severity string) int {
	switch severity {
	case "critical":
		return 0
	case "warning":
		return 1
	case "notice":
		return 2
	default:
		return 3
	}
}

func sortFindings(findings []types.Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		return severityRank(findings[i].Severity) < severityRank(findings[j].Severity)
	})
}

// summarise writes the one-line verdict at the top of the page.
func summarise(findings []types.Finding, input Input, lang i18n.Lang) (string, string) {
	if len(findings) == 0 {
		return i18n.T(lang, "detective.summary.clean", nil),
			i18n.T(lang, "detective.summary.cleanDetail", i18n.Args("n", len(allRules())))
	}

	critical, warning := 0, 0
	for _, finding := range findings {
		switch finding.Severity {
		case "critical":
			critical++
		case "warning":
			warning++
		}
	}

	headline := findings[0].Title
	if critical > 0 {
		headline = i18n.T(lang, "detective.headline.critical", i18n.Args(
			"title", findings[0].Title, "n", len(findings)-1))
	} else if warning > 0 {
		headline = i18n.T(lang, "detective.headline.more", i18n.Args(
			"title", findings[0].Title, "n", len(findings)-1))
	} else if len(findings) > 1 {
		headline = i18n.T(lang, "detective.headline.more", i18n.Args(
			"title", findings[0].Title, "n", len(findings)-1))
	}

	summary := i18n.T(lang, "detective.summary.flagged", i18n.Args(
		"n", len(findings), "critical", critical, "warning", warning,
		"notice", len(findings)-critical-warning))

	return headline, summary
}

// ─── Rules ─────────────────────────────────────────────────────────────────

func allRules() []rule {
	return []rule{
		{id: "cpu-saturated", source: "CPU", check: ruleCPUSaturated},
		{id: "cpu-queue", source: "CPU", check: ruleCPUQueue},
		{id: "cpu-single-process", source: "Processes", check: ruleCPUSingleProcess},
		{id: "memory-pressure", source: "Memory", check: ruleMemoryPressure},
		{id: "memory-commit", source: "Memory", check: ruleMemoryCommit},
		{id: "storage-full", source: "Storage", check: ruleStorageFull},
		{id: "storage-busy", source: "Storage", check: ruleStorageBusy},
		{id: "disk-health", source: "Storage", check: ruleDiskHealth},
		{id: "thermal-high", source: "Thermal", check: ruleThermalHigh},
		{id: "thermal-throttle", source: "Thermal", check: ruleThermalThrottle},
		{id: "network-down", source: "Network", check: ruleNetworkDown},
		{id: "network-latency", source: "Network", check: ruleNetworkLatency},
		{id: "network-hog", source: "Network", check: ruleNetworkHog},
		{id: "leak-suspect", source: "Leaks", check: ruleLeakSuspect},
		{id: "process-handles", source: "Processes", check: ruleProcessHandles},
		{id: "service-restart", source: "Stability", check: ruleServiceRestart},
		{id: "uptime-reboot", source: "Stability", check: ruleUptimeReboot},
		{id: "data-source", source: "Diagnostics", check: ruleDataSources},
	}
}

func ruleCPUSaturated(input Input, lang i18n.Lang) []types.Finding {
	cpu := input.Overview.CPU

	// A single instantaneous reading is not evidence of a problem; require the
	// recent average to agree with it.
	average, samples := averageCPU(input.History)
	if samples < 5 {
		return nil
	}

	if average < 80 {
		return nil
	}

	severity := "notice"
	if average >= 95 {
		severity = "critical"
	} else if average >= 88 {
		severity = "warning"
	}

	return []types.Finding{{
		Severity: severity,
		Title: i18n.T(lang, "detective.cpu-saturated.title",
			i18n.Args("pct", i18n.Fixed(average, 0))),
		Detail: i18n.T(lang, "detective.cpu-saturated.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.cpu-saturated.ev.samples",
				i18n.Args("n", samples, "avg", i18n.Fixed(average, 1))),
			i18n.T(lang, "detective.cpu-saturated.ev.current",
				i18n.Args("value", i18n.Fixed(cpu.Usage, 1))),
			i18n.T(lang, "detective.cpu-saturated.ev.queue",
				i18n.Args("q", i18n.Fixed(cpu.QueueLength, 1))),
			i18n.T(lang, "detective.cpu-saturated.ev.processes",
				i18n.Args("procs", cpu.ProcessCount, "threads", cpu.ThreadCount)),
		},
		Advice: i18n.T(lang, "detective.cpu-saturated.advice", nil),
	}}
}

func ruleCPUQueue(input Input, lang i18n.Lang) []types.Finding {
	cpu := input.Overview.CPU
	// The queue length is threads waiting for a core. Above roughly two per
	// logical processor, work is stacking up faster than it drains.
	threshold := float64(cpu.Threads) * 1.5
	if cpu.Threads == 0 {
		threshold = 8
	}
	if cpu.QueueLength < threshold {
		return nil
	}

	return []types.Finding{{
		Severity: "warning",
		Title: i18n.T(lang, "detective.cpu-queue.title",
			i18n.Args("q", i18n.Fixed(cpu.QueueLength, 1))),
		Detail: i18n.T(lang, "detective.cpu-queue.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.cpu-queue.ev1",
				i18n.Args("q", i18n.Fixed(cpu.QueueLength, 1))),
			i18n.T(lang, "detective.cpu-queue.ev2",
				i18n.Args("n", cpu.Threads)),
			i18n.T(lang, "detective.cpu-queue.ev3",
				i18n.Args("ratio", i18n.Fixed(cpu.QueueLength/float64(max(cpu.Threads, 1)), 2))),
			i18n.T(lang, "detective.cpu-queue.ev4",
				i18n.Args("n", cpu.ThreadCount)),
		},
		Advice: i18n.T(lang, "detective.cpu-queue.advice", nil),
	}}
}

func ruleCPUSingleProcess(input Input, lang i18n.Lang) []types.Finding {
	if len(input.Processes) == 0 {
		return nil
	}

	var top types.ProcessInfo
	for _, process := range input.Processes {
		if process.CPU > top.CPU {
			top = process
		}
	}

	// Only interesting when one process dominates an otherwise busy machine.
	if top.CPU < 45 {
		return nil
	}

	return []types.Finding{{
		Severity: "notice",
		Title: i18n.T(lang, "detective.cpu-single-process.title", i18n.Args(
			"name", displayName(top.Name), "pct", i18n.Fixed(top.CPU, 0))),
		Detail: i18n.T(lang, "detective.cpu-single-process.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.cpu-single-process.ev1", i18n.Args(
				"name", top.Name, "pid", int(top.PID))),
			i18n.T(lang, "detective.cpu-single-process.ev2",
				i18n.Args("pct", i18n.Fixed(top.CPU, 1))),
			i18n.T(lang, "detective.cpu-single-process.ev3",
				i18n.Args("mb", i18n.Fixed(top.Memory, 1))),
			i18n.T(lang, "detective.cpu-single-process.ev4",
				i18n.Args("n", int(top.Threads))),
		},
		Advice: i18n.T(lang, "detective.cpu-single-process.advice",
			i18n.Args("name", displayName(top.Name))),
	}}
}

func ruleMemoryPressure(input Input, lang i18n.Lang) []types.Finding {
	memory := input.Overview.Memory
	if memory.Total == 0 {
		return nil
	}

	average, samples := averageMemory(input.History)
	if samples < 5 {
		return nil
	}

	usedPercent := memory.UsedPercent
	if usedPercent < 85 && average < 85 {
		return nil
	}

	severity := "notice"
	if usedPercent >= 95 || average >= 95 {
		severity = "critical"
	} else if usedPercent >= 90 || average >= 90 {
		severity = "warning"
	}

	return []types.Finding{{
		Severity: severity,
		Title: i18n.T(lang, "detective.memory-pressure.title",
			i18n.Args("pct", i18n.Fixed(usedPercent, 0))),
		Detail: i18n.T(lang, "detective.memory-pressure.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.memory-pressure.ev1", i18n.Args(
				"used", i18n.Fixed(toGB(memory.Used), 1),
				"total", i18n.Fixed(toGB(memory.Total), 1),
				"pct", i18n.Fixed(usedPercent, 1))),
			i18n.T(lang, "detective.memory-pressure.ev2",
				i18n.Args("gb", i18n.Fixed(toGB(memory.Available), 1))),
			i18n.T(lang, "detective.memory-pressure.ev3", i18n.Args(
				"avg", i18n.Fixed(average, 1), "n", samples)),
			i18n.T(lang, "detective.memory-pressure.ev4", i18n.Args(
				"committed", i18n.Fixed(toGB(memory.Committed), 1),
				"limit", i18n.Fixed(toGB(memory.CommitLimit), 1))),
		},
		Advice: i18n.T(lang, "detective.memory-pressure.advice", nil),
	}}
}

func ruleMemoryCommit(input Input, lang i18n.Lang) []types.Finding {
	memory := input.Overview.Memory
	if memory.CommitLimit == 0 {
		return nil
	}

	ratio := float64(memory.Committed) / float64(memory.CommitLimit) * 100
	if ratio < 90 {
		return nil
	}

	return []types.Finding{{
		Severity: "warning",
		Title: i18n.T(lang, "detective.memory-commit.title",
			i18n.Args("pct", i18n.Fixed(ratio, 0))),
		Detail: i18n.T(lang, "detective.memory-commit.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.memory-commit.ev1",
				i18n.Args("gb", i18n.Fixed(toGB(memory.Committed), 1))),
			i18n.T(lang, "detective.memory-commit.ev2",
				i18n.Args("gb", i18n.Fixed(toGB(memory.CommitLimit), 1))),
			i18n.T(lang, "detective.memory-commit.ev3",
				i18n.Args("gb", i18n.Fixed(toGB(memory.CommitLimit-memory.Total), 1))),
		},
		Advice: i18n.T(lang, "detective.memory-commit.advice", nil),
	}}
}

func ruleStorageFull(input Input, lang i18n.Lang) []types.Finding {
	var findings []types.Finding

	for _, drive := range input.Overview.Storage.Drives {
		if drive.Total <= 0 {
			continue
		}
		usedPercent := drive.Used / drive.Total * 100
		if usedPercent < 90 {
			continue
		}

		severity := "notice"
		if usedPercent >= 97 {
			severity = "critical"
		} else if usedPercent >= 94 {
			severity = "warning"
		}

		findings = append(findings, types.Finding{
			Severity: severity,
			Title: i18n.T(lang, "detective.storage-full.title", i18n.Args(
				"mount", drive.Mount, "pct", i18n.Fixed(usedPercent, 0))),
			Detail: i18n.T(lang, "detective.storage-full.detail", nil),
			Evidence: []string{
				i18n.T(lang, "detective.storage-full.ev1", i18n.Args(
					"mount", drive.Mount, "name", drive.Name)),
				i18n.T(lang, "detective.storage-full.ev2", i18n.Args(
					"used", i18n.Fixed(drive.Used, 1),
					"total", i18n.Fixed(drive.Total, 1),
					"pct", i18n.Fixed(usedPercent, 1))),
				i18n.T(lang, "detective.storage-full.ev3",
					i18n.Args("gb", i18n.Fixed(drive.Total-drive.Used, 1))),
				i18n.T(lang, "detective.storage-full.ev4",
					i18n.Args("fs", drive.FileSystem)),
			},
			Advice: i18n.T(lang, "detective.storage-full.advice", nil),
		})
	}
	return findings
}

func ruleStorageBusy(input Input, lang i18n.Lang) []types.Finding {
	storage := input.Overview.Storage
	average, samples := averageDisk(input.History)
	if samples < 5 || average < 70 {
		return nil
	}

	return []types.Finding{{
		Severity: "warning",
		Title: i18n.T(lang, "detective.storage-busy.title",
			i18n.Args("pct", i18n.Fixed(average, 0))),
		Detail: i18n.T(lang, "detective.storage-busy.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.storage-busy.ev1", i18n.Args(
				"pct", i18n.Fixed(average, 1), "n", samples)),
			i18n.T(lang, "detective.storage-busy.ev2",
				i18n.Args("pct", i18n.Fixed(storage.BusyPercent, 1))),
			i18n.T(lang, "detective.storage-busy.ev3",
				i18n.Args("mbps", i18n.Fixed(storage.ReadBps/(1024*1024), 1))),
			i18n.T(lang, "detective.storage-busy.ev4",
				i18n.Args("mbps", i18n.Fixed(storage.WriteBps/(1024*1024), 1))),
		},
		Advice: i18n.T(lang, "detective.storage-busy.advice", nil),
	}}
}

func ruleDiskHealth(input Input, lang i18n.Lang) []types.Finding {
	var findings []types.Finding

	for _, drive := range input.Overview.Storage.Drives {
		health := strings.ToLower(drive.Health)
		if health == "" || health == "healthy" || health == "unknown" {
			continue
		}
		severity := "warning"
		if strings.Contains(health, "unhealthy") || strings.Contains(health, "fail") {
			severity = "critical"
		}
		findings = append(findings, types.Finding{
			Severity: severity,
			Title: i18n.T(lang, "detective.disk-health.title", i18n.Args(
				"mount", drive.Mount, "health", drive.Health)),
			Detail: i18n.T(lang, "detective.disk-health.detail", nil),
			Evidence: []string{
				i18n.T(lang, "detective.disk-health.ev1", i18n.Args(
					"mount", drive.Mount, "name", drive.Name)),
				i18n.T(lang, "detective.disk-health.ev2",
					i18n.Args("health", drive.Health)),
				i18n.T(lang, "detective.disk-health.ev3",
					i18n.Args("type", drive.Type)),
			},
			Advice: i18n.T(lang, "detective.disk-health.advice", nil),
		})
	}
	return findings
}

func ruleThermalHigh(input Input, lang i18n.Lang) []types.Finding {
	thermal := input.Thermal
	if thermal.CPUTemp == nil && thermal.PeakTemp == nil {
		return nil
	}

	temp := 0.0
	if thermal.PeakTemp != nil {
		temp = *thermal.PeakTemp
	} else if thermal.CPUTemp != nil {
		temp = *thermal.CPUTemp
	}

	if temp < 80 {
		return nil
	}

	severity := "notice"
	if temp >= 95 {
		severity = "critical"
	} else if temp >= 88 {
		severity = "warning"
	}

	return []types.Finding{{
		Severity: severity,
		Title: i18n.T(lang, "detective.thermal-high.title",
			i18n.Args("temp", i18n.Fixed(temp, 0))),
		Detail: i18n.T(lang, "detective.thermal-high.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.thermal-high.ev1",
				i18n.Args("temp", i18n.Fixed(temp, 1))),
			i18n.T(lang, "detective.thermal-high.ev2",
				i18n.Args("sensor", thermal.Availability)),
			i18n.T(lang, "detective.thermal-high.ev3",
				i18n.Args("pressure", thermal.Pressure)),
		},
		Advice: i18n.T(lang, "detective.thermal-high.advice", nil),
	}}
}

func ruleThermalThrottle(input Input, lang i18n.Lang) []types.Finding {
	if !input.Thermal.Throttling {
		return nil
	}

	// The note is written by the thermal collector, which already renders it in
	// the user's language, so it is used as the detail unchanged.
	tempText := formatTempPtr(input.Thermal.CPUTemp)
	if input.Thermal.CPUTemp == nil {
		tempText = i18n.T(lang, "detective.thermal-throttle.unavailable", nil)
	}

	return []types.Finding{{
		Severity: "warning",
		Title:    i18n.T(lang, "detective.thermal-throttle.title", nil),
		Detail:   input.Thermal.ThrottleNote,
		Evidence: []string{
			i18n.T(lang, "detective.thermal-throttle.ev1",
				i18n.Args("mhz", i18n.Fixed(input.Overview.CPU.CurrentMHz, 0))),
			i18n.T(lang, "detective.thermal-throttle.ev2",
				i18n.Args("mhz", i18n.Fixed(input.Overview.CPU.BaseMHz, 0))),
			i18n.T(lang, "detective.thermal-throttle.ev3",
				i18n.Args("temp", tempText)),
		},
		Advice: i18n.T(lang, "detective.thermal-throttle.advice", nil),
	}}
}

func ruleNetworkDown(input Input, lang i18n.Lang) []types.Finding {
	network := input.Overview.Network
	if len(network.Adapters) == 0 {
		return nil
	}

	active := 0
	for _, adapter := range network.Adapters {
		if adapter.Active {
			active++
		}
	}
	if active > 0 {
		return nil
	}

	return []types.Finding{{
		Severity: "warning",
		Title:    i18n.T(lang, "detective.network-down.title", nil),
		Detail:   i18n.T(lang, "detective.network-down.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.network-down.ev1",
				i18n.Args("n", len(network.Adapters))),
			i18n.T(lang, "detective.network-down.ev2", i18n.Args("n", active)),
			i18n.T(lang, "detective.network-down.ev3",
				i18n.Args("n", network.Connections)),
		},
		Advice: i18n.T(lang, "detective.network-down.advice", nil),
	}}
}

func ruleNetworkLatency(input Input, lang i18n.Lang) []types.Finding {
	network := input.Overview.Network
	if network.LatencyMs == nil {
		return nil
	}

	latency := *network.LatencyMs
	// Gateway latency is a local measurement; anything above 40ms on a LAN is
	// worth a look, and above 120ms is a real problem.
	if latency < 40 {
		return nil
	}

	severity := "notice"
	if latency >= 120 {
		severity = "warning"
	}

	return []types.Finding{{
		Severity: severity,
		Title: i18n.T(lang, "detective.network-latency.title",
			i18n.Args("ms", i18n.Fixed(latency, 0))),
		Detail: i18n.T(lang, "detective.network-latency.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.network-latency.ev1",
				i18n.Args("ms", i18n.Fixed(latency, 0))),
			i18n.T(lang, "detective.network-latency.ev2",
				i18n.Args("target", network.LatencySource)),
			i18n.T(lang, "detective.network-latency.ev3",
				i18n.Args("adapter", network.ActiveAdapter)),
		},
		Advice: i18n.T(lang, "detective.network-latency.advice", nil),
	}}
}

func ruleNetworkHog(input Input, lang i18n.Lang) []types.Finding {
	if len(input.Network.Apps) == 0 {
		return nil
	}

	top := input.Network.Apps[0]
	// Attribution needs a meaningful sample; below a megabyte per second the
	// share number is noise.
	if top.RecvBps+top.SendBps < 1024*1024 || top.Share < 60 {
		return nil
	}

	return []types.Finding{{
		Severity: "notice",
		Title: i18n.T(lang, "detective.network-hog.title", i18n.Args(
			"name", displayName(top.Name), "pct", i18n.Fixed(top.Share, 0))),
		Detail: i18n.T(lang, "detective.network-hog.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.network-hog.ev1", i18n.Args(
				"name", top.Name, "pid", int(top.PID))),
			i18n.T(lang, "detective.network-hog.ev2",
				i18n.Args("mbps", i18n.Fixed(top.RecvBps/(1024*1024), 1))),
			i18n.T(lang, "detective.network-hog.ev3",
				i18n.Args("mbps", i18n.Fixed(top.SendBps/(1024*1024), 1))),
			i18n.T(lang, "detective.network-hog.ev4",
				i18n.Args("pct", i18n.Fixed(top.Share, 0))),
		},
		Advice: i18n.T(lang, "detective.network-hog.advice", nil),
	}}
}

func ruleLeakSuspect(input Input, lang i18n.Lang) []types.Finding {
	var findings []types.Finding

	for _, suspect := range input.Leaks.Suspects {
		if suspect.Confidence == "low" {
			continue
		}
		severity := "notice"
		if suspect.Confidence == "high" {
			severity = "warning"
		}

		findings = append(findings, types.Finding{
			Severity: severity,
			Title: i18n.T(lang, "detective.leak-suspect.title", i18n.Args(
				"name", displayName(suspect.Name),
				"mb", i18n.Fixed(suspect.GrowthMB, 0))),
			Detail: i18n.T(lang, "detective.leak-suspect.detail", nil),
			// The remaining evidence lines and the advice are written by the
			// leak watcher, which renders them in the same language already.
			Evidence: append([]string{
				i18n.T(lang, "detective.leak-suspect.ev1",
					i18n.Args("confidence", suspect.Confidence)),
			}, suspect.Evidence...),
			Advice: suspect.Advice,
		})
	}
	return findings
}

func ruleProcessHandles(input Input, lang i18n.Lang) []types.Finding {
	var findings []types.Finding

	for _, process := range input.Processes {
		// 20000 handles is far beyond normal for a desktop application and is
		// the classic symptom of a handle leak.
		if process.Handles < 20000 {
			continue
		}
		findings = append(findings, types.Finding{
			Severity: "warning",
			Title: i18n.T(lang, "detective.process-handles.title", i18n.Args(
				"name", displayName(process.Name), "n", int(process.Handles))),
			Detail: i18n.T(lang, "detective.process-handles.detail", nil),
			Evidence: []string{
				i18n.T(lang, "detective.process-handles.ev1", i18n.Args(
					"name", process.Name, "pid", int(process.PID))),
				i18n.T(lang, "detective.process-handles.ev2",
					i18n.Args("n", int(process.Handles))),
				i18n.T(lang, "detective.process-handles.ev3",
					i18n.Args("n", int(process.Threads))),
				i18n.T(lang, "detective.process-handles.ev4",
					i18n.Args("mb", i18n.Fixed(process.Memory, 1))),
			},
			Advice: i18n.T(lang, "detective.process-handles.advice", nil),
		})
	}
	return findings
}

func ruleServiceRestart(input Input, lang i18n.Lang) []types.Finding {
	// A large number of processes with the same name means something is being
	// respawned in a loop, which is a real stability signal.
	counts := map[string]int{}
	for _, process := range input.Processes {
		name := normalizeAppName(process.Name)
		if name == "" {
			continue
		}
		counts[name]++
	}

	var findings []types.Finding
	for name, count := range counts {
		if count < 12 {
			continue
		}
		// svchost and similar hosts legitimately run many instances.
		if name == "svchost.exe" || name == "conhost.exe" || name == "dllhost.exe" {
			continue
		}
		findings = append(findings, types.Finding{
			Severity: "notice",
			Title: i18n.T(lang, "detective.service-restart.title", i18n.Args(
				"n", count, "name", displayName(name))),
			Detail: i18n.T(lang, "detective.service-restart.detail", nil),
			Evidence: []string{
				i18n.T(lang, "detective.service-restart.ev1",
					i18n.Args("name", name)),
				i18n.T(lang, "detective.service-restart.ev2",
					i18n.Args("n", count)),
			},
			Advice: i18n.T(lang, "detective.service-restart.advice", nil),
		})
	}
	return findings
}

func ruleUptimeReboot(input Input, lang i18n.Lang) []types.Finding {
	uptime := time.Duration(input.Overview.System.UptimeSec) * time.Second
	if uptime < 14*24*time.Hour {
		return nil
	}

	days := int(uptime.Hours() / 24)
	return []types.Finding{{
		Severity: "notice",
		Title: i18n.T(lang, "detective.uptime-reboot.title",
			i18n.Args("days", days)),
		Detail: i18n.T(lang, "detective.uptime-reboot.detail", nil),
		Evidence: []string{
			i18n.T(lang, "detective.uptime-reboot.ev1", i18n.Args("days", days)),
			i18n.T(lang, "detective.uptime-reboot.ev2",
				i18n.Args("time", input.Overview.System.BootTime)),
			i18n.T(lang, "detective.uptime-reboot.ev3", i18n.Args(
				"pct", i18n.Fixed(input.Overview.Memory.UsedPercent, 1))),
		},
		Advice: i18n.T(lang, "detective.uptime-reboot.advice", nil),
	}}
}

func ruleDataSources(input Input, lang i18n.Lang) []types.Finding {
	if len(input.Overview.Errors) == 0 {
		return nil
	}

	return []types.Finding{{
		Severity: "info",
		Title:    i18n.T(lang, "detective.data-source.title", nil),
		Detail:   i18n.T(lang, "detective.data-source.detail", nil),
		// The collector messages are raw OS/driver text and stay verbatim.
		Evidence: input.Overview.Errors,
		Advice:   i18n.T(lang, "detective.data-source.advice", nil),
	}}
}

// ─── Helpers ───────────────────────────────────────────────────────────────

func averageCPU(history []types.MetricPoint) (float64, int) {
	if len(history) == 0 {
		return 0, 0
	}
	// The last 30 samples, or fewer if the app just started.
	window := history
	if len(window) > 30 {
		window = window[len(window)-30:]
	}
	var sum float64
	for _, point := range window {
		sum += point.CPU
	}
	return sum / float64(len(window)), len(window)
}

func averageMemory(history []types.MetricPoint) (float64, int) {
	if len(history) == 0 {
		return 0, 0
	}
	window := history
	if len(window) > 30 {
		window = window[len(window)-30:]
	}
	var sum float64
	for _, point := range window {
		sum += point.Memory
	}
	return sum / float64(len(window)), len(window)
}

func averageDisk(history []types.MetricPoint) (float64, int) {
	if len(history) == 0 {
		return 0, 0
	}
	window := history
	if len(window) > 30 {
		window = window[len(window)-30:]
	}
	var sum float64
	for _, point := range window {
		sum += point.Disk
	}
	return sum / float64(len(window)), len(window)
}

func toGB(bytes uint64) float64 {
	return float64(bytes) / (1024 * 1024 * 1024)
}

func formatTempPtr(value *float64) string {
	if value == nil {
		return "unavailable"
	}
	return fmt.Sprintf("%.1f°C", *value)
}

// displayName strips the extension for prose, keeping the real name available
// in the evidence lines.
func displayName(name string) string {
	trimmed := strings.TrimSuffix(name, ".exe")
	trimmed = strings.TrimSuffix(trimmed, ".EXE")
	if trimmed == "" {
		return name
	}
	return trimmed
}
