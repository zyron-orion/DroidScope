package monitor

import (
	"fmt"
	"sort"
	"strings"
	"time"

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
	check  func(Input) []types.Finding
}

// detective runs every rule and turns the results into one diagnosis.
type detective struct {
	rules []rule
}

func newDetective() *detective {
	return &detective{rules: allRules()}
}

// Diagnose evaluates every rule. The result carries the count of rules that
// were actually applicable, so "nothing found" is distinguishable from
// "nothing checked".
func (d *detective) Diagnose(input Input) types.Diagnosis {
	var findings []types.Finding
	fired := 0

	for _, r := range d.rules {
		produced := r.check(input)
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

	diagnosis.Headline, diagnosis.Summary = summarise(findings, input)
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
func summarise(findings []types.Finding, input Input) (string, string) {
	if len(findings) == 0 {
		return "No problems detected",
			fmt.Sprintf("All %d checks passed on the current sample. "+
				"Nothing was flagged in CPU, memory, storage, network or process behaviour.",
				len(allRules()))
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
		headline = fmt.Sprintf("%s — and %d more issue(s)", findings[0].Title, len(findings)-1)
	} else if warning > 0 {
		headline = fmt.Sprintf("%s — and %d more", findings[0].Title, len(findings)-1)
	} else if len(findings) > 1 {
		headline = fmt.Sprintf("%s — and %d more", findings[0].Title, len(findings)-1)
	}

	summary := fmt.Sprintf("%d check(s) flagged something: %d critical, %d warning, %d notice.",
		len(findings), critical, warning, len(findings)-critical-warning)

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

func ruleCPUSaturated(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("Processor is consistently busy (%.0f%% average)", average),
		Detail: "The processor has been near its limit across the recent samples, not just " +
			"at this instant. Sustained load at this level makes every interactive task " +
			"wait for CPU time.",
		Evidence: []string{
			fmt.Sprintf("Average over the last %d samples: %.1f%%", samples, average),
			fmt.Sprintf("Current reading: %.1f%%", cpu.Usage),
			fmt.Sprintf("Processor queue length: %.1f threads", cpu.QueueLength),
			fmt.Sprintf("Processes running: %d, threads: %d", cpu.ProcessCount, cpu.ThreadCount),
		},
		Advice: "Open the Process Manager and sort by CPU to find what is responsible. " +
			"Closing or pausing that application is the direct fix; a background indexer " +
			"or an update will usually settle on its own.",
	}}
}

func ruleCPUQueue(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("Work is queuing for the processor (%.1f waiting threads)", cpu.QueueLength),
		Detail: "More threads are ready to run than there are cores to run them, so " +
			"everything waits its turn. This is what makes a machine feel sluggish even " +
			"when the utilisation percentage looks moderate.",
		Evidence: []string{
			fmt.Sprintf("Processor queue: %.1f threads", cpu.QueueLength),
			fmt.Sprintf("Logical processors: %d", cpu.Threads),
			fmt.Sprintf("Queue per logical processor: %.2f", cpu.QueueLength/float64(max(cpu.Threads, 1))),
			fmt.Sprintf("Total threads in the system: %d", cpu.ThreadCount),
		},
		Advice: "Reduce the number of concurrent background tasks. If the queue stays high " +
			"with low utilisation, look for applications polling in tight loops in the " +
			"Process Manager.",
	}}
}

func ruleCPUSingleProcess(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("%s is using %.0f%% of the processor", displayName(top.Name), top.CPU),
		Detail: "One process accounts for most of the current processor load. This is " +
			"normal during a build, a render or a game, and a problem when it is not " +
			"something you started deliberately.",
		Evidence: []string{
			fmt.Sprintf("Process: %s (PID %d)", top.Name, top.PID),
			fmt.Sprintf("CPU share: %.1f%%", top.CPU),
			fmt.Sprintf("Memory: %.1f MB", top.Memory),
			fmt.Sprintf("Threads: %d", top.Threads),
		},
		Advice: fmt.Sprintf("If %s should not be busy right now, end it from the Process "+
			"Manager. If it is a browser, closing unused tabs usually brings it down.",
			displayName(top.Name)),
	}}
}

func ruleMemoryPressure(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("Memory is %.0f%% full", usedPercent),
		Detail: "Physical memory is nearly exhausted. Windows is already trimming " +
			"working sets and paging to disk, which is why switching between applications " +
			"feels slow.",
		Evidence: []string{
			fmt.Sprintf("In use: %.1f GB of %.1f GB (%.1f%%)",
				toGB(memory.Used), toGB(memory.Total), usedPercent),
			fmt.Sprintf("Available: %.1f GB", toGB(memory.Available)),
			fmt.Sprintf("Recent average: %.1f%% over %d samples", average, samples),
			fmt.Sprintf("Committed: %.1f GB of %.1f GB limit",
				toGB(memory.Committed), toGB(memory.CommitLimit)),
		},
		Advice: "Close applications you are not using, starting with the largest ones in " +
			"the Process Manager. If this is normal for your workload, adding RAM is the " +
			"only durable fix.",
	}}
}

func ruleMemoryCommit(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("Commit charge is at %.0f%% of the limit", ratio),
		Detail: "Committed memory includes the page file. When it approaches the limit, " +
			"Windows cannot grant new allocations and applications start failing to " +
			"allocate rather than merely slowing down.",
		Evidence: []string{
			fmt.Sprintf("Committed: %.1f GB", toGB(memory.Committed)),
			fmt.Sprintf("Commit limit: %.1f GB", toGB(memory.CommitLimit)),
			fmt.Sprintf("Page file contribution: %.1f GB",
				toGB(memory.CommitLimit-memory.Total)),
		},
		Advice: "Close memory-heavy applications, or let Windows manage the page file size. " +
			"A fixed, small page file is a common cause of this warning.",
	}}
}

func ruleStorageFull(input Input) []types.Finding {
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
			Title:    fmt.Sprintf("Drive %s is %.0f%% full", drive.Mount, usedPercent),
			Detail: "A nearly full volume slows the whole system: Windows cannot grow the " +
				"page file, updates fail, and temporary files compete for the remaining space.",
			Evidence: []string{
				fmt.Sprintf("Volume: %s (%s)", drive.Mount, drive.Name),
				fmt.Sprintf("Used: %.1f GB of %.1f GB (%.1f%%)",
					drive.Used, drive.Total, usedPercent),
				fmt.Sprintf("Free: %.1f GB", drive.Total-drive.Used),
				fmt.Sprintf("File system: %s", drive.FileSystem),
			},
			Advice: "Free space with Disk Cleanup, remove old downloads, or move large files " +
				"to another volume. Aim for at least 10% free on the system drive.",
		})
	}
	return findings
}

func ruleStorageBusy(input Input) []types.Finding {
	storage := input.Overview.Storage
	average, samples := averageDisk(input.History)
	if samples < 5 || average < 70 {
		return nil
	}

	return []types.Finding{{
		Severity: "warning",
		Title:    fmt.Sprintf("Disk is busy %.0f%% of the time", average),
		Detail: "The storage device is saturated. When the disk is the limiting component, " +
			"the whole desktop stalls because every application eventually waits on it.",
		Evidence: []string{
			fmt.Sprintf("Average busy time: %.1f%% over %d samples", average, samples),
			fmt.Sprintf("Current busy time: %.1f%%", storage.BusyPercent),
			fmt.Sprintf("Read: %.1f MB/s", storage.ReadBps/(1024*1024)),
			fmt.Sprintf("Write: %.1f MB/s", storage.WriteBps/(1024*1024)),
		},
		Advice: "Check which process is writing heavily. Windows Update, search indexing " +
			"and antivirus scans are the usual causes and finish on their own.",
	}}
}

func ruleDiskHealth(input Input) []types.Finding {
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
			Title:    fmt.Sprintf("Drive %s reports %s health", drive.Mount, drive.Health),
			Detail: "The storage driver is reporting a degraded condition for this device. " +
				"This is the one warning worth acting on before anything else.",
			Evidence: []string{
				fmt.Sprintf("Volume: %s (%s)", drive.Mount, drive.Name),
				fmt.Sprintf("Reported health: %s", drive.Health),
				fmt.Sprintf("Device type: %s", drive.Type),
			},
			Advice: "Back up the data on this drive now. Check the manufacturer's tool for " +
				"a SMART report and replace the device if the warning persists.",
		})
	}
	return findings
}

func ruleThermalHigh(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("Processor temperature is %.0f°C", temp),
		Detail: "The processor is running hot. Above roughly 90°C most laptops begin " +
			"reducing clock speed, so the machine gets slower exactly when it is working hardest.",
		Evidence: []string{
			fmt.Sprintf("Measured temperature: %.1f°C", temp),
			fmt.Sprintf("Sensor: %s", thermal.Availability),
			fmt.Sprintf("Thermal pressure: %s", thermal.Pressure),
		},
		Advice: "Check that vents are clear and fans are spinning. On a laptop, a stand " +
			"that lifts the base helps. If the temperature stays this high while idle, the " +
			"cooling system needs servicing.",
	}}
}

func ruleThermalThrottle(input Input) []types.Finding {
	if !input.Thermal.Throttling {
		return nil
	}

	return []types.Finding{{
		Severity: "warning",
		Title:    "The processor appears to be throttling",
		Detail:   input.Thermal.ThrottleNote,
		Evidence: []string{
			fmt.Sprintf("Current clock: %.0f MHz", input.Overview.CPU.CurrentMHz),
			fmt.Sprintf("Rated clock: %.0f MHz", input.Overview.CPU.BaseMHz),
			fmt.Sprintf("Temperature: %s", formatTempPtr(input.Thermal.CPUTemp)),
		},
		Advice: "Sustained throttling means the cooling system cannot keep up with the " +
			"workload. Cleaning the fans and improving airflow is the practical fix.",
	}}
}

func ruleNetworkDown(input Input) []types.Finding {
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
		Title:    "No network adapter is connected",
		Detail: "No interface reports an active link, so anything that needs the network " +
			"will fail or hang. This is often a cable, a disabled adapter or airplane mode.",
		Evidence: []string{
			fmt.Sprintf("Adapters detected: %d", len(network.Adapters)),
			fmt.Sprintf("Active adapters: %d", active),
			fmt.Sprintf("TCP connections: %d", network.Connections),
		},
		Advice: "Check the adapter state in Windows network settings and confirm Wi-Fi is " +
			"enabled. If you are on Ethernet, reseat the cable.",
	}}
}

func ruleNetworkLatency(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("High latency to the local gateway (%.0f ms)", latency),
		Detail: "The first hop is already slow, which means the delay is local — the " +
			"router, the wireless link or the adapter — not the internet connection.",
		Evidence: []string{
			fmt.Sprintf("Latency: %.0f ms", latency),
			fmt.Sprintf("Measured to: %s", network.LatencySource),
			fmt.Sprintf("Adapter: %s", network.ActiveAdapter),
		},
		Advice: "Move closer to the access point or use a cable. On Wi-Fi, interference " +
			"from other networks and Bluetooth is the usual cause.",
	}}
}

func ruleNetworkHog(input Input) []types.Finding {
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
		Title:    fmt.Sprintf("%s is using %.0f%% of network traffic", displayName(top.Name), top.Share),
		Detail: "One process is responsible for most of the current transfer. This is " +
			"expected during downloads and cloud sync, and suspicious when it is not.",
		Evidence: []string{
			fmt.Sprintf("Process: %s (PID %d)", top.Name, top.PID),
			fmt.Sprintf("Download: %.1f MB/s", top.RecvBps/(1024*1024)),
			fmt.Sprintf("Upload: %.1f MB/s", top.SendBps/(1024*1024)),
			fmt.Sprintf("Share of current traffic: %.0f%%", top.Share),
		},
		Advice: "If this is not a download you started, check the application's settings " +
			"for background sync, or end it from the Process Manager.",
	}}
}

func ruleLeakSuspect(input Input) []types.Finding {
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
			Title: fmt.Sprintf("Possible memory growth in %s (+%.0f MB)",
				displayName(suspect.Name), suspect.GrowthMB),
			Detail: "This process has grown steadily without releasing memory. That is the " +
				"signature of a leak, but it is also how caches behave, so it is reported as " +
				"a possibility rather than a fault.",
			Evidence: append([]string{
				fmt.Sprintf("Confidence: %s", suspect.Confidence),
			}, suspect.Evidence...),
			Advice: suspect.Advice,
		})
	}
	return findings
}

func ruleProcessHandles(input Input) []types.Finding {
	var findings []types.Finding

	for _, process := range input.Processes {
		// 20000 handles is far beyond normal for a desktop application and is
		// the classic symptom of a handle leak.
		if process.Handles < 20000 {
			continue
		}
		findings = append(findings, types.Finding{
			Severity: "warning",
			Title:    fmt.Sprintf("%s holds %d handles", displayName(process.Name), process.Handles),
			Detail: "A very high handle count usually means kernel objects are being created " +
				"without being released. Eventually the process hits its limit and fails.",
			Evidence: []string{
				fmt.Sprintf("Process: %s (PID %d)", process.Name, process.PID),
				fmt.Sprintf("Handles: %d", process.Handles),
				fmt.Sprintf("Threads: %d", process.Threads),
				fmt.Sprintf("Memory: %.1f MB", process.Memory),
			},
			Advice: "Restart the application to release the handles. If the count climbs back " +
				"to this level, it is a bug in that application worth reporting.",
		})
	}
	return findings
}

func ruleServiceRestart(input Input) []types.Finding {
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
			Title:    fmt.Sprintf("%d instances of %s are running", count, displayName(name)),
			Detail: "Many copies of one executable usually means it is being restarted " +
				"repeatedly, either by a supervisor or because it crashes on start.",
			Evidence: []string{
				fmt.Sprintf("Executable: %s", name),
				fmt.Sprintf("Running instances: %d", count),
			},
			Advice: "Check the application's logs or Event Viewer for repeated crashes. " +
				"Updating or reinstalling it usually stops the loop.",
		})
	}
	return findings
}

func ruleUptimeReboot(input Input) []types.Finding {
	uptime := time.Duration(input.Overview.System.UptimeSec) * time.Second
	if uptime < 14*24*time.Hour {
		return nil
	}

	days := int(uptime.Hours() / 24)
	return []types.Finding{{
		Severity: "notice",
		Title:    fmt.Sprintf("The system has been running for %d days", days),
		Detail: "Long uptimes accumulate leaked memory, stale handles and pending updates. " +
			"A restart clears all of it and is the single most effective maintenance step.",
		Evidence: []string{
			fmt.Sprintf("Uptime: %d days", days),
			fmt.Sprintf("Boot time: %s", input.Overview.System.BootTime),
			fmt.Sprintf("Memory in use: %.1f%%", input.Overview.Memory.UsedPercent),
		},
		Advice: "Restart when convenient. If uptime keeps reaching this level, enable " +
			"automatic restarts for updates.",
	}}
}

func ruleDataSources(input Input) []types.Finding {
	if len(input.Overview.Errors) == 0 {
		return nil
	}

	return []types.Finding{{
		Severity: "info",
		Title:    "Some data sources are unavailable",
		Detail: "These collectors could not read their source on the last pass. The rest of " +
			"the readings are still valid; the affected fields show as unavailable rather " +
			"than a guessed value.",
		Evidence: input.Overview.Errors,
		Advice: "This is usually a permission or driver limitation rather than a fault. " +
			"Running DroidScope as administrator resolves most of them.",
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
