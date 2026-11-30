package i18n

// Messages the PDF diagnostic report prints. Every entry is one line the
// document shows: headings, key/value labels, table headers, prose and the
// sentences built from a measured value. The English text is byte-identical to
// what report.go prints today, with the interpolated values replaced by named
// placeholders the call site fills.
//
// Units, protocol and product names (MB, MHz, MT/s, °C, TCP, ICMP, WMI, PDH,
// CPU, PID) and the data itself — application names, drive letters, sensor
// labels, severity and grade identifiers, timestamps — are not in this catalog.
func init() {
	// writeCover and the document metadata.
	define("DroidScope Diagnostic Report - {hostname}",
		"گزارش عیب‌یابی DroidScope - {hostname}",
		"report.meta.title")

	define("DroidScope", "DroidScope", "report.meta.author")

	define("System diagnostic report generated locally",
		"گزارش عیب‌یابی سیستم که به‌صورت محلی ساخته شده است",
		"report.meta.subject")

	define("DroidScope", "DroidScope", "report.cover.title")

	define("System Diagnostic Report",
		"گزارش عیب‌یابی سیستم",
		"report.cover.subtitle")

	define("Generated {date} at {time}",
		"ساخته‌شده در {date}، ساعت {time}",
		"report.cover.generated")

	define("This report was produced entirely on this machine. DroidScope makes no "+
		"network requests and uploads nothing; every value below was read from Windows "+
		"performance counters, WMI classes and the kernel process table at the time shown. "+
		"Where a sensor or data source was unavailable, the report says so rather than "+
		"supplying an estimate.",
		"این گزارش کاملاً روی همین دستگاه ساخته شده است. DroidScope هیچ درخواست شبکه‌ای نمی‌فرستد و چیزی آپلود نمی‌کند؛ هر مقدار زیر در زمان نشان‌داده‌شده از شمارنده‌های کارایی Windows، کلاس‌های WMI و جدول فرایندهای کرنل خوانده شده است. هرجا سنسور یا منبع داده‌ای در دسترس نبوده، گزارش همان را می‌گوید و به‌جای آن مقدار حدسی نمی‌آورد.",
		"report.cover.localNote")

	define("Application version", "نسخهٔ برنامه", "report.cover.kv.appVersion")
	define("Build", "ساخت", "report.cover.kv.build")
	define("Runtime", "زمان اجرا", "report.cover.kv.runtime")
	define("Elevation", "سطح دسترسی", "report.cover.kv.elevation")
	define("Session started", "آغاز نشست", "report.cover.kv.sessionStarted")

	// elevationText.
	define("Administrator", "مدیر", "report.cover.elevation.administrator")
	define("Standard user", "کاربر عادی", "report.cover.elevation.standard")

	// writeHealth.
	define("System health score",
		"امتیاز سلامت سیستم",
		"report.health.heading")

	define("{score} / 100", "{score} / 100", "report.health.score")

	define("{grade} — {note}", "{grade} — {note}", "report.health.grade")

	define("Scored from {available} of {total} categories; confidence {confidence}. "+
		"Categories without usable data are excluded and their weight is redistributed, "+
		"so a missing sensor never lowers the score.",
		"از {available} از {total} دسته امتیاز گرفته شده؛ اطمینان {confidence}. دسته‌هایی که دادهٔ قابل‌استفاده ندارند کنار گذاشته می‌شوند و وزنشان دوباره توزیع می‌شود، بنابراین نبود یک سنسور هرگز امتیاز را پایین نمی‌آورد.",
		"report.health.scoredFrom")

	define("not available", "در دسترس نیست", "report.health.categoryUnavailable")

	define("What lowered the score",
		"چه چیزی امتیاز را کاهش داد",
		"report.health.issuesHeading")

	define("Recommended actions",
		"اقدامات پیشنهادی",
		"report.health.adviceHeading")

	// writeDiagnosis.
	define("Detected issues", "مشکلات شناسایی‌شده", "report.diagnosis.heading")

	define("{checks} checks evaluated, {flagged} flagged something.",
		"{checks} بررسی انجام شد، {flagged} مورد چیزی را علامت‌گذاری کرد.",
		"report.diagnosis.checksSummary")

	define("No issues were detected on the sample used for this report.",
		"روی نمونه‌ای که مبنای این گزارش است هیچ مشکلی یافت نشد.",
		"report.diagnosis.none")

	define("[{severity}] {title}", "[{severity}] {title}", "report.diagnosis.findingTitle")

	define("Evidence:", "شواهد:", "report.diagnosis.evidenceLabel")

	define("Suggested action:", "اقدام پیشنهادی:", "report.diagnosis.adviceLabel")

	// writeBottleneck.
	define("Bottleneck analysis", "تحلیل گلوگاه", "report.bottleneck.heading")

	define("No single bottleneck",
		"هیچ گلوگاه واحدی وجود ندارد",
		"report.bottleneck.noSingle")

	define("Confidence: {confidence} · based on {seconds} seconds of samples",
		"اطمینان: {confidence} · بر پایهٔ {seconds} ثانیه نمونه",
		"report.bottleneck.confidence")

	define("Subsystem", "زیرسیستم", "report.bottleneck.col.subsystem")
	define("Measured", "اندازه‌گیری‌شده", "report.bottleneck.col.measured")
	define("Pressure", "فشار", "report.bottleneck.col.pressure")
	define("Detail", "جزئیات", "report.bottleneck.col.detail")

	define("unavailable", "در دسترس نیست", "report.bottleneck.valueUnavailable")

	define("How to improve it",
		"راه‌های بهبود آن",
		"report.bottleneck.adviceHeading")

	// writeProcesses.
	define("Top processes", "پرمصرف‌ترین فرایندها", "report.processes.heading")

	define("Process", "فرایند", "report.processes.col.process")
	define("PID", "PID", "report.processes.col.pid")
	define("CPU", "CPU", "report.processes.col.cpu")
	define("Memory", "حافظه", "report.processes.col.memory")
	define("Threads", "رشته‌ها", "report.processes.col.threads")
	define("Handles", "هندل‌ها", "report.processes.col.handles")
	define("Status", "وضعیت", "report.processes.col.status")

	define("{processes} processes were running when this report was generated.",
		"هنگام ساخت این گزارش {processes} فرایند در حال اجرا بود.",
		"report.processes.count")

	// writeThermal.
	define("Thermal state", "وضعیت حرارتی", "report.thermal.heading")

	define("No temperature sensor responded on this device. Windows exposes "+
		"temperatures through the ACPI thermal zone and vendor WMI classes; when neither "+
		"is present there is nothing to read, and DroidScope does not estimate a value.",
		"هیچ سنسور دمایی روی این دستگاه پاسخ نداد. Windows دما را از راه ناحیهٔ حرارتی ACPI و کلاس‌های WMI سازنده در دسترس می‌گذارد؛ وقتی هیچ‌یک موجود نباشد چیزی برای خواندن نیست و DroidScope مقداری را تخمین نمی‌زند.",
		"report.thermal.noSensor")

	define("Thermal pressure: {pressure}. {availability}",
		"فشار حرارتی: {pressure}. {availability}",
		"report.thermal.pressure")

	define("Sensor", "سنسور", "report.thermal.col.sensor")
	define("Kind", "نوع", "report.thermal.col.kind")
	define("Reading", "خوانش", "report.thermal.col.reading")
	define("Source", "منبع", "report.thermal.col.source")
	define("Result", "نتیجه", "report.thermal.col.result")
	// The probe table's last column. The bottleneck table has its own "Detail"
	// header and its own key, so neither section depends on the other.
	define("Detail", "جزئیات", "report.thermal.col.detail")

	define("Sensor sources probed",
		"منابع کاوش‌شدهٔ سنسور",
		"report.thermal.probedHeading")

	define("not available", "در دسترس نیست", "report.thermal.probeUnavailable")

	define("{readings} reading(s)", "{readings} خوانش", "report.thermal.probeReadings")

	// writeNetwork.
	define("Network", "شبکه", "report.network.heading")

	define("Active adapter", "آداپتور فعال", "report.network.kv.activeAdapter")
	define("Download", "دریافت", "report.network.kv.download")
	define("Upload", "ارسال", "report.network.kv.upload")
	define("Received since boot", "دریافت‌شده از زمان بوت", "report.network.kv.receivedSinceBoot")
	define("Sent since boot", "ارسال‌شده از زمان بوت", "report.network.kv.sentSinceBoot")
	define("Latency", "تأخیر", "report.network.kv.latency")
	define("TCP endpoints", "نقاط پایانی TCP", "report.network.kv.tcpEndpoints")
	define("not measured", "اندازه‌گیری نشده", "report.network.kv.notMeasured")

	define("{ms} ms via {source}",
		"{ms} ms از طریق {source}",
		"report.network.latencyVia")

	define("ICMP echo", "ICMP echo", "report.network.latencySourceFallback")

	define("Gateway {address}", "دروازه {address}", "report.network.gatewaySource")

	define("{total} ({established} established, {listening} listening)",
		"{total} ({established} برقرار، {listening} در حال شنود)",
		"report.network.tcpEndpoints")

	define("Processes holding sockets",
		"فرایندهای دارای سوکت",
		"report.network.socketsHeading")

	define("Process", "فرایند", "report.network.col.process")
	define("PID", "PID", "report.network.col.pid")
	define("Sockets", "سوکت‌ها", "report.network.col.sockets")
	define("Estimated share", "سهم تخمینی", "report.network.col.estimatedShare")

	define("Established connections",
		"اتصال‌های برقرار",
		"report.network.connectionsHeading")

	define("Local", "محلی", "report.network.col.local")
	define("Remote", "دور", "report.network.col.remote")

	// writeTimeline.
	define("Performance history", "تاریخچهٔ عملکرد", "report.timeline.heading")

	define("No stored history is available yet. DroidScope records one sample "+
		"per second into a local database and rolls it up hourly; the timeline fills "+
		"in as the application runs.",
		"هنوز تاریخچهٔ ذخیره‌شده‌ای در دسترس نیست. DroidScope هر ثانیه یک نمونه در یک دیتابیس محلی ثبت می‌کند و آن را ساعتی یک‌بار تجمیع می‌کند؛ با ادامهٔ اجرای برنامه، تاریخچه کم‌کم پر می‌شود.",
		"report.timeline.empty")

	define("{samples} stored samples cover {from} to {to}.",
		"{samples} نمونهٔ ذخیره‌شده بازهٔ {from} تا {to} را پوشش می‌دهد.",
		"report.timeline.coverage")

	define("CPU", "CPU", "report.timeline.metric.cpu")
	define("Memory", "حافظه", "report.timeline.metric.memory")
	define("Disk busy", "اشغال دیسک", "report.timeline.metric.diskBusy")
	define("Network", "شبکه", "report.timeline.metric.network")
	define("CPU temperature", "دمای CPU", "report.timeline.metric.cpuTemperature")

	define("Metric", "شاخص", "report.timeline.col.metric")
	define("Minimum", "کمینه", "report.timeline.col.minimum")
	define("Average", "میانگین", "report.timeline.col.average")
	define("Maximum", "بیشینه", "report.timeline.col.maximum")

	// writeApps.
	define("Application fingerprints",
		"اثر انگشت برنامه‌ها",
		"report.apps.heading")

	define("No application profiles have been recorded yet. DroidScope samples "+
		"the process table every two minutes to build these profiles.",
		"هنوز هیچ پروفایل برنامه‌ای ثبت نشده است. DroidScope برای ساخت این پروفایل‌ها هر دو دقیقه از جدول فرایندها نمونه می‌گیرد.",
		"report.apps.empty")

	define("Application", "برنامه", "report.apps.col.application")
	define("Role", "نقش", "report.apps.col.role")
	define("CPU avg", "میانگین CPU", "report.apps.col.cpuAvg")
	define("CPU peak", "اوج CPU", "report.apps.col.cpuPeak")
	define("Mem avg", "میانگین حافظه", "report.apps.col.memAvg")
	define("Mem peak", "اوج حافظه", "report.apps.col.memPeak")
	define("Trend", "روند", "report.apps.col.trend")

	define("Possible memory growth",
		"رشد احتمالی حافظه",
		"report.apps.leakHeading")

	define("{name}: +{mb} MB over {minutes} minutes (confidence {confidence})",
		"{name}: +{mb} MB در {minutes} دقیقه (اطمینان {confidence})",
		"report.apps.leakLine")

	define("No process showed the steady, unreleased memory growth that "+
		"indicates a leak.",
		"هیچ فرایندی آن رشد پیوسته و آزاد‌نشدهٔ حافظه را که نشانهٔ نشتی است نشان نداد.",
		"report.apps.noLeak")

	// writeHardware.
	define("Hardware and operating system",
		"سخت‌افزار و سیستم‌عامل",
		"report.hardware.heading")

	define("Hostname", "نام دستگاه", "report.hardware.kv.hostname")
	define("Operating system", "سیستم‌عامل", "report.hardware.kv.operatingSystem")
	define("Version", "نسخه", "report.hardware.kv.version")
	define("Build", "ساخت", "report.hardware.kv.build")
	define("Architecture", "معماری", "report.hardware.kv.architecture")
	define("Manufacturer", "سازنده", "report.hardware.kv.manufacturer")
	// The processor block prints the same "Model" label and reuses this key.
	define("Model", "مدل", "report.hardware.kv.model")
	define("Motherboard", "مادربورد", "report.hardware.kv.motherboard")
	define("BIOS", "BIOS", "report.hardware.kv.bios")
	define("Secure Boot", "Secure Boot", "report.hardware.kv.secureBoot")
	define("Virtualisation", "مجازی‌سازی", "report.hardware.kv.virtualisation")
	define("Uptime", "مدت روشن‌بودن", "report.hardware.kv.uptime")

	define("Processor", "پردازنده", "report.hardware.subheading.processor")
	define("Vendor", "سازنده", "report.hardware.kv.vendor")
	define("Cores / threads", "هسته / رشته", "report.hardware.kv.coresThreads")
	define("Base clock", "فرکانس پایه", "report.hardware.kv.baseClock")
	define("Current clock", "فرکانس فعلی", "report.hardware.kv.currentClock")
	define("L2 / L3 cache", "کش L2 / L3", "report.hardware.kv.cache")
	define("Socket", "سوکت", "report.hardware.kv.socket")

	define("Memory", "حافظه", "report.hardware.subheading.memory")
	define("Installed (usable)", "نصب‌شده (قابل استفاده)", "report.hardware.kv.installed")
	define("In use", "در استفاده", "report.hardware.kv.inUse")
	define("Type / speed", "نوع / سرعت", "report.hardware.kv.typeSpeed")
	define("Speed", "سرعت", "report.hardware.kv.speed")
	define("Slots used", "اسلات‌های استفاده‌شده", "report.hardware.kv.slotsUsed")

	define("{used} of {total}", "{used} از {total}", "report.hardware.memory.slotsUsed")

	define("Storage", "ذخیره‌سازی", "report.hardware.subheading.storage")
	define("Volume", "درایو", "report.hardware.col.volume")
	define("Label", "برچسب", "report.hardware.col.label")
	define("Total", "کل", "report.hardware.col.total")
	define("Used", "مصرف‌شده", "report.hardware.col.used")
	define("Full", "پرشدگی", "report.hardware.col.full")
	define("Type", "نوع", "report.hardware.col.type")
	define("Health", "سلامت", "report.hardware.col.health")

	define("Graphics", "گرافیک", "report.hardware.subheading.graphics")
	define("Adapter", "آداپتور", "report.hardware.kv.adapter")

	// writeProvenance.
	define("Data provenance and privacy",
		"منشأ داده‌ها و حریم خصوصی",
		"report.provenance.heading")

	define("Every value in this report was measured on this machine at the time "+
		"shown on the cover. DroidScope has no cloud component, no account system and no "+
		"telemetry. It makes no outbound network connections except the optional ICMP echo "+
		"to your own gateway, which is used to measure local latency.",
		"هر مقدار این گزارش روی همین دستگاه و در زمان نشان‌داده‌شده روی جلد اندازه‌گیری شده است. DroidScope هیچ بخش ابری، هیچ سیستم حساب کاربری و هیچ تلمتری ندارد. هیچ اتصال شبکه‌ای به بیرون برقرار نمی‌کند، جز ICMP echo اختیاری به گیت‌وی خودتان که برای اندازه‌گیری تأخیر محلی به کار می‌رود.",
		"report.provenance.note")

	define("Primary sources", "منابع اصلی", "report.provenance.kv.primarySources")

	define("Windows performance counters (PDH), WMI, kernel process table",
		"شمارنده‌های کارایی Windows (PDH)، WMI، جدول فرایندهای کرنل",
		"report.provenance.primarySourcesValue")

	define("History database", "دیتابیس تاریخچه", "report.provenance.kv.historyDatabase")
	define("Database size", "حجم دیتابیس", "report.provenance.kv.databaseSize")
	define("Stored samples", "نمونه‌های ذخیره‌شده", "report.provenance.kv.storedSamples")
	define("Report generated", "زمان ساخت گزارش", "report.provenance.kv.reportGenerated")

	define("Data sources that reported a problem",
		"منابع داده‌ای که مشکل گزارش کردند",
		"report.provenance.problemSourcesHeading")

	define("Generated by DroidScope · No cloud. No account. No tracking.",
		"ساخته‌شده با DroidScope · بدون ابر. بدون حساب کاربری. بدون ردیابی.",
		"report.provenance.footer")

	// formatUptime.
	define("{days} days, {hours} hours, {minutes} minutes",
		"{days} روز، {hours} ساعت، {minutes} دقیقه",
		"report.uptime.daysHoursMinutes")

	define("{hours} hours, {minutes} minutes",
		"{hours} ساعت، {minutes} دقیقه",
		"report.uptime.hoursMinutes")

	define("{minutes} minutes", "{minutes} دقیقه", "report.uptime.minutes")

	// formatBytes. The GB/MB/KB branches are a number plus a unit, so they carry
	// no words and stay in the formatter; only the byte branch needs wording.
	define("{bytes} bytes", "{bytes} بایت", "report.bytes")

	// A key/value row whose value is empty prints this word instead, so the
	// placeholder can never read as a measured zero.
	define("unavailable", "در دسترس نیست", "report.common.unavailable")

	// Error paths. Not part of the document: they reach the interface as the
	// detail behind "the report could not be written", with the operating
	// system's own message passed in as {error}.
	define("locate home folder: {error}",
		"یافتن پوشهٔ خانه ناموفق بود: {error}",
		"report.error.home")

	define("create report folder: {error}",
		"ساخت پوشهٔ گزارش ناموفق بود: {error}",
		"report.error.folder")

	define("write report: {error}",
		"نوشتن گزارش ناموفق بود: {error}",
		"report.error.write")
}
