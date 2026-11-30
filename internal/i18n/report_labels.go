package i18n

// The report prints a handful of values that are identifiers rather than
// sentences: a severity, a health grade, a process status, an application role.
// The engines keep those as stable English ids because the interface compares
// them; this file gives each id a display label so the Persian report does not
// mix "Good" and "عالی" in the same table.

// labelKeys maps a label family and its identifier to a message id.
var labelKeys = map[string]map[string]string{
	"severity": {
		"critical": "report.severity.critical",
		"warning":  "report.severity.warning",
		"notice":   "report.severity.notice",
		"info":     "report.severity.info",
	},
	"grade": {
		"Excellent":   "report.grade.excellent",
		"Good":        "report.grade.good",
		"Fair":        "report.grade.fair",
		"Poor":        "report.grade.poor",
		"Critical":    "report.grade.critical",
		"Unavailable": "report.grade.unavailable",
	},
	"confidence": {
		"high":   "report.confidence.high",
		"medium": "report.confidence.medium",
		"low":    "report.confidence.low",
		"none":   "report.confidence.none",
	},
	"pressure": {
		"cool":     "report.pressure.cool",
		"warm":     "report.pressure.warm",
		"hot":      "report.pressure.hot",
		"critical": "report.pressure.critical",
		"unknown":  "report.pressure.unknown",
	},
	"trend": {
		"rising":  "report.trend.rising",
		"falling": "report.trend.falling",
		"steady":  "report.trend.steady",
		"new":     "report.trend.new",
	},
	"category": {
		"Browser":       "report.category.browser",
		"Development":   "report.category.development",
		"Runtime":       "report.category.runtime",
		"Game":          "report.category.game",
		"Media":         "report.category.media",
		"Communication": "report.category.communication",
		"Security":      "report.category.security",
		"Windows":       "report.category.windows",
		"Application":   "report.category.application",
	},
	"status": {
		"Running":   "report.status.running",
		"Suspended": "report.status.suspended",
	},
	"kind": {
		"cpu":         "report.kind.cpu",
		"gpu":         "report.kind.gpu",
		"storage":     "report.kind.storage",
		"motherboard": "report.kind.motherboard",
		"fan":         "report.kind.fan",
	},
	"health": {
		"Healthy":   "report.health.healthy",
		"Warning":   "report.health.warning",
		"Unhealthy": "report.health.unhealthy",
		"Unknown":   "report.health.unknown",
	},
	"unit": {
		"% busy":    "report.unit.busy",
		"% of link": "report.unit.link",
	},
	"signal": {
		"CPU":     "report.signal.cpu",
		"Memory":  "report.signal.memory",
		"Disk":    "report.signal.disk",
		"Network": "report.signal.network",
		"GPU":     "report.signal.gpu",
	},
}

// Label returns the display form of an identifier. Unknown identifiers fall
// through unchanged, so a value this package has not seen cannot disappear.
func Label(lang Lang, family, value string) string {
	if key, ok := labelKeys[family][value]; ok {
		return T(lang, key, nil)
	}
	return value
}

func init() {
	define("Critical", "بحرانی", "report.severity.critical")
	define("Warning", "هشدار", "report.severity.warning")
	define("Notice", "توجه", "report.severity.notice")
	define("Info", "اطلاعات", "report.severity.info")

	define("Excellent", "عالی", "report.grade.excellent")
	define("Good", "خوب", "report.grade.good")
	define("Fair", "متوسط", "report.grade.fair")
	define("Poor", "ضعیف", "report.grade.poor")
	define("Critical", "بحرانی", "report.grade.critical")
	define("Unavailable", "نامشخص", "report.grade.unavailable")

	define("high", "بالا", "report.confidence.high")
	define("medium", "متوسط", "report.confidence.medium")
	define("low", "پایین", "report.confidence.low")
	define("none", "هیچ", "report.confidence.none")

	define("cool", "خنک", "report.pressure.cool")
	define("warm", "گرم", "report.pressure.warm")
	define("hot", "داغ", "report.pressure.hot")
	define("critical", "بحرانی", "report.pressure.critical")
	define("unknown", "نامشخص", "report.pressure.unknown")

	define("rising", "صعودی", "report.trend.rising")
	define("falling", "نزولی", "report.trend.falling")
	define("steady", "پایدار", "report.trend.steady")
	define("new", "جدید", "report.trend.new")

	define("Browser", "مرورگر", "report.category.browser")
	define("Development", "توسعه", "report.category.development")
	define("Runtime", "زمان اجرا", "report.category.runtime")
	define("Game", "بازی", "report.category.game")
	define("Media", "رسانه", "report.category.media")
	define("Communication", "ارتباطات", "report.category.communication")
	define("Security", "امنیت", "report.category.security")
	define("Windows", "ویندوز", "report.category.windows")
	define("Application", "برنامه", "report.category.application")

	define("Running", "در حال اجرا", "report.status.running")
	define("Suspended", "متوقف", "report.status.suspended")

	define("cpu", "پردازنده", "report.kind.cpu")
	define("gpu", "گرافیک", "report.kind.gpu")
	define("storage", "ذخیره‌سازی", "report.kind.storage")
	define("motherboard", "مادربورد", "report.kind.motherboard")
	define("fan", "فن", "report.kind.fan")

	define("Healthy", "سالم", "report.health.healthy")
	define("Warning", "هشدار", "report.health.warning")
	define("Unhealthy", "ناسالم", "report.health.unhealthy")
	define("Unknown", "نامشخص", "report.health.unknown")

	define("CPU", "پردازنده", "report.signal.cpu")
	define("Memory", "حافظه", "report.signal.memory")
	define("Disk", "دیسک", "report.signal.disk")
	define("Network", "شبکه", "report.signal.network")
	define("GPU", "GPU", "report.signal.gpu")

	define("% busy", "درصد مشغول", "report.unit.busy")
	define("% of link", "درصد از لینک", "report.unit.link")
}
