package report

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"droidscope/internal/i18n"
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

// Generate writes a PDF report in lang and returns its path and size.
//
// Every word comes from the message catalog, so the document speaks the
// interface language; newPDF switches on the Persian font and the
// right-to-left row builders when that language is FA.
//
// The info dictionary is the one part that stays English. A PDF literal string
// has no UTF-8 form, and the sanitizer that keeps the standard fonts intact
// would turn a Persian title into a run of spaces, so the metadata uses the
// English keys while the visible cover uses the localized ones.
func Generate(data Data, options Options, path string, lang i18n.Lang) (types.ReportResult, error) {
	result := types.ReportResult{Generated: time.Now().Unix()}

	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			result.Error = i18n.T(lang, "report.error.home", i18n.Args("error", err.Error()))
			return result, err
		}
		path = defaultPath
	}

	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			result.Error = i18n.T(lang, "report.error.folder", i18n.Args("error", err.Error()))
			return result, err
		}
	}

	doc := newPDF(
		i18n.T(i18n.EN, "report.meta.title", i18n.Args("hostname", data.Overview.System.Hostname)),
		i18n.T(i18n.EN, "report.meta.author", nil),
		i18n.T(i18n.EN, "report.meta.subject", nil),
		lang,
	)

	sections := 0
	writeCover(doc, data, lang)
	sections++

	writeHealth(doc, data, lang)
	sections++

	writeDiagnosis(doc, data, lang)
	sections++

	writeBottleneck(doc, data, lang)
	sections++

	if options.IncludeProcs {
		writeProcesses(doc, data, lang)
		sections++
	}

	if options.IncludeThermal {
		writeThermal(doc, data, lang)
		sections++
	}

	if options.IncludeNetwork {
		writeNetwork(doc, data, lang)
		sections++
	}

	if options.IncludeTimeline {
		writeTimeline(doc, data, lang)
		sections++
	}

	if options.IncludeApps {
		writeApps(doc, data, lang)
		sections++
	}

	writeHardware(doc, data, lang)
	sections++

	writeProvenance(doc, data, lang)
	sections++

	content := doc.build()
	if err := os.WriteFile(path, content, 0o644); err != nil {
		result.Error = i18n.T(lang, "report.error.write", i18n.Args("error", err.Error()))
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
		return "", err
	}

	dir := filepath.Join(home, "Documents", "DroidScope Reports")
	name := "DroidScope-" + time.Now().Format("2006-01-02-1504") + ".pdf"
	return filepath.Join(dir, name), nil
}

func writeCover(doc *pdf, data Data, lang i18n.Lang) {
	system := data.Overview.System

	doc.y -= 10
	doc.text(i18n.T(lang, "report.cover.title", nil), 26, true, 0.08, 0)
	doc.y -= 2
	doc.text(i18n.T(lang, "report.cover.subtitle", nil), 15, false, 0.35, 0)
	doc.y -= 8
	doc.rule(1.2, 0.15)
	doc.y -= 4

	doc.text(system.Hostname, 13, true, 0.15, 0)
	doc.text(i18n.T(lang, "report.cover.generated",
		i18n.Args("date", reportDate(lang, data.Generated), "time", data.Generated.Format("15:04"))),
		8.5, false, 0.45, 0)

	doc.y -= 6
	doc.paragraph(i18n.T(lang, "report.cover.localNote", nil), 8.5, 0.35)

	doc.y -= 4
	doc.kv(i18n.T(lang, "report.cover.kv.appVersion", nil), data.App.Version)
	doc.kv(i18n.T(lang, "report.cover.kv.build", nil), data.App.Build)
	doc.kv(i18n.T(lang, "report.cover.kv.runtime", nil), data.App.Runtime)
	doc.kv(i18n.T(lang, "report.cover.kv.elevation", nil), elevationText(lang, data.App.Elevated))
	doc.kv(i18n.T(lang, "report.cover.kv.sessionStarted", nil), data.App.StartedAt)
}

func elevationText(lang i18n.Lang, elevated bool) string {
	if elevated {
		return i18n.T(lang, "report.cover.elevation.administrator", nil)
	}
	return i18n.T(lang, "report.cover.elevation.standard", nil)
}

// reportDate formats the cover timestamp. The Persian document uses an ISO
// date because a day-month-year string contains spaces and separate runs, which
// the bidi algorithm reorders inside a right-to-left sentence. An ISO date is a
// single left-to-right token and keeps its order. The English wording stays
// exactly what it was.
func reportDate(lang i18n.Lang, value time.Time) string {
	if lang == i18n.FA {
		return value.Format("2006-01-02")
	}
	return value.Format("2 January 2006")
}

// reportDateTime is the full timestamp shown in the provenance table.
func reportDateTime(lang i18n.Lang, value time.Time) string {
	if lang == i18n.FA {
		return value.Format("2006-01-02 15:04:05")
	}
	return value.Format("2 January 2006 at 15:04:05")
}

// reportShortDate labels one point of the stored history. A space separates the
// two number runs, and the bidi algorithm keeps a space between numbers inside
// the same left-to-right run; a "T" separator would instead split them into a
// number run and a text run, which the right-to-left paragraph reorders.
func reportShortDate(lang i18n.Lang, value time.Time) string {
	if lang == i18n.FA {
		return value.Format("2006-01-02 15:04")
	}
	return value.Format("2 Jan 15:04")
}

func writeHealth(doc *pdf, data Data, lang i18n.Lang) {
	health := data.Health

	doc.heading(i18n.T(lang, "report.health.heading", nil))
	if lang == i18n.FA {
		// Vazirmatn rises higher above the baseline than Helvetica, so a 22 pt
		// line placed right under the heading would overprint it. The English
		// layout keeps its original spacing.
		doc.y -= 9
	}
	doc.text(i18n.T(lang, "report.health.score", i18n.Args("score", health.Score)),
		22, true, 0.1, 0)
	doc.text(i18n.T(lang, "report.health.grade", i18n.Args(
		"grade", i18n.Label(lang, "grade", health.Grade),
		"note", health.GradeNote)), 9, false, 0.3, 0)
	doc.y -= 2
	doc.paragraph(i18n.T(lang, "report.health.scoredFrom", i18n.Args(
		"available", health.Available,
		"total", health.Total,
		"confidence", i18n.Label(lang, "confidence", health.Confidence))), 8, 0.4)

	doc.y -= 2
	unavailable := i18n.T(lang, "report.health.categoryUnavailable", nil)
	for _, category := range health.Categories {
		label := category.Label
		if !category.Available {
			doc.textAt(contentLeft, doc.y, label, 8.5, false, 0.45)
			doc.textAt(contentLeft+150, doc.y, unavailable, 8.5, false, 0.55)
			doc.y -= 14
			continue
		}
		doc.textAt(contentLeft, doc.y, label, 8.5, false, 0.2)
		doc.textAt(contentLeft+150, doc.y, i18n.Num(category.Score), 8.5, true, 0.15)
		doc.bar(float64(category.Score)/100, 0.25)
	}

	if len(health.TopIssues) > 0 {
		doc.y -= 2
		doc.subheading(i18n.T(lang, "report.health.issuesHeading", nil))
		for _, issue := range health.TopIssues {
			doc.bullet(issue)
		}
	}

	if len(health.Advice) > 0 {
		doc.subheading(i18n.T(lang, "report.health.adviceHeading", nil))
		for _, advice := range health.Advice {
			doc.bullet(advice)
		}
	}
}

func writeDiagnosis(doc *pdf, data Data, lang i18n.Lang) {
	diagnosis := data.Diagnosis

	doc.heading(i18n.T(lang, "report.diagnosis.heading", nil))
	doc.text(diagnosis.Headline, 11, true, 0.15, 0)
	doc.paragraph(diagnosis.Summary, 8.5, 0.4)
	doc.text(i18n.T(lang, "report.diagnosis.checksSummary", i18n.Args(
		"checks", diagnosis.RulesRun,
		"flagged", diagnosis.RulesFired)), 8, false, 0.5, 0)
	doc.y -= 4

	if len(diagnosis.Findings) == 0 {
		doc.paragraph(i18n.T(lang, "report.diagnosis.none", nil), 8.5, 0.4)
		return
	}

	// The severity ids are lowercase because the interface compares them; the
	// document prints them upper-cased, and upper() leaves the Persian label
	// alone because that script has no case.
	evidenceLabel := i18n.T(lang, "report.diagnosis.evidenceLabel", nil)
	adviceLabel := i18n.T(lang, "report.diagnosis.adviceLabel", nil)

	for index, finding := range diagnosis.Findings {
		if index > 0 {
			doc.y -= 3
		}
		doc.ensureSpace(60)
		doc.text(i18n.T(lang, "report.diagnosis.findingTitle", i18n.Args(
			"severity", upper(i18n.Label(lang, "severity", finding.Severity)),
			"title", finding.Title)), 9.5, true, 0.12, 0)
		doc.paragraph(finding.Detail, 8, 0.35)
		if len(finding.Evidence) > 0 {
			doc.text(evidenceLabel, 7.5, true, 0.45, 6)
			for _, evidence := range finding.Evidence {
				for _, line := range wrap("- "+evidence, 7.5, contentWidth-14) {
					doc.text(line, 7.5, false, 0.45, 10)
				}
			}
		}
		if finding.Advice != "" {
			doc.text(adviceLabel, 7.5, true, 0.45, 6)
			for _, line := range wrap(finding.Advice, 7.5, contentWidth-14) {
				doc.text(line, 7.5, false, 0.4, 10)
			}
		}
		doc.y -= 2
	}
}

func writeBottleneck(doc *pdf, data Data, lang i18n.Lang) {
	verdict := data.Bottleneck

	doc.heading(i18n.T(lang, "report.bottleneck.heading", nil))
	if verdict.Primary == "unknown" || verdict.SamplesUsed == 0 {
		doc.paragraph(verdict.Explanation, 8.5, 0.4)
		return
	}

	primary := i18n.Label(lang, "signal", verdict.Primary)
	if verdict.Primary == "none" {
		primary = i18n.T(lang, "report.bottleneck.noSingle", nil)
	}
	doc.text(primary, 12, true, 0.15, 0)
	doc.text(i18n.T(lang, "report.bottleneck.confidence", i18n.Args(
		"confidence", i18n.Label(lang, "confidence", verdict.Confidence),
		"seconds", verdict.SamplesUsed)), 8, false, 0.45, 0)
	doc.y -= 2
	doc.paragraph(verdict.Explanation, 8.5, 0.35)
	doc.y -= 2

	unavailable := i18n.T(lang, "report.bottleneck.valueUnavailable", nil)
	rows := make([][]string, 0, len(verdict.Signals))
	for _, signal := range verdict.Signals {
		value := unavailable
		if signal.Available {
			value = i18n.Fixed(signal.Value, 0) + " " + i18n.Label(lang, "unit", signal.Unit)
		}
		pressure := "—"
		if signal.Available {
			pressure = i18n.Fixed(signal.Pressure, 0) + "%"
		}
		rows = append(rows, []string{
			i18n.Label(lang, "signal", signal.Name),
			value,
			pressure,
			trim(signal.Detail, 70),
		})
	}
	doc.table([]string{
		i18n.T(lang, "report.bottleneck.col.subsystem", nil),
		i18n.T(lang, "report.bottleneck.col.measured", nil),
		i18n.T(lang, "report.bottleneck.col.pressure", nil),
		i18n.T(lang, "report.bottleneck.col.detail", nil),
	}, rows, []float64{16, 20, 14, 50})

	if len(verdict.Advice) > 0 {
		doc.subheading(i18n.T(lang, "report.bottleneck.adviceHeading", nil))
		for _, advice := range verdict.Advice {
			doc.bullet(advice)
		}
	}
}

func writeProcesses(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.processes.heading", nil))

	processes := append([]types.ProcessInfo(nil), data.Processes...)
	sort.Slice(processes, func(i, j int) bool { return processes[i].CPU > processes[j].CPU })
	if len(processes) > 15 {
		processes = processes[:15]
	}

	rows := make([][]string, 0, len(processes))
	for _, process := range processes {
		rows = append(rows, []string{
			trim(process.Name, 30),
			i18n.Num(int(process.PID)),
			i18n.Fixed(process.CPU, 1) + "%",
			i18n.Fixed(process.Memory, 1) + " MB",
			i18n.Num(int(process.Threads)),
			i18n.Num(int(process.Handles)),
			i18n.Label(lang, "status", process.Status),
		})
	}

	doc.table([]string{
		i18n.T(lang, "report.processes.col.process", nil),
		i18n.T(lang, "report.processes.col.pid", nil),
		i18n.T(lang, "report.processes.col.cpu", nil),
		i18n.T(lang, "report.processes.col.memory", nil),
		i18n.T(lang, "report.processes.col.threads", nil),
		i18n.T(lang, "report.processes.col.handles", nil),
		i18n.T(lang, "report.processes.col.status", nil),
	}, rows, []float64{34, 10, 10, 14, 11, 11, 14})

	doc.text(i18n.T(lang, "report.processes.count",
		i18n.Args("processes", len(data.Processes))), 8, false, 0.45, 0)
}

func writeThermal(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.thermal.heading", nil))
	thermal := data.Thermal

	if !thermal.Available {
		doc.paragraph(i18n.T(lang, "report.thermal.noSensor", nil), 8.5, 0.4)
	} else {
		doc.paragraph(i18n.T(lang, "report.thermal.pressure", i18n.Args(
			"pressure", i18n.Label(lang, "pressure", thermal.Pressure),
			"availability", thermal.Availability)), 8.5, 0.4)

		rows := make([][]string, 0, len(thermal.Sensors))
		for _, sensor := range thermal.Sensors {
			rows = append(rows, []string{
				trim(sensor.Label, 34),
				i18n.Label(lang, "kind", sensor.Kind),
				i18n.Fixed(sensor.Value, 1) + " " + sensor.Unit,
				trim(sensor.Source, 30),
			})
		}
		doc.table([]string{
			i18n.T(lang, "report.thermal.col.sensor", nil),
			i18n.T(lang, "report.thermal.col.kind", nil),
			i18n.T(lang, "report.thermal.col.reading", nil),
			i18n.T(lang, "report.thermal.col.source", nil),
		}, rows, []float64{34, 14, 18, 34})

		if thermal.ThrottleNote != "" {
			doc.paragraph(thermal.ThrottleNote, 8, 0.4)
		}
	}

	// The probe log is what proves the absence was checked rather than assumed.
	doc.subheading(i18n.T(lang, "report.thermal.probedHeading", nil))
	unavailable := i18n.T(lang, "report.thermal.probeUnavailable", nil)
	rows := make([][]string, 0, len(thermal.SourcesTried))
	for _, attempt := range thermal.SourcesTried {
		status := unavailable
		if attempt.OK {
			status = i18n.T(lang, "report.thermal.probeReadings", i18n.Args("readings", attempt.Count))
		}
		rows = append(rows, []string{trim(attempt.Name, 40), status, trim(attempt.Message, 48)})
	}
	doc.table([]string{
		i18n.T(lang, "report.thermal.col.source", nil),
		i18n.T(lang, "report.thermal.col.result", nil),
		i18n.T(lang, "report.thermal.col.detail", nil),
	}, rows, []float64{34, 18, 48})
}

func writeNetwork(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.network.heading", nil))
	network := data.Network

	doc.kv(i18n.T(lang, "report.network.kv.activeAdapter", nil), network.ActiveAdapter)
	doc.kv(i18n.T(lang, "report.network.kv.download", nil),
		i18n.Fixed(network.DownloadBps/(1024*1024), 2)+" MB/s")
	doc.kv(i18n.T(lang, "report.network.kv.upload", nil),
		i18n.Fixed(network.UploadBps/(1024*1024), 2)+" MB/s")
	doc.kv(i18n.T(lang, "report.network.kv.receivedSinceBoot", nil),
		i18n.Fixed(float64(network.TotalRecv)/(1024*1024), 1)+" MB")
	doc.kv(i18n.T(lang, "report.network.kv.sentSinceBoot", nil),
		i18n.Fixed(float64(network.TotalSent)/(1024*1024), 1)+" MB")
	if network.LatencyMs != nil {
		source := network.LatencySource
		if source == "" {
			source = i18n.T(lang, "report.network.latencySourceFallback", nil)
		}
		// "Gateway <address>" is half our word, half data: translate the word
		// and keep the address exactly as the network stack reported it.
		if address, found := strings.CutPrefix(source, "Gateway "); found {
			source = i18n.T(lang, "report.network.gatewaySource", i18n.Args("address", address))
		}
		doc.kv(i18n.T(lang, "report.network.kv.latency", nil),
			i18n.T(lang, "report.network.latencyVia", i18n.Args(
				"ms", i18n.Fixed(*network.LatencyMs, 0),
				"source", source)))
	} else {
		doc.kv(i18n.T(lang, "report.network.kv.latency", nil),
			i18n.T(lang, "report.network.kv.notMeasured", nil))
	}
	doc.kv(i18n.T(lang, "report.network.kv.tcpEndpoints", nil),
		i18n.T(lang, "report.network.tcpEndpoints", i18n.Args(
			"total", network.ConnectionCount,
			"established", network.Established,
			"listening", network.Listening)))

	doc.y -= 2
	doc.paragraph(network.PerProcessNote, 7.5, 0.5)

	if len(network.Apps) > 0 {
		doc.subheading(i18n.T(lang, "report.network.socketsHeading", nil))
		rows := make([][]string, 0, len(network.Apps))
		for index, app := range network.Apps {
			if index >= 12 {
				break
			}
			rows = append(rows, []string{
				trim(app.Name, 30),
				i18n.Num(int(app.PID)),
				i18n.Num(app.Conns),
				i18n.Fixed(app.Share, 0) + "%",
			})
		}
		doc.table([]string{
			i18n.T(lang, "report.network.col.process", nil),
			i18n.T(lang, "report.network.col.pid", nil),
			i18n.T(lang, "report.network.col.sockets", nil),
			i18n.T(lang, "report.network.col.estimatedShare", nil),
		}, rows, []float64{40, 14, 16, 30})
	}

	if len(network.Connections) > 0 {
		doc.subheading(i18n.T(lang, "report.network.connectionsHeading", nil))
		rows := make([][]string, 0, 12)
		shown := 0
		for _, entry := range network.Connections {
			if entry.State != "Established" || shown >= 12 {
				continue
			}
			rows = append(rows, []string{
				trim(entry.ProcessName, 24),
				trim(entry.LocalAddr, 18) + ":" + i18n.Num(int(entry.LocalPort)),
				trim(entry.RemoteAddr, 18) + ":" + i18n.Num(int(entry.RemotePort)),
			})
			shown++
		}
		doc.table([]string{
			i18n.T(lang, "report.network.col.process", nil),
			i18n.T(lang, "report.network.col.local", nil),
			i18n.T(lang, "report.network.col.remote", nil),
		}, rows, []float64{30, 35, 35})
	}
}

func writeTimeline(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.timeline.heading", nil))

	if len(data.Timeline) == 0 {
		doc.paragraph(i18n.T(lang, "report.timeline.empty", nil), 8.5, 0.4)
		return
	}

	points := data.Timeline
	doc.paragraph(i18n.T(lang, "report.timeline.coverage", i18n.Args(
		"samples", len(points),
		"from", reportShortDate(lang, time.Unix(points[0].At, 0)),
		"to", reportShortDate(lang, time.Unix(points[len(points)-1].At, 0)))), 8, 0.45)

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
		build(i18n.T(lang, "report.timeline.metric.cpu", nil), "%",
			func(p types.TimelinePoint) (float64, bool) { return p.CPU, true }),
		build(i18n.T(lang, "report.timeline.metric.memory", nil), "%",
			func(p types.TimelinePoint) (float64, bool) { return p.Memory, true }),
		build(i18n.T(lang, "report.timeline.metric.diskBusy", nil), "%",
			func(p types.TimelinePoint) (float64, bool) { return p.Disk, true }),
		build(i18n.T(lang, "report.timeline.metric.network", nil), "MB/s",
			func(p types.TimelinePoint) (float64, bool) { return p.Network, true }),
		build(i18n.T(lang, "report.timeline.metric.cpuTemperature", nil), "°C",
			func(p types.TimelinePoint) (float64, bool) {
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
			i18n.Fixed(item.min, 1) + " " + item.unit,
			i18n.Fixed(item.avg, 1) + " " + item.unit,
			i18n.Fixed(item.max, 1) + " " + item.unit,
		})
	}
	doc.table([]string{
		i18n.T(lang, "report.timeline.col.metric", nil),
		i18n.T(lang, "report.timeline.col.minimum", nil),
		i18n.T(lang, "report.timeline.col.average", nil),
		i18n.T(lang, "report.timeline.col.maximum", nil),
	}, rows, []float64{34, 22, 22, 22})
}

func writeApps(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.apps.heading", nil))

	if len(data.Apps) == 0 {
		doc.paragraph(i18n.T(lang, "report.apps.empty", nil), 8.5, 0.4)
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
			i18n.Label(lang, "category", app.Category),
			i18n.Fixed(app.CPUAvg, 0) + "%",
			i18n.Fixed(app.CPUPeak, 0) + "%",
			i18n.Fixed(app.MemAvg, 0) + " MB",
			i18n.Fixed(app.MemPeak, 0) + " MB",
			i18n.Label(lang, "trend", app.Trend),
		})
	}
	doc.table([]string{
		i18n.T(lang, "report.apps.col.application", nil),
		i18n.T(lang, "report.apps.col.role", nil),
		i18n.T(lang, "report.apps.col.cpuAvg", nil),
		i18n.T(lang, "report.apps.col.cpuPeak", nil),
		i18n.T(lang, "report.apps.col.memAvg", nil),
		i18n.T(lang, "report.apps.col.memPeak", nil),
		i18n.T(lang, "report.apps.col.trend", nil),
	}, rows, []float64{28, 16, 11, 12, 11, 12, 10})

	if len(data.Leaks.Suspects) > 0 {
		doc.subheading(i18n.T(lang, "report.apps.leakHeading", nil))
		for _, suspect := range data.Leaks.Suspects {
			if suspect.Confidence == "low" {
				continue
			}
			doc.text(i18n.T(lang, "report.apps.leakLine", i18n.Args(
				"name", suspect.Name,
				"mb", i18n.Fixed(suspect.GrowthMB, 0),
				"minutes", i18n.Fixed(suspect.DurationMin, 0),
				"confidence", i18n.Label(lang, "confidence", suspect.Confidence))),
				8, false, 0.25, 0)
			for _, evidence := range suspect.Evidence {
				for _, line := range wrap("- "+evidence, 7.5, contentWidth-10) {
					doc.text(line, 7.5, false, 0.45, 8)
				}
			}
			doc.y -= 2
		}
	} else {
		doc.paragraph(i18n.T(lang, "report.apps.noLeak", nil), 8, 0.45)
	}
}

func writeHardware(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.hardware.heading", nil))

	system := data.Overview.System
	doc.kv(i18n.T(lang, "report.hardware.kv.hostname", nil), system.Hostname)
	doc.kv(i18n.T(lang, "report.hardware.kv.operatingSystem", nil), system.OSName)
	doc.kv(i18n.T(lang, "report.hardware.kv.version", nil), system.OSVersion)
	doc.kv(i18n.T(lang, "report.hardware.kv.build", nil), system.OSBuild)
	doc.kv(i18n.T(lang, "report.hardware.kv.architecture", nil), system.Architecture)
	doc.kv(i18n.T(lang, "report.hardware.kv.manufacturer", nil), system.Manufacturer)
	doc.kv(i18n.T(lang, "report.hardware.kv.model", nil), system.Model)
	doc.kv(i18n.T(lang, "report.hardware.kv.motherboard", nil), system.Motherboard)
	bios := i18n.T(lang, "report.hardware.kv.bios", nil)
	switch {
	case system.BIOS != "" && system.BIOSDate != "":
		doc.kv(bios, system.BIOS+" ("+system.BIOSDate+")")
	case system.BIOS != "":
		doc.kv(bios, system.BIOS)
	default:
		doc.kv(bios, "")
	}
	doc.kv(i18n.T(lang, "report.hardware.kv.secureBoot", nil), data.Hardware.SecureBoot)
	doc.kv(i18n.T(lang, "report.hardware.kv.virtualisation", nil), data.Hardware.Hypervisor)
	doc.kv(i18n.T(lang, "report.hardware.kv.uptime", nil), formatUptime(lang, system.UptimeSec))

	cpu := data.Overview.CPU
	doc.y -= 2
	doc.subheading(i18n.T(lang, "report.hardware.subheading.processor", nil))
	doc.kv(i18n.T(lang, "report.hardware.kv.model", nil), cpu.Model)
	doc.kv(i18n.T(lang, "report.hardware.kv.vendor", nil), cpu.Vendor)
	doc.kv(i18n.T(lang, "report.hardware.kv.coresThreads", nil),
		i18n.Num(cpu.Cores)+" / "+i18n.Num(cpu.Threads))
	doc.kv(i18n.T(lang, "report.hardware.kv.baseClock", nil),
		i18n.Fixed(cpu.BaseMHz, 0)+" MHz")
	doc.kv(i18n.T(lang, "report.hardware.kv.currentClock", nil),
		i18n.Fixed(cpu.CurrentMHz, 0)+" MHz")
	doc.kv(i18n.T(lang, "report.hardware.kv.cache", nil),
		i18n.Num(cpu.L2KB)+" KB / "+i18n.Num(cpu.L3KB)+" KB")
	doc.kv(i18n.T(lang, "report.hardware.kv.socket", nil), cpu.Socket)

	memory := data.Overview.Memory
	doc.y -= 2
	doc.subheading(i18n.T(lang, "report.hardware.subheading.memory", nil))
	doc.kv(i18n.T(lang, "report.hardware.kv.installed", nil),
		i18n.Fixed(float64(memory.Total)/(1024*1024*1024), 1)+" GB")
	doc.kv(i18n.T(lang, "report.hardware.kv.inUse", nil),
		i18n.Fixed(float64(memory.Used)/(1024*1024*1024), 1)+" GB ("+
			i18n.Fixed(memory.UsedPercent, 1)+"%)")

	// Type and slot count come from SMBIOS, which laptops often leave blank.
	// Printing "0 MT/s" would read as a measured zero rather than a gap.
	if memory.MemoryType != "" && memory.SpeedMTs > 0 {
		doc.kv(i18n.T(lang, "report.hardware.kv.typeSpeed", nil),
			memory.MemoryType+" / "+i18n.Num(memory.SpeedMTs)+" MT/s")
	} else if memory.SpeedMTs > 0 {
		doc.kv(i18n.T(lang, "report.hardware.kv.speed", nil),
			i18n.Num(memory.SpeedMTs)+" MT/s")
	} else {
		doc.kv(i18n.T(lang, "report.hardware.kv.typeSpeed", nil), "")
	}

	if memory.SlotsTotal > 0 {
		doc.kv(i18n.T(lang, "report.hardware.kv.slotsUsed", nil),
			i18n.T(lang, "report.hardware.memory.slotsUsed", i18n.Args(
				"used", memory.SlotsUsed,
				"total", memory.SlotsTotal)))
	} else {
		doc.kv(i18n.T(lang, "report.hardware.kv.slotsUsed", nil), "")
	}

	for _, module := range memory.Modules {
		doc.kv("  "+module.Slot,
			i18n.Fixed(module.CapacityGB, 0)+" GB "+module.Manufacturer+" "+module.PartNumber)
	}

	doc.y -= 2
	doc.subheading(i18n.T(lang, "report.hardware.subheading.storage", nil))
	rows := make([][]string, 0, len(data.Overview.Storage.Drives))
	for _, drive := range data.Overview.Storage.Drives {
		rows = append(rows, []string{
			drive.Mount,
			trim(drive.Name, 22),
			i18n.Fixed(drive.Total, 1) + " GB",
			i18n.Fixed(drive.Used, 1) + " GB",
			i18n.Fixed(drive.Used/drive.Total*100, 0) + "%",
			drive.Type,
			i18n.Label(lang, "health", drive.Health),
		})
	}
	doc.table([]string{
		i18n.T(lang, "report.hardware.col.volume", nil),
		i18n.T(lang, "report.hardware.col.label", nil),
		i18n.T(lang, "report.hardware.col.total", nil),
		i18n.T(lang, "report.hardware.col.used", nil),
		i18n.T(lang, "report.hardware.col.full", nil),
		i18n.T(lang, "report.hardware.col.type", nil),
		i18n.T(lang, "report.hardware.col.health", nil),
	}, rows, []float64{10, 28, 13, 13, 9, 15, 12})

	if len(system.GPU) > 0 {
		doc.y -= 2
		doc.subheading(i18n.T(lang, "report.hardware.subheading.graphics", nil))
		for _, gpu := range system.GPU {
			doc.kv(i18n.T(lang, "report.hardware.kv.adapter", nil), gpu)
		}
	}
}

func writeProvenance(doc *pdf, data Data, lang i18n.Lang) {
	doc.heading(i18n.T(lang, "report.provenance.heading", nil))

	doc.paragraph(i18n.T(lang, "report.provenance.note", nil), 8.5, 0.35)

	doc.y -= 2
	doc.kv(i18n.T(lang, "report.provenance.kv.primarySources", nil),
		i18n.T(lang, "report.provenance.primarySourcesValue", nil))
	doc.kv(i18n.T(lang, "report.provenance.kv.historyDatabase", nil), data.StorePath)
	doc.kv(i18n.T(lang, "report.provenance.kv.databaseSize", nil), formatBytes(lang, data.StoreSize))
	doc.kv(i18n.T(lang, "report.provenance.kv.storedSamples", nil), i18n.Int64(data.SampleCount))
	doc.kv(i18n.T(lang, "report.provenance.kv.reportGenerated", nil),
		reportDateTime(lang, data.Generated))

	if len(data.Overview.Errors) > 0 {
		doc.y -= 2
		doc.subheading(i18n.T(lang, "report.provenance.problemSourcesHeading", nil))
		for _, message := range data.Overview.Errors {
			doc.bullet(message)
		}
	}

	doc.y -= 6
	doc.rule(0.5, 0.7)
	doc.text(i18n.T(lang, "report.provenance.footer", nil), 8, false, 0.5, 0)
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

func formatUptime(lang i18n.Lang, seconds uint64) string {
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60

	switch {
	case days > 0:
		return i18n.T(lang, "report.uptime.daysHoursMinutes", i18n.Args(
			"days", i18n.Fixed(float64(days), 0),
			"hours", i18n.Fixed(float64(hours), 0),
			"minutes", i18n.Fixed(float64(minutes), 0)))
	case hours > 0:
		return i18n.T(lang, "report.uptime.hoursMinutes", i18n.Args(
			"hours", i18n.Fixed(float64(hours), 0),
			"minutes", i18n.Fixed(float64(minutes), 0)))
	default:
		return i18n.T(lang, "report.uptime.minutes", i18n.Args(
			"minutes", i18n.Fixed(float64(minutes), 0)))
	}
}

func formatBytes(lang i18n.Lang, bytes int64) string {
	switch {
	case bytes >= 1024*1024*1024:
		return i18n.Fixed(float64(bytes)/(1024*1024*1024), 2) + " GB"
	case bytes >= 1024*1024:
		return i18n.Fixed(float64(bytes)/(1024*1024), 1) + " MB"
	case bytes >= 1024:
		return i18n.Fixed(float64(bytes)/1024, 1) + " KB"
	default:
		return i18n.T(lang, "report.bytes", i18n.Args("bytes", i18n.Int64(bytes)))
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
