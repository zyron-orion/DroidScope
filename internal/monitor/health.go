package monitor

import (
	"sort"

	"droidscope/internal/i18n"
	"droidscope/internal/types"
)

// Category weights. They sum to 1.0 so a fully measured machine gets an
// explainable score; when a category has no data its weight is redistributed
// over the categories that do, rather than being scored as zero.
const (
	weightHealthCPU       = 0.24
	weightHealthMemory    = 0.26
	weightHealthStorage   = 0.20
	weightHealthThermal   = 0.16
	weightHealthStability = 0.14
)

// ScoreHealth produces a 0-100 health score with a per-category breakdown.
//
// Every point of the score comes from a measurement, and every deduction is
// listed as a factor. A category with no usable data is marked unavailable and
// its weight moves to the others, so a machine without a temperature sensor is
// not punished for it.
//
// This is the English entry point. The interface calls ScoreHealthLang with the
// language the user chose; staying English by default keeps the stored report
// and the PDF independent of an interface setting.
func ScoreHealth(input Input, history []types.HealthPoint) types.HealthReport {
	return ScoreHealthLang(input, history, i18n.EN)
}

// ScoreHealthLang scores the machine and writes the explanation in lang. The
// numbers, weights and grade cutoffs are identical in every language; only the
// sentences around them are looked up in the catalog.
func ScoreHealthLang(input Input, history []types.HealthPoint, lang i18n.Lang) types.HealthReport {
	report := types.HealthReport{
		At:         input.At.Unix(),
		Categories: []types.HealthCategory{},
		History:    history,
	}

	cpuCategory := healthCPU(input, lang)
	memoryCategory := healthMemory(input, lang)
	storageCategory := healthStorage(input, lang)
	thermalCategory := healthThermal(input, lang)
	stabilityCategory := healthStability(input, lang)

	report.Categories = []types.HealthCategory{
		cpuCategory, memoryCategory, storageCategory, thermalCategory, stabilityCategory,
	}

	// Weighted average over the categories that actually have data.
	totalWeight := 0.0
	weighted := 0.0
	available := 0

	for _, category := range report.Categories {
		if !category.Available {
			continue
		}
		available++
		totalWeight += category.Weight
		weighted += float64(category.Score) * category.Weight
	}

	report.Available = available
	report.Total = len(report.Categories)

	if totalWeight == 0 {
		report.Score = 0
		report.Grade = "Unavailable"
		report.GradeNote = i18n.T(lang, "health.grade.unavailable", nil)
		report.Confidence = "none"
		return report
	}

	score := weighted / totalWeight
	report.Score = int(clamp(float64(int(score+0.5)), 0, 100))
	grade, noteKey := gradeFor(report.Score)
	report.Grade = grade
	report.GradeNote = i18n.T(lang, noteKey, nil)

	// Confidence reflects how much of the picture was measurable.
	coverage := float64(available) / float64(len(report.Categories))
	switch {
	case coverage >= 0.9:
		report.Confidence = "high"
	case coverage >= 0.6:
		report.Confidence = "medium"
	default:
		report.Confidence = "low"
	}

	// Collect the deductions, worst first, as the explanation.
	type deduction struct {
		category string
		factor   string
		loss     int
	}
	var deductions []deduction

	for _, category := range report.Categories {
		if !category.Available {
			continue
		}
		loss := 100 - category.Score
		for _, factor := range category.Factors {
			deductions = append(deductions, deduction{category.Label, factor, loss})
		}
	}

	sort.SliceStable(deductions, func(i, j int) bool {
		return deductions[i].loss > deductions[j].loss
	})

	for index, item := range deductions {
		if index >= 6 {
			break
		}
		report.TopIssues = append(report.TopIssues, i18n.T(lang, "health.issue.withCategory",
			i18n.Args("category", item.category, "factor", item.factor)))
	}

	if len(report.TopIssues) == 0 {
		report.TopIssues = []string{i18n.T(lang, "health.issue.none", nil)}
	}

	report.Advice = healthAdvice(report.Categories, lang)
	return report
}

// gradeFor returns the grade identifier for a score together with the catalog
// key of the note that explains it. The two stay in the same switch because a
// cutoff and its explanation are one decision; the interface translates the
// grade identifier itself.
func gradeFor(score int) (string, string) {
	switch {
	case score >= 90:
		return "Excellent", "health.grade.excellent"
	case score >= 75:
		return "Good", "health.grade.good"
	case score >= 60:
		return "Fair", "health.grade.fair"
	case score >= 40:
		return "Poor", "health.grade.poor"
	default:
		return "Critical", "health.grade.critical"
	}
}

func healthCPU(input Input, lang i18n.Lang) types.HealthCategory {
	cpu := input.Overview.CPU
	average, samples := averageCPU(input.History)

	category := types.HealthCategory{
		Key:       "cpu",
		Label:     i18n.T(lang, "health.cpu.label", nil),
		Weight:    weightHealthCPU,
		Available: samples > 0,
	}

	if samples == 0 {
		category.Detail = i18n.T(lang, "health.cpu.detailNoSamples", nil)
		return category
	}

	// Utilisation costs little until it is sustained; a queue is the real
	// symptom of CPU starvation.
	score := 100.0
	if average > 70 {
		score -= (average - 70) / 30 * 45
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.cpu.factor1",
				i18n.Args("pct", i18n.Fixed(average, 0))))
	}

	queuePerCore := 0.0
	if cpu.Threads > 0 {
		queuePerCore = cpu.QueueLength / float64(cpu.Threads)
	}
	if queuePerCore > 0.5 {
		score -= clamp(queuePerCore*30, 0, 30)
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.cpu.factor2",
				i18n.Args("threads", i18n.Fixed(queuePerCore, 1))))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = i18n.T(lang, "health.cpu.detail", i18n.Args(
		"pct", i18n.Fixed(average, 0), "n", samples, "queued", i18n.Fixed(cpu.QueueLength, 1)))
	return category
}

func healthMemory(input Input, lang i18n.Lang) types.HealthCategory {
	memory := input.Overview.Memory
	average, samples := averageMemory(input.History)

	category := types.HealthCategory{
		Key:       "memory",
		Label:     i18n.T(lang, "health.memory.label", nil),
		Weight:    weightHealthMemory,
		Available: samples > 0 && memory.Total > 0,
	}

	if !category.Available {
		category.Detail = i18n.T(lang, "health.memory.detailNoSamples", nil)
		return category
	}

	score := 100.0
	if average > 75 {
		score -= (average - 75) / 25 * 55
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.memory.factor1",
				i18n.Args("pct", i18n.Fixed(average, 0))))
	}

	if memory.CommitLimit > 0 {
		commitRatio := float64(memory.Committed) / float64(memory.CommitLimit) * 100
		if commitRatio > 85 {
			score -= (commitRatio - 85) / 15 * 25
			category.Factors = append(category.Factors,
				i18n.T(lang, "health.memory.factor2",
					i18n.Args("pct", i18n.Fixed(commitRatio, 0))))
		}
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = i18n.T(lang, "health.memory.detail", i18n.Args(
		"used", i18n.Fixed(toGB(memory.Used), 1),
		"total", i18n.Fixed(toGB(memory.Total), 1),
		"pct", i18n.Fixed(average, 0)))
	return category
}

func healthStorage(input Input, lang i18n.Lang) types.HealthCategory {
	storage := input.Overview.Storage

	category := types.HealthCategory{
		Key:    "storage",
		Label:  i18n.T(lang, "health.storage.label", nil),
		Weight: weightHealthStorage,
	}

	if len(storage.Drives) == 0 {
		category.Detail = i18n.T(lang, "health.storage.detailNoVolumes", nil)
		return category
	}
	category.Available = true

	score := 100.0

	for _, drive := range storage.Drives {
		if drive.Total <= 0 {
			continue
		}
		usedPercent := drive.Used / drive.Total * 100

		// Free space matters most on the system drive, where the page file and
		// updates live.
		penaltyScale := 0.6
		if drive.IsSystem {
			penaltyScale = 1.0
		}
		if usedPercent > 85 {
			penalty := (usedPercent - 85) / 15 * 40 * penaltyScale
			score -= penalty
			category.Factors = append(category.Factors,
				i18n.T(lang, "health.storage.factor1", i18n.Args(
					"mount", drive.Mount, "pct", i18n.Fixed(usedPercent, 0))))
		}

		health := drive.Health
		if health != "" && health != "Healthy" && health != "Unknown" {
			score -= 45 * penaltyScale
			category.Factors = append(category.Factors,
				i18n.T(lang, "health.storage.factor2", i18n.Args(
					"mount", drive.Mount, "health", health)))
		}
	}

	averageDiskBusy, diskSamples := averageDisk(input.History)
	if diskSamples > 0 && averageDiskBusy > 60 {
		score -= (averageDiskBusy - 60) / 40 * 20
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.storage.factor3",
				i18n.Args("pct", i18n.Fixed(averageDiskBusy, 0))))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = i18n.T(lang, "health.storage.detail", i18n.Args(
		"n", len(storage.Drives), "pct", i18n.Fixed(storage.UsedPercent, 0)))
	return category
}

func healthThermal(input Input, lang i18n.Lang) types.HealthCategory {
	thermal := input.Thermal

	category := types.HealthCategory{
		Key:    "thermal",
		Label:  i18n.T(lang, "health.thermal.label", nil),
		Weight: weightHealthThermal,
	}

	// No sensor means no score, not a zero. This is the category most likely to
	// be unavailable, and faking it would make every desktop look broken.
	if thermal.CPUTemp == nil && thermal.PeakTemp == nil {
		category.Detail = i18n.T(lang, "health.thermal.detailNoSensor", nil)
		category.Factors = []string{i18n.T(lang, "health.thermal.factorNoSensor", nil)}
		return category
	}

	category.Available = true
	temp := derefOr(thermal.PeakTemp, derefOr(thermal.CPUTemp, 0))

	score := 100.0
	switch {
	case temp >= 95:
		score = 15
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.thermal.factor1",
				i18n.Args("temp", i18n.Fixed(temp, 0))))
	case temp >= 88:
		score = 55 - (temp-88)/7*25
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.thermal.factor2",
				i18n.Args("temp", i18n.Fixed(temp, 0))))
	case temp >= 80:
		score = 80 - (temp-80)/8*25
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.thermal.factor3",
				i18n.Args("temp", i18n.Fixed(temp, 0))))
	}

	if thermal.Throttling {
		score -= 25
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.thermal.factor4", nil))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = i18n.T(lang, "health.thermal.detail", i18n.Args(
		"temp", i18n.Fixed(temp, 0), "pressure", thermal.Pressure))
	return category
}

func healthStability(input Input, lang i18n.Lang) types.HealthCategory {
	category := types.HealthCategory{
		Key:    "stability",
		Label:  i18n.T(lang, "health.stability.label", nil),
		Weight: weightHealthStability,
	}

	processes := len(input.Processes)
	if processes == 0 {
		category.Detail = i18n.T(lang, "health.stability.detailNoProcesses", nil)
		return category
	}
	category.Available = true

	score := 100.0

	// Leaks and runaway handle counts are the stability signals available
	// without historical crash data.
	highConfidenceLeaks := 0
	for _, suspect := range input.Leaks.Suspects {
		if suspect.Confidence == "high" {
			highConfidenceLeaks++
		}
	}
	if highConfidenceLeaks > 0 {
		score -= float64(highConfidenceLeaks) * 12
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.stability.factor1",
				i18n.Args("n", highConfidenceLeaks)))
	}

	runawayHandles := 0
	for _, process := range input.Processes {
		if process.Handles >= 20000 {
			runawayHandles++
		}
	}
	if runawayHandles > 0 {
		score -= float64(runawayHandles) * 10
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.stability.factor2",
				i18n.Args("n", runawayHandles)))
	}

	// Long uptime is a mild deduction: it is a maintenance signal, not a fault.
	uptimeDays := float64(input.Overview.System.UptimeSec) / 86400
	if uptimeDays > 14 {
		penalty := clamp((uptimeDays-14)/30*10, 0, 10)
		score -= penalty
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.stability.factor3",
				i18n.Args("days", i18n.Fixed(uptimeDays, 0))))
	}

	// Collector errors mean part of the picture is missing, which is a real
	// stability concern for the tool even if not for the machine.
	if len(input.Overview.Errors) > 0 {
		score -= clamp(float64(len(input.Overview.Errors))*3, 0, 12)
		category.Factors = append(category.Factors,
			i18n.T(lang, "health.stability.factor4",
				i18n.Args("n", len(input.Overview.Errors))))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = i18n.T(lang, "health.stability.detail",
		i18n.Args("n", processes))
	return category
}

func healthAdvice(categories []types.HealthCategory, lang i18n.Lang) []string {
	var advice []string

	for _, category := range categories {
		if !category.Available || category.Score >= 80 {
			continue
		}

		switch category.Key {
		case "cpu":
			advice = append(advice, i18n.T(lang, "health.advice.cpu", nil))
		case "memory":
			advice = append(advice, i18n.T(lang, "health.advice.memory", nil))
		case "storage":
			advice = append(advice, i18n.T(lang, "health.advice.storage", nil))
		case "thermal":
			advice = append(advice, i18n.T(lang, "health.advice.thermal", nil))
		case "stability":
			advice = append(advice, i18n.T(lang, "health.advice.stability", nil))
		}
	}

	if len(advice) == 0 {
		advice = append(advice, i18n.T(lang, "health.advice.none", nil))
	}
	return advice
}

// healthHistoryPoint builds the row stored for the score chart.
func healthHistoryPoint(report types.HealthReport) types.HealthPoint {
	point := types.HealthPoint{
		At:    report.At,
		Score: report.Score,
		Grade: report.Grade,
	}
	for _, category := range report.Categories {
		switch category.Key {
		case "cpu":
			point.CPU = category.Score
		case "memory":
			point.Memory = category.Score
		case "storage":
			point.Storage = category.Score
		case "thermal":
			point.Thermal = category.Score
		case "stability":
			point.Stability = category.Score
		}
	}
	return point
}

// healthSampleTime is the cadence for storing a health point. Declared in
// sampler.go as healthInterval.
