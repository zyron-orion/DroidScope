package report

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"droidscope/internal/types"
)

// Data is everything a report may include. Optional sections are pointers so
// "not collected" is distinguishable from "collected and empty".
type Data struct {
	Generated   time.Time
	App         types.AppInfo
	Overview    types.Overview
	Hardware    types.HardwareInfo
	Processes   []types.ProcessInfo
	Diagnosis   types.Diagnosis
	Bottleneck  types.BottleneckVerdict
	Health      types.HealthReport
	Thermal     types.ThermalState
	Network     types.NetworkDetectivePayload
	Apps        []types.AppProfile
	Timeline    []types.TimelinePoint
	Leaks       types.LeakReport
	StorePath   string
	StoreSize   int64
	SampleCount int64
}

// Options selects which sections to include.
type Options struct {
	IncludeTimeline bool
	IncludeApps     bool
	IncludeThermal  bool
	IncludeNetwork  bool
	IncludeHealth   bool
	IncludeProcs    bool
}

// DefaultOptions enables everything.
func DefaultOptions() Options {
	return Options{
		IncludeTimeline: true,
		IncludeApps:     true,
		IncludeThermal:  true,
		IncludeNetwork:  true,
		IncludeHealth:   true,
		IncludeProcs:    true,
	}
}

// Generate writes a PDF report and returns its path and size.
func Generate(data Data, options Options, path string) (types.ReportResult, error) {
	result := types.ReportResult{Generated: time.Now().Unix()}

	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			result.Error = err.Error()
			return result, err
		}
		path = defaultPath
	}

	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			result.Error = fmt.Sprintf("create report folder: %v", err)
			return result, err
		}
	}

	doc := newPDF(
		fmt.Sprintf("DroidScope Diagnostic Report - %s", data.Overview.System.Hostname),
		"DroidScope",
		"System diagnostic report generated locally",
	)

	sections := 0
	writeCover(doc, data)
	sections++

	writeHealth(doc, data)
	sections++

	writeDiagnosis(doc, data)
	sections++

	writeBottleneck(doc, data)
	sections++

	if options.IncludeProcs {
		writeProcesses(doc, data)
		sections++
	}

	if options.IncludeThermal {
		writeThermal(doc, data)
		sections++
	}

	if options.IncludeNetwork {
		writeNetwork(doc, data)
		sections++
	}

	if options.IncludeTimeline {
		writeTimeline(doc, data)
		sections++
	}

	if options.IncludeApps {
		writeApps(doc, data)
		sections++
	}

	writeHardware(doc, data)
	sections++

	writeProvenance(doc, data)
	sections++

	content := doc.build()
	if err := os.WriteFile(path, content, 0o644); err != nil {
		result.Error = fmt.Sprintf("write report: %v", err)
		return result, err
	}

	info, err := os.Stat(path)
	if err == nil {
		result.Bytes = info.Size()
	}

	result.OK = true
	result.Path = path
	result.Pages = len(doc.pages)
	result.Sections = sections
	return result, nil
}

// DefaultPath puts the report next to the user's documents, named by host and
// time so repeated runs do not overwrite each other.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home folder: %w", err)
	}

	dir := filepath.Join(home, "Documents", "DroidScope Reports")
	name := fmt.Sprintf("DroidScope-%s.pdf", time.Now().Format("2006-01-02-1504"))
	return filepath.Join(dir, name), nil
}

func writeCover(doc *pdf, data Data) {
	system := data.Overview.System

	doc.y -= 10
	doc.text("DroidScope", 26, true, 0.08, 0)
	doc.y -= 2
	doc.text("System Diagnostic Report", 15, false, 0.35, 0)
	doc.y -= 8
	doc.rule(1.2, 0.15)
	doc.y -= 4

	doc.text(system.Hostname, 13, true, 0.15, 0)
	doc.text(fmt.Sprintf("Generated %s", data.Generated.Format("2 January 2006 at 15:04")),
		8.5, false, 0.45, 0)

	doc.y -= 6
	doc.paragraph("This report was produced entirely on this machine. DroidScope makes no "+
		"network requests and uploads nothing; every value below was read from Windows "+
		"performance counters, WMI classes and the kernel process table at the time shown. "+
		"Where a sensor or data source was unavailable, the report says so rather than "+
		"supplying an estimate.", 8.5, 0.35)

	doc.y -= 4
	doc.kv("Application version", data.App.Version)
	doc.kv("Build", data.App.Build)
	doc.kv("Runtime", data.App.Runtime)
	doc.kv("Elevation", elevationText(data.App.Elevated))
	doc.kv("Session started", data.App.StartedAt)
}

func elevationText(elevated bool) string {
	if elevated {
		return "Administrator"
	}
	return "Standard user"
}

func writeHealth(doc *pdf, data Data) {
	health := data.Health

	doc.heading("System health score")
	doc.text(fmt.Sprintf("%d / 100", health.Score), 22, true, 0.1, 0)
	doc.text(fmt.Sprintf("%s — %s", health.Grade, health.GradeNote), 9, false, 0.3, 0)
	doc.y -= 2
	doc.paragraph(fmt.Sprintf("Scored from %d of %d categories; confidence %s. "+
		"Categories without usable data are excluded and their weight is redistributed, "+
		"so a missing sensor never lowers the score.",
		health.Available, health.Total, health.Confidence), 8, 0.4)

	doc.y -= 2
	for _, category := range health.Categories {
		label := category.Label
		if !category.Available {
			doc.textAt(contentLeft, doc.y, label, 8.5, false, 0.45)
			doc.textAt(contentLeft+150, doc.y, "not available", 8.5, false, 0.55)
			doc.y -= 14
			continue
		}
		doc.textAt(contentLeft, doc.y, label, 8.5, false, 0.2)
		doc.textAt(contentLeft+150, doc.y, fmt.Sprintf("%d", category.Score), 8.5, true, 0.15)
		doc.bar(float64(category.Score)/100, 0.25)
	}

	if len(health.TopIssues) > 0 {
		doc.y -= 2
		doc.subheading("What lowered the score")
		for _, issue := range health.TopIssues {
			doc.bullet(issue)
		}
	}

	if len(health.Advice) > 0 {
		doc.subheading("Recommended actions")
		for _, advice := range health.Advice {
			doc.bullet(advice)
		}
	}
}

func writeDiagnosis(doc *pdf, data Data) {
	diagnosis := data.Diagnosis

	doc.heading("Detected issues")
	doc.text(diagnosis.Headline, 11, true, 0.15, 0)
	doc.paragraph(diagnosis.Summary, 8.5, 0.4)
	doc.text(fmt.Sprintf("%d checks evaluated, %d flagged something.",
		diagnosis.RulesRun, diagnosis.RulesFired), 8, false, 0.5, 0)
	doc.y -= 4

	if len(diagnosis.Findings) == 0 {
		doc.paragraph("No issues were detected on the sample used for this report.", 8.5, 0.4)
		return
	}

	for index, finding := range diagnosis.Findings {
		if index > 0 {
			doc.y -= 3
		}
		doc.ensureSpace(60)
		doc.text(fmt.Sprintf("[%s] %s", upper(finding.Severity), finding.Title), 9.5, true, 0.12, 0)
		doc.paragraph(finding.Detail, 8, 0.35)
		if len(finding.Evidence) > 0 {
			doc.text("Evidence:", 7.5, true, 0.45, 6)
			for _, evidence := range finding.Evidence {
				for _, line := range wrap("- "+evidence, 7.5, contentWidth-14) {
					doc.text(line, 7.5, false, 0.45, 10)
				}
			}
		}
		if finding.Advice != "" {
			doc.text("Suggested action:", 7.5, true, 0.45, 6)
			for _, line := range wrap(finding.Advice, 7.5, contentWidth-14) {
				doc.text(line, 7.5, false, 0.4, 10)
			}
		}
		doc.y -= 2
	}
}

func writeBottleneck(doc *pdf, data Data) {
	verdict := data.Bottleneck

	doc.heading("Bottleneck analysis")
	if verdict.Primary == "unknown" || verdict.SamplesUsed == 0 {
		doc.paragraph(verdict.Explanation, 8.5, 0.4)
		return
	}

	primary := verdict.Primary
	if primary == "none" {
		primary = "No single bottleneck"
	}
	doc.text(primary, 12, true, 0.15, 0)
	doc.text(fmt.Sprintf("Confidence: %s · based on %d seconds of samples",
		verdict.Confidence, verdict.SamplesUsed), 8, false, 0.45, 0)
	doc.y -= 2
	doc.paragraph(verdict.Explanation, 8.5, 0.35)
	doc.y -= 2

	rows := make([][]string, 0, len(verdict.Signals))
	for _, signal := range verdict.Signals {
		value := "unavailable"
		if signal.Available {
			value = fmt.Sprintf("%.0f %s", signal.Value, signal.Unit)
		}
		pressure := "—"
		if signal.Available {
			pressure = fmt.Sprintf("%.0f%%", signal.Pressure)
		}
		rows = append(rows, []string{signal.Name, value, pressure, trim(signal.Detail, 70)})
	}
	doc.table([]string{"Subsystem", "Measured", "Pressure", "Detail"},
		rows, []float64{16, 20, 14, 50})

	if len(verdict.Advice) > 0 {
		doc.subheading("How to improve it")
		for _, advice := range verdict.Advice {
			doc.bullet(advice)
		}
	}
}

func writeProcesses(doc *pdf, data Data) {
	doc.heading("Top processes")

	processes := append([]types.ProcessInfo(nil), data.Processes...)
	sort.Slice(processes, func(i, j int) bool { return processes[i].CPU > processes[j].CPU })
	if len(processes) > 15 {
		processes = processes[:15]
	}

	rows := make([][]string, 0, len(processes))
	for _, process := range processes {
		rows = append(rows, []string{
			trim(process.Name, 30),
			fmt.Sprintf("%d", process.PID),
			fmt.Sprintf("%.1f%%", process.CPU),
			fmt.Sprintf("%.1f MB", process.Memory),
			fmt.Sprintf("%d", process.Threads),
			fmt.Sprintf("%d", process.Handles),
			process.Status,
		})
	}

	doc.table([]string{"Process", "PID", "CPU", "Memory", "Threads", "Handles", "Status"},
		rows, []float64{34, 10, 10, 14, 11, 11, 14})

	doc.text(fmt.Sprintf("%d processes were running when this report was generated.",
		len(data.Processes)), 8, false, 0.45, 0)
}

func writeThermal(doc *pdf, data Data) {
	doc.heading("Thermal state")
	thermal := data.Thermal

	if !thermal.Available {
		doc.paragraph("No temperature sensor responded on this device. Windows exposes "+
			"temperatures through the ACPI thermal zone and vendor WMI classes; when neither "+
			"is present there is nothing to read, and DroidScope does not estimate a value.",
			8.5, 0.4)
	} else {
		doc.paragraph(fmt.Sprintf("Thermal pressure: %s. %s", thermal.Pressure, thermal.Availability),
			8.5, 0.4)

		rows := make([][]string, 0, len(thermal.Sensors))
		for _, sensor := range thermal.Sensors {
			rows = append(rows, []string{
				trim(sensor.Label, 34),
				sensor.Kind,
				fmt.Sprintf("%.1f %s", sensor.Value, sensor.Unit),
				trim(sensor.Source, 30),
			})
		}
		doc.table([]string{"Sensor", "Kind", "Reading", "Source"},
			rows, []float64{34, 14, 18, 34})

		if thermal.ThrottleNote != "" {
			doc.paragraph(thermal.ThrottleNote, 8, 0.4)
		}
	}

	// The probe log is what proves the absence was checked rather than assumed.
	doc.subheading("Sensor sources probed")
	rows := make([][]string, 0, len(thermal.SourcesTried))
	for _, attempt := range thermal.SourcesTried {
		status := "not available"
		if attempt.OK {
			status = fmt.Sprintf("%d reading(s)", attempt.Count)
		}
		rows = append(rows, []string{trim(attempt.Name, 40), status, trim(attempt.Message, 48)})
	}
	doc.table([]string{"Source", "Result", "Detail"}, rows, []float64{34, 18, 48})
}

func writeNetwork(doc *pdf, data Data) {
	doc.heading("Network")
	network := data.Network

	doc.kv("Active adapter", network.ActiveAdapter)
	doc.kv("Download", fmt.Sprintf("%.2f MB/s", network.DownloadBps/(1024*1024)))
	doc.kv("Upload", fmt.Sprintf("%.2f MB/s", network.UploadBps/(1024*1024)))
	doc.kv("Received since boot", fmt.Sprintf("%.1f MB", float64(network.TotalRecv)/(1024*1024)))
	doc.kv("Sent since boot", fmt.Sprintf("%.1f MB", float64(network.TotalSent)/(1024*1024)))
	if network.LatencyMs != nil {
		source := network.LatencySource
		if source == "" {
			source = "ICMP echo"
		}
		doc.kv("Latency", fmt.Sprintf("%.0f ms via %s", *network.LatencyMs, source))
	} else {
		doc.kv("Latency", "not measured")
	}
	doc.kv("TCP endpoints", fmt.Sprintf("%d (%d established, %d listening)",
		network.ConnectionCount, network.Established, network.Listening))

	doc.y -= 2
	doc.paragraph(network.PerProcessNote, 7.5, 0.5)

	if len(network.Apps) > 0 {
		doc.subheading("Processes holding sockets")
		rows := make([][]string, 0, len(network.Apps))
		for index, app := range network.Apps {
			if index >= 12 {
				break
			}
			rows = append(rows, []string{
				trim(app.Name, 30),
				fmt.Sprintf("%d", app.PID),
				fmt.Sprintf("%d", app.Conns),
				fmt.Sprintf("%.0f%%", app.Share),
			})
		}
		doc.table([]string{"Process", "PID", "Sockets", "Estimated share"},
			rows, []float64{40, 14, 16, 30})
	}

	if len(network.Connections) > 0 {
		doc.subheading("Established connections")
		rows := make([][]string, 0, 12)
		shown := 0
		for _, entry := range network.Connections {
			if entry.State != "Established" || shown >= 12 {
				continue
			}
			rows = append(rows, []string{
				trim(entry.ProcessName, 24),
				fmt.Sprintf("%s:%d", trim(entry.LocalAddr, 18), entry.LocalPort),
				fmt.Sprintf("%s:%d", trim(entry.RemoteAddr, 18), entry.RemotePort),
			})
			shown++
		}
		doc.table([]string{"Process", "Local", "Remote"}, rows, []float64{30, 35, 35})
	}
}

func writeTimeline(doc *pdf, data Data) {
	doc.heading("Performance history")

	if len(data.Timeline) == 0 {
		doc.paragraph("No stored history is available yet. DroidScope records one sample "+
			"per second into a local database and rolls it up hourly; the timeline fills "+
			"in as the application runs.", 8.5, 0.4)
		return
	}

	points := data.Timeline
	doc.paragraph(fmt.Sprintf("%d stored samples cover %s to %s.",
		len(points),
		time.Unix(points[0].At, 0).Format("2 Jan 15:04"),
		time.Unix(points[len(points)-1].At, 0).Format("2 Jan 15:04")), 8, 0.45)

	// Summarise rather than dumping every row: min, average and max per metric.
	type summary struct {
		label         string
		min, avg, max float64
		unit          string
	}

	build := func(label, unit string, pick func(types.TimelinePoint) (float64, bool)) summary {
		result := summary{label: label, unit: unit, min: 1e9}
		var sum float64
		var count int
		for _, point := range points {
			value, ok := pick(point)
			if !ok {
				continue
			}
			if value < result.min {
				result.min = value
			}
			if value > result.max {
				result.max = value
			}
			sum += value
			count++
		}
		if count == 0 {
			result.min = 0
			return result
		}
		result.avg = sum / float64(count)
		return result
	}

	summaries := []summary{
		build("CPU", "%", func(p types.TimelinePoint) (float64, bool) { return p.CPU, true }),
		build("Memory", "%", func(p types.TimelinePoint) (float64, bool) { return p.Memory, true }),
		build("Disk busy", "%", func(p types.TimelinePoint) (float64, bool) { return p.Disk, true }),
		build("Network", "MB/s", func(p types.TimelinePoint) (float64, bool) { return p.Network, true }),
		build("CPU temperature", "°C", func(p types.TimelinePoint) (float64, bool) {
			if p.CPUTemp == nil {
				return 0, false
			}
			return *p.CPUTemp, true
		}),
	}

	rows := make([][]string, 0, len(summaries))
	for _, item := range summaries {
		rows = append(rows, []string{
			item.label,
			fmt.Sprintf("%.1f %s", item.min, item.unit),
			fmt.Sprintf("%.1f %s", item.avg, item.unit),
			fmt.Sprintf("%.1f %s", item.max, item.unit),
		})
	}
	doc.table([]string{"Metric", "Minimum", "Average", "Maximum"},
		rows, []float64{34, 22, 22, 22})
}

func writeApps(doc *pdf, data Data) {
	doc.heading("Application fingerprints")

	if len(data.Apps) == 0 {
		doc.paragraph("No application profiles have been recorded yet. DroidScope samples "+
			"the process table every two minutes to build these profiles.", 8.5, 0.4)
		return
	}

	apps := append([]types.AppProfile(nil), data.Apps...)
	sort.Slice(apps, func(i, j int) bool { return apps[i].MemPeak > apps[j].MemPeak })
	if len(apps) > 12 {
		apps = apps[:12]
	}

	rows := make([][]string, 0, len(apps))
	for _, app := range apps {
		rows = append(rows, []string{
			trim(app.Name, 26),
			app.Category,
			fmt.Sprintf("%.0f%%", app.CPUAvg),
			fmt.Sprintf("%.0f%%", app.CPUPeak),
			fmt.Sprintf("%.0f MB", app.MemAvg),
			fmt.Sprintf("%.0f MB", app.MemPeak),
			app.Trend,
		})
	}
	doc.table([]string{"Application", "Role", "CPU avg", "CPU peak", "Mem avg", "Mem peak", "Trend"},
		rows, []float64{28, 16, 11, 12, 11, 12, 10})

	if len(data.Leaks.Suspects) > 0 {
		doc.subheading("Possible memory growth")
		for _, suspect := range data.Leaks.Suspects {
			if suspect.Confidence == "low" {
				continue
			}
			doc.text(fmt.Sprintf("%s: +%.0f MB over %.0f minutes (confidence %s)",
				suspect.Name, suspect.GrowthMB, suspect.DurationMin, suspect.Confidence),
				8, false, 0.25, 0)
			for _, evidence := range suspect.Evidence {
				for _, line := range wrap("- "+evidence, 7.5, contentWidth-10) {
					doc.text(line, 7.5, false, 0.45, 8)
				}
			}
			doc.y -= 2
		}
	} else {
		doc.paragraph("No process showed the steady, unreleased memory growth that "+
			"indicates a leak.", 8, 0.45)
	}
}

func writeHardware(doc *pdf, data Data) {
	doc.heading("Hardware and operating system")

	system := data.Overview.System
	doc.kv("Hostname", system.Hostname)
	doc.kv("Operating system", system.OSName)
	doc.kv("Version", system.OSVersion)
	doc.kv("Build", system.OSBuild)
	doc.kv("Architecture", system.Architecture)
	doc.kv("Manufacturer", system.Manufacturer)
	doc.kv("Model", system.Model)
	doc.kv("Motherboard", system.Motherboard)
	if system.BIOS != "" && system.BIOSDate != "" {
		doc.kv("BIOS", fmt.Sprintf("%s (%s)", system.BIOS, system.BIOSDate))
	} else if system.BIOS != "" {
		doc.kv("BIOS", system.BIOS)
	} else {
		doc.kv("BIOS", "")
	}
	doc.kv("Secure Boot", data.Hardware.SecureBoot)
	doc.kv("Virtualisation", data.Hardware.Hypervisor)
	doc.kv("Uptime", formatUptime(system.UptimeSec))

	cpu := data.Overview.CPU
	doc.y -= 2
	doc.subheading("Processor")
	doc.kv("Model", cpu.Model)
	doc.kv("Vendor", cpu.Vendor)
	doc.kv("Cores / threads", fmt.Sprintf("%d / %d", cpu.Cores, cpu.Threads))
	doc.kv("Base clock", fmt.Sprintf("%.0f MHz", cpu.BaseMHz))
	doc.kv("Current clock", fmt.Sprintf("%.0f MHz", cpu.CurrentMHz))
	doc.kv("L2 / L3 cache", fmt.Sprintf("%d KB / %d KB", cpu.L2KB, cpu.L3KB))
	doc.kv("Socket", cpu.Socket)

	memory := data.Overview.Memory
	doc.y -= 2
	doc.subheading("Memory")
	doc.kv("Installed (usable)", fmt.Sprintf("%.1f GB", float64(memory.Total)/(1024*1024*1024)))
	doc.kv("In use", fmt.Sprintf("%.1f GB (%.1f%%)",
		float64(memory.Used)/(1024*1024*1024), memory.UsedPercent))

	// Type and slot count come from SMBIOS, which laptops often leave blank.
	// Printing "0 MT/s" would read as a measured zero rather than a gap.
	if memory.MemoryType != "" && memory.SpeedMTs > 0 {
		doc.kv("Type / speed", fmt.Sprintf("%s / %d MT/s", memory.MemoryType, memory.SpeedMTs))
	} else if memory.SpeedMTs > 0 {
		doc.kv("Speed", fmt.Sprintf("%d MT/s", memory.SpeedMTs))
	} else {
		doc.kv("Type / speed", "")
	}

	if memory.SlotsTotal > 0 {
		doc.kv("Slots used", fmt.Sprintf("%d of %d", memory.SlotsUsed, memory.SlotsTotal))
	} else {
		doc.kv("Slots used", "")
	}

	for _, module := range memory.Modules {
		doc.kv("  "+module.Slot,
			fmt.Sprintf("%.0f GB %s %s", module.CapacityGB, module.Manufacturer, module.PartNumber))
	}

	doc.y -= 2
	doc.subheading("Storage")
	rows := make([][]string, 0, len(data.Overview.Storage.Drives))
	for _, drive := range data.Overview.Storage.Drives {
		rows = append(rows, []string{
			drive.Mount,
			trim(drive.Name, 22),
			fmt.Sprintf("%.1f GB", drive.Total),
			fmt.Sprintf("%.1f GB", drive.Used),
			fmt.Sprintf("%.0f%%", drive.Used/drive.Total*100),
			drive.Type,
			drive.Health,
		})
	}
	doc.table([]string{"Volume", "Label", "Total", "Used", "Full", "Type", "Health"},
		rows, []float64{10, 28, 13, 13, 9, 15, 12})

	if len(system.GPU) > 0 {
		doc.y -= 2
		doc.subheading("Graphics")
		for _, gpu := range system.GPU {
			doc.kv("Adapter", gpu)
		}
	}
}

func writeProvenance(doc *pdf, data Data) {
	doc.heading("Data provenance and privacy")

	doc.paragraph("Every value in this report was measured on this machine at the time "+
		"shown on the cover. DroidScope has no cloud component, no account system and no "+
		"telemetry. It makes no outbound network connections except the optional ICMP echo "+
		"to your own gateway, which is used to measure local latency.", 8.5, 0.35)

	doc.y -= 2
	doc.kv("Primary sources", "Windows performance counters (PDH), WMI, kernel process table")
	doc.kv("History database", data.StorePath)
	doc.kv("Database size", formatBytes(data.StoreSize))
	doc.kv("Stored samples", fmt.Sprintf("%d", data.SampleCount))
	doc.kv("Report generated", data.Generated.Format("2 January 2006 at 15:04:05"))

	if len(data.Overview.Errors) > 0 {
		doc.y -= 2
		doc.subheading("Data sources that reported a problem")
		for _, message := range data.Overview.Errors {
			doc.bullet(message)
		}
	}

	doc.y -= 6
	doc.rule(0.5, 0.7)
	doc.text("Generated by DroidScope · No cloud. No account. No tracking.", 8, false, 0.5, 0)
}

// bullet draws one bulleted line, wrapping as needed.
func (d *pdf) bullet(value string) {
	lines := wrap(value, 8.5, contentWidth-14)
	for index, line := range lines {
		marker := ""
		if index == 0 {
			marker = "- "
		}
		d.text(marker+line, 8.5, false, 0.3, 8)
	}
}

func formatUptime(seconds uint64) string {
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60

	switch {
	case days > 0:
		return fmt.Sprintf("%d days, %d hours, %d minutes", days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%d hours, %d minutes", hours, minutes)
	default:
		return fmt.Sprintf("%d minutes", minutes)
	}
}

func formatBytes(bytes int64) string {
	switch {
	case bytes >= 1024*1024*1024:
		return fmt.Sprintf("%.2f GB", float64(bytes)/(1024*1024*1024))
	case bytes >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	case bytes >= 1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%d bytes", bytes)
	}
}

func upper(value string) string {
	upper := make([]byte, len(value))
	for index := 0; index < len(value); index++ {
		character := value[index]
		if 'a' <= character && character <= 'z' {
			character -= 'a' - 'A'
		}
		upper[index] = character
	}
	return string(upper)
}
