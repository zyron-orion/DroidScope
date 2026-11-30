package i18n

// Messages produced by the system health score. Every sentence here is written
// from a measured value, so the sentence lives in Go and only the wording is
// looked up: the English text is what the interface, the API and the PDF report
// have always shown, and the Persian text is the same sentence with the same
// numbers.
//
// The grade itself ("Excellent", "Good", "Fair", "Poor", "Critical",
// "Unavailable") is not translated here. It is an identifier the interface maps
// to its own translated label; only the note that explains it is prose.
func init() {
	define("The system is healthy. Every measured category is near its best.",
		"سیستم سالم است و هر دستهٔ اندازه‌گیری‌شده نزدیک به بهترین وضعیت خود است.",
		"health.grade.excellent")

	define("The system is in good shape with a few minor deductions.",
		"سیستم در وضعیت خوبی است و تنها چند کسر امتیاز جزئی دارد.",
		"health.grade.good")

	define("Several categories are under pressure. The advice below addresses them.",
		"چند دسته زیر فشار هستند؛ توصیه‌های زیر به آن‌ها می‌پردازند.",
		"health.grade.fair")

	define("Multiple categories are constrained. Performance is affected now.",
		"چند دسته محدود شده‌اند و عملکرد همین حالا آسیب دیده است.",
		"health.grade.poor")

	define("The system is under severe pressure. Address the top issues first.",
		"سیستم زیر فشار شدیدی است؛ نخست به مهم‌ترین مشکلات بپردازید.",
		"health.grade.critical")

	define("No measurements were available to score.",
		"هیچ اندازه‌گیری‌ای برای امتیازدهی در دسترس نبود.",
		"health.grade.unavailable")

	// ─── Category labels ───────────────────────────────────────────────────
	define("Processor", "پردازنده", "health.cpu.label")
	define("Memory", "حافظه", "health.memory.label")
	define("Storage", "ذخیره‌سازی", "health.storage.label")
	define("Thermal", "حرارتی", "health.thermal.label")
	define("Stability", "پایداری", "health.stability.label")

	// ─── Processor ─────────────────────────────────────────────────────────
	define("Averaged {pct}% utilisation over {n} samples with {queued} queued threads.",
		"میانگین استفاده {pct}% در {n} نمونه، با {queued} رشته در صف.",
		"health.cpu.detail")

	define("No samples collected yet.",
		"هنوز نمونه‌ای جمع‌آوری نشده است.",
		"health.cpu.detailNoSamples")

	define("Average utilisation {pct}%",
		"میانگین استفاده {pct}%",
		"health.cpu.factor1")

	define("{threads} threads waiting per logical processor",
		"{threads} رشتهٔ منتظر به‌ازای هر پردازندهٔ منطقی",
		"health.cpu.factor2")

	// ─── Memory ────────────────────────────────────────────────────────────
	define("{used} GB of {total} GB in use, averaged {pct}%.",
		"{used} GB از {total} GB در استفاده است، با میانگین {pct}%.",
		"health.memory.detail")

	define("No memory samples yet.",
		"هنوز نمونهٔ حافظه‌ای ثبت نشده است.",
		"health.memory.detailNoSamples")

	define("Average memory use {pct}%",
		"میانگین مصرف حافظه {pct}%",
		"health.memory.factor1")

	define("Commit charge {pct}% of the limit",
		"مقدار commit {pct}% از سقف",
		"health.memory.factor2")

	// ─── Storage ───────────────────────────────────────────────────────────
	define("{n} volume(s), {pct}% used overall.",
		"{n} درایو؛ در مجموع {pct}% استفاده شده است.",
		"health.storage.detail")

	define("No volumes reported.",
		"هیچ درایوی گزارش نشد.",
		"health.storage.detailNoVolumes")

	define("{mount} is {pct}% full",
		"{mount} {pct}% پر است",
		"health.storage.factor1")

	define("{mount} reports {health} health",
		"سلامت گزارش‌شدهٔ {mount} برابر {health} است",
		"health.storage.factor2")

	define("Disk busy {pct}% of the time",
		"دیسک {pct}% از زمان را مشغول بوده است",
		"health.storage.factor3")

	// ─── Thermal ───────────────────────────────────────────────────────────
	define("{temp}°C measured, pressure {pressure}.",
		"{temp}°C اندازه‌گیری شد، فشار حرارتی {pressure}.",
		"health.thermal.detail")

	define("No temperature sensor responded, so thermal health is not scored.",
		"هیچ سنسور دمایی پاسخ نداد، بنابراین سلامت حرارتی امتیاز نمی‌گیرد.",
		"health.thermal.detailNoSensor")

	define("Temperature {temp}°C is critical",
		"دمای {temp}°C بحرانی است",
		"health.thermal.factor1")

	define("Temperature {temp}°C is high",
		"دمای {temp}°C بالاست",
		"health.thermal.factor2")

	define("Temperature {temp}°C is warm",
		"دمای {temp}°C گرم است",
		"health.thermal.factor3")

	define("The processor is throttling",
		"پردازنده در حال افت فرکانس است",
		"health.thermal.factor4")

	define("Thermal state unavailable on this device",
		"وضعیت حرارتی روی این دستگاه در دسترس نیست",
		"health.thermal.factorNoSensor")

	// ─── Stability ─────────────────────────────────────────────────────────
	define("{n} processes running, no crash history available.",
		"{n} فرایند در حال اجراست، تاریخچهٔ خرابی در دسترس نیست.",
		"health.stability.detail")

	define("No process data.",
		"دادهٔ فرایندی وجود ندارد.",
		"health.stability.detailNoProcesses")

	define("{n} process(es) show steady memory growth",
		"{n} فرایند با رشد پیوستهٔ حافظه",
		"health.stability.factor1")

	define("{n} process(es) hold an extreme number of handles",
		"{n} فرایند با تعداد بسیار زیادی هندل",
		"health.stability.factor2")

	define("Uptime of {days} days without a restart",
		"کارکرد {days} روز بدون راه‌اندازی مجدد",
		"health.stability.factor3")

	define("{n} data source(s) unavailable",
		"{n} منبع داده در دسترس نیست",
		"health.stability.factor4")

	// ─── Top issues ────────────────────────────────────────────────────────
	// Each issue is one deduction shown as "category: factor"; both halves are
	// already rendered, so the line itself is only their joining.
	define("{category}: {factor}", "{category}: {factor}", "health.issue.withCategory")

	define("No deductions: every measured category scored full marks.",
		"هیچ کسری امتیازی وجود ندارد: هر دستهٔ اندازه‌گیری‌شده نمرهٔ کامل گرفت.",
		"health.issue.none")

	// ─── Advice ────────────────────────────────────────────────────────────
	define("Sort the Process Manager by CPU and close the top consumer if it is not needed.",
		"مدیریت فرایندها را بر اساس CPU مرتب کنید و پرمصرف‌ترین مورد را اگر لازم نیست ببندید.",
		"health.advice.cpu")

	define("Close the largest applications; if memory is always this full, add RAM.",
		"بزرگ‌ترین برنامه‌ها را ببندید؛ اگر حافظه همیشه این‌قدر پر است، RAM بیشتری اضافه کنید.",
		"health.advice.memory")

	define("Free space on the fullest drive — aim for 10-15% free on the system volume.",
		"روی پرترین درایو، فضا آزاد کنید — برای درایو سیستم 10-15% فضای آزاد هدف بگیرید.",
		"health.advice.storage")

	define("Clear the vents and confirm the fans spin. Sustained heat costs clock speed.",
		"دریچه‌ها را پاک کنید و مطمئن شوید فن‌ها می‌چرخند. گرمای پایدار فرکانس را کم می‌کند.",
		"health.advice.thermal")

	define("Restart the machine and any application flagged for steady memory growth.",
		"دستگاه و هر برنامه‌ای را که رشد پیوستهٔ حافظه داشته دوباره راه‌اندازی کنید.",
		"health.advice.stability")

	define("No action needed: every measured category scored 80 or above.",
		"اقدامی لازم نیست: هر دستهٔ اندازه‌گیری‌شده امتیاز 80 یا بالاتر گرفته است.",
		"health.advice.none")
}
