package monitor

import (
	"fmt"
	"sort"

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
func ScoreHealth(input Input, history []types.HealthPoint) types.HealthReport {
	report := types.HealthReport{
		At:         input.At.Unix(),
		Categories: []types.HealthCategory{},
		History:    history,
	}

	cpuCategory := healthCPU(input)
	memoryCategory := healthMemory(input)
	storageCategory := healthStorage(input)
	thermalCategory := healthThermal(input)
	stabilityCategory := healthStability(input)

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
		report.GradeNote = "No measurements were available to score."
		report.Confidence = "none"
		return report
	}

	score := weighted / totalWeight
	report.Score = int(clamp(float64(int(score+0.5)), 0, 100))
	report.Grade, report.GradeNote = gradeFor(report.Score)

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
		report.TopIssues = append(report.TopIssues, fmt.Sprintf("%s: %s", item.category, item.factor))
	}

	if len(report.TopIssues) == 0 {
		report.TopIssues = []string{"No deductions: every measured category scored full marks."}
	}

	report.Advice = healthAdvice(report.Categories)
	return report
}

func gradeFor(score int) (string, string) {
	switch {
	case score >= 90:
		return "Excellent", "The system is healthy. Every measured category is near its best."
	case score >= 75:
		return "Good", "The system is in good shape with a few minor deductions."
	case score >= 60:
		return "Fair", "Several categories are under pressure. The advice below addresses them."
	case score >= 40:
		return "Poor", "Multiple categories are constrained. Performance is affected now."
	default:
		return "Critical", "The system is under severe pressure. Address the top issues first."
	}
}

func healthCPU(input Input) types.HealthCategory {
	cpu := input.Overview.CPU
	average, samples := averageCPU(input.History)

	category := types.HealthCategory{
		Key:       "cpu",
		Label:     "Processor",
		Weight:    weightHealthCPU,
		Available: samples > 0,
	}

	if samples == 0 {
		category.Detail = "No samples collected yet."
		return category
	}

	// Utilisation costs little until it is sustained; a queue is the real
	// symptom of CPU starvation.
	score := 100.0
	if average > 70 {
		score -= (average - 70) / 30 * 45
		category.Factors = append(category.Factors,
			fmt.Sprintf("Average utilisation %.0f%%", average))
	}

	queuePerCore := 0.0
	if cpu.Threads > 0 {
		queuePerCore = cpu.QueueLength / float64(cpu.Threads)
	}
	if queuePerCore > 0.5 {
		score -= clamp(queuePerCore*30, 0, 30)
		category.Factors = append(category.Factors,
			fmt.Sprintf("%.1f threads waiting per logical processor", queuePerCore))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = fmt.Sprintf("Averaged %.0f%% utilisation over %d samples with %.1f queued threads.",
		average, samples, cpu.QueueLength)
	return category
}

func healthMemory(input Input) types.HealthCategory {
	memory := input.Overview.Memory
	average, samples := averageMemory(input.History)

	category := types.HealthCategory{
		Key:       "memory",
		Label:     "Memory",
		Weight:    weightHealthMemory,
		Available: samples > 0 && memory.Total > 0,
	}

	if !category.Available {
		category.Detail = "No memory samples yet."
		return category
	}

	score := 100.0
	if average > 75 {
		score -= (average - 75) / 25 * 55
		category.Factors = append(category.Factors,
			fmt.Sprintf("Average memory use %.0f%%", average))
	}

	if memory.CommitLimit > 0 {
		commitRatio := float64(memory.Committed) / float64(memory.CommitLimit) * 100
		if commitRatio > 85 {
			score -= (commitRatio - 85) / 15 * 25
			category.Factors = append(category.Factors,
				fmt.Sprintf("Commit charge %.0f%% of the limit", commitRatio))
		}
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = fmt.Sprintf("%.1f GB of %.1f GB in use, averaged %.0f%%.",
		toGB(memory.Used), toGB(memory.Total), average)
	return category
}

func healthStorage(input Input) types.HealthCategory {
	storage := input.Overview.Storage

	category := types.HealthCategory{
		Key:    "storage",
		Label:  "Storage",
		Weight: weightHealthStorage,
	}

	if len(storage.Drives) == 0 {
		category.Detail = "No volumes reported."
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
				fmt.Sprintf("%s is %.0f%% full", drive.Mount, usedPercent))
		}

		health := drive.Health
		if health != "" && health != "Healthy" && health != "Unknown" {
			score -= 45 * penaltyScale
			category.Factors = append(category.Factors,
				fmt.Sprintf("%s reports %s health", drive.Mount, health))
		}
	}

	averageDiskBusy, diskSamples := averageDisk(input.History)
	if diskSamples > 0 && averageDiskBusy > 60 {
		score -= (averageDiskBusy - 60) / 40 * 20
		category.Factors = append(category.Factors,
			fmt.Sprintf("Disk busy %.0f%% of the time", averageDiskBusy))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = fmt.Sprintf("%d volume(s), %.0f%% used overall.",
		len(storage.Drives), storage.UsedPercent)
	return category
}

func healthThermal(input Input) types.HealthCategory {
	thermal := input.Thermal

	category := types.HealthCategory{
		Key:    "thermal",
		Label:  "Thermal",
		Weight: weightHealthThermal,
	}

	// No sensor means no score, not a zero. This is the category most likely to
	// be unavailable, and faking it would make every desktop look broken.
	if thermal.CPUTemp == nil && thermal.PeakTemp == nil {
		category.Detail = "No temperature sensor responded, so thermal health is not scored."
		category.Factors = []string{"Thermal state unavailable on this device"}
		return category
	}

	category.Available = true
	temp := derefOr(thermal.PeakTemp, derefOr(thermal.CPUTemp, 0))

	score := 100.0
	switch {
	case temp >= 95:
		score = 15
		category.Factors = append(category.Factors, fmt.Sprintf("Temperature %.0f°C is critical", temp))
	case temp >= 88:
		score = 55 - (temp-88)/7*25
		category.Factors = append(category.Factors, fmt.Sprintf("Temperature %.0f°C is high", temp))
	case temp >= 80:
		score = 80 - (temp-80)/8*25
		category.Factors = append(category.Factors, fmt.Sprintf("Temperature %.0f°C is warm", temp))
	}

	if thermal.Throttling {
		score -= 25
		category.Factors = append(category.Factors, "The processor is throttling")
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = fmt.Sprintf("%.0f°C measured, pressure %s.", temp, thermal.Pressure)
	return category
}

func healthStability(input Input) types.HealthCategory {
	category := types.HealthCategory{
		Key:    "stability",
		Label:  "Stability",
		Weight: weightHealthStability,
	}

	processes := len(input.Processes)
	if processes == 0 {
		category.Detail = "No process data."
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
			fmt.Sprintf("%d process(es) show steady memory growth", highConfidenceLeaks))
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
			fmt.Sprintf("%d process(es) hold an extreme number of handles", runawayHandles))
	}

	// Long uptime is a mild deduction: it is a maintenance signal, not a fault.
	uptimeDays := float64(input.Overview.System.UptimeSec) / 86400
	if uptimeDays > 14 {
		penalty := clamp((uptimeDays-14)/30*10, 0, 10)
		score -= penalty
		category.Factors = append(category.Factors,
			fmt.Sprintf("Uptime of %.0f days without a restart", uptimeDays))
	}

	// Collector errors mean part of the picture is missing, which is a real
	// stability concern for the tool even if not for the machine.
	if len(input.Overview.Errors) > 0 {
		score -= clamp(float64(len(input.Overview.Errors))*3, 0, 12)
		category.Factors = append(category.Factors,
			fmt.Sprintf("%d data source(s) unavailable", len(input.Overview.Errors)))
	}

	category.Score = int(clamp(score, 0, 100))
	category.Detail = fmt.Sprintf("%d processes running, no crash history available.", processes)
	return category
}

func healthAdvice(categories []types.HealthCategory) []string {
	var advice []string

	for _, category := range categories {
		if !category.Available || category.Score >= 80 {
			continue
		}

		switch category.Key {
		case "cpu":
			advice = append(advice,
				"Sort the Process Manager by CPU and close the top consumer if it is not needed.")
		case "memory":
			advice = append(advice,
				"Close the largest applications; if memory is always this full, add RAM.")
		case "storage":
			advice = append(advice,
				"Free space on the fullest drive — aim for 10-15% free on the system volume.")
		case "thermal":
			advice = append(advice,
				"Clear the vents and confirm the fans spin. Sustained heat costs clock speed.")
		case "stability":
			advice = append(advice,
				"Restart the machine and any application flagged for steady memory growth.")
		}
	}

	if len(advice) == 0 {
		advice = append(advice, "No action needed: every measured category scored 80 or above.")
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
