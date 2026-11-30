package i18n

// Messages produced by the bottleneck detector. The signal names ("CPU",
// "Memory", "Disk", "Network", "GPU") stay identifiers in the payload, so the
// sentences that mention one look it up here instead of translating the name
// itself; the English entries return exactly the identifier the engine has
// always printed.
func init() {
	define("CPU", "CPU", "bottleneck.name.cpu")
	define("Memory", "حافظه", "bottleneck.name.memory")
	define("Disk", "ذخیره‌سازی", "bottleneck.name.disk")
	define("Network", "شبکه", "bottleneck.name.network")
	define("GPU", "GPU", "bottleneck.name.gpu")

	// ─── Verdict notes and explanations ────────────────────────────────────
	define("Collecting history",
		"در حال جمع‌آوری تاریخچه",
		"bottleneck.primaryNote.collecting")

	define("A bottleneck verdict needs at least {needed} seconds of samples; {available} "+
		"are available. Reporting a limit now would be a guess.",
		"حکم گلوگاه دست‌کم به {needed} ثانیه نمونه نیاز دارد؛ اکنون {available} نمونه در دسترس است. گزارش یک محدودیت در این لحظه فقط یک حدس خواهد بود.",
		"bottleneck.explanation.collecting")

	define("Leave DroidScope running for a minute, then check again.",
		"DroidScope را یک دقیقه در حال اجرا بگذارید و سپس دوباره بررسی کنید.",
		"bottleneck.advice.collecting")

	define("No subsystem reported usable measurements.",
		"هیچ زیرسیستمی اندازه‌گیری قابل‌استفاده‌ای گزارش نکرد.",
		"bottleneck.explanation.noData")

	define("No bottleneck",
		"گلوگاهی شناسایی نشد",
		"bottleneck.primaryNote.none")

	define("No subsystem is saturated. The busiest is {name} at {pct}% of its practical "+
		"limit, which leaves headroom. A slow machine in this state is usually waiting on "+
		"something outside these five subsystems — a specific application, a driver, "+
		"or a network round trip.",
		"هیچ زیرسیستمی اشباع نیست. پرکارترین آن‌ها {name} با {pct}% از سقف عملی خود است و هنوز جای مانور دارد. دستگاهی که در این وضعیت کند به نظر می‌رسد معمولاً منتظر چیزی بیرون از این پنج زیرسیستم است — یک برنامهٔ مشخص، یک درایور، یا یک رفت‌وبرگشت شبکه.",
		"bottleneck.explanation.headroom")

	define("Check the Process Manager for a single application consuming more than its share.",
		"در مدیریت فرایندها دنبال برنامه‌ای بگردید که بیش از سهم خود مصرف می‌کند.",
		"bottleneck.advice.checkProcesses")

	define("If the machine feels slow while all counters are low, look at disk latency in "+
		"the Storage page rather than throughput.",
		"اگر دستگاه در حالی که همهٔ شمارنده‌ها پایین هستند کند به نظر می‌رسد، در صفحهٔ ذخیره‌سازی به تأخیر دیسک نگاه کنید، نه به گذردهی.",
		"bottleneck.advice.diskLatency")

	define("{a} and {b} are both under pressure ({pa}% and {pb}%), so neither alone explains "+
		"the slowdown. When two subsystems saturate together, fixing one usually just "+
		"moves the limit to the other.",
		"{a} و {b} هر دو زیر فشار هستند ({pa}% و {pb}%)، بنابراین هیچ‌کدام به‌تنهایی کندی را توضیح نمی‌دهد. وقتی دو زیرسیستم با هم اشباع می‌شوند، رفع یکی معمولاً فقط محدودیت را به دیگری منتقل می‌کند.",
		"bottleneck.explanation.combination")

	define("{name} is the most constrained subsystem at {pct}% of its practical limit, "+
		"averaged over {n} seconds. {detail}",
		"{name} محدودترین زیرسیستم است، با {pct}% از سقف عملی خود، بر پایهٔ میانگین {n} ثانیه. {detail}",
		"bottleneck.explanation.single")

	// ─── Shared signal text ────────────────────────────────────────────────
	define("No samples yet.",
		"هنوز نمونه‌ای وجود ندارد.",
		"bottleneck.signal.noSamples")

	// ─── Processor ─────────────────────────────────────────────────────────
	define("Processor averaged {pct}% with {threads} threads waiting per logical processor.",
		"پردازنده به‌طور میانگین {pct}% بود، با {threads} رشتهٔ منتظر به‌ازای هر پردازندهٔ منطقی.",
		"bottleneck.cpu.detail")

	define("Average utilisation: {pct}% over {n} samples",
		"میانگین استفاده: {pct}% در {n} نمونه",
		"bottleneck.cpu.ev.average")

	define("Current utilisation: {pct}%",
		"استفادهٔ فعلی: {pct}%",
		"bottleneck.cpu.ev.current")

	define("Processor queue: {q} threads",
		"صف پردازنده: {q} رشته",
		"bottleneck.cpu.ev.queue")

	define("Logical processors: {n}",
		"پردازنده‌های منطقی: {n}",
		"bottleneck.cpu.ev.processors")

	// ─── Memory ────────────────────────────────────────────────────────────
	define("{used} GB of {total} GB in use; {available} GB available.",
		"{used} GB از {total} GB در استفاده است؛ {available} GB در دسترس.",
		"bottleneck.memory.detail")

	define("Average in use: {pct}% over {n} samples",
		"میانگین مصرف: {pct}% در {n} نمونه",
		"bottleneck.memory.ev.average")

	define("Current in use: {pct}%",
		"مصرف فعلی: {pct}%",
		"bottleneck.memory.ev.current")

	define("Available: {gb} GB",
		"در دسترس: {gb} GB",
		"bottleneck.memory.ev.available")

	define("Commit: {used} GB of {limit} GB",
		"مقدار commit: {used} GB از {limit} GB",
		"bottleneck.memory.ev.commit")

	// ─── Disk ──────────────────────────────────────────────────────────────
	define("Storage was busy {pct}% of the time, reading {read} MB/s and writing {write} MB/s.",
		"ذخیره‌سازی {pct}% از زمان مشغول بود، با خواندن {read} MB/s و نوشتن {write} MB/s.",
		"bottleneck.disk.detail")

	define("Average busy time: {pct}% over {n} samples",
		"میانگین زمان اشغال: {pct}% در {n} نمونه",
		"bottleneck.disk.ev.average")

	define("Current busy time: {pct}%",
		"زمان اشغال فعلی: {pct}%",
		"bottleneck.disk.ev.current")

	define("Read: {rate} MB/s",
		"خواندن: {rate} MB/s",
		"bottleneck.disk.ev.read")

	define("Write: {rate} MB/s",
		"نوشتن: {rate} MB/s",
		"bottleneck.disk.ev.write")

	// ─── Network ───────────────────────────────────────────────────────────
	define("{pct}% of a {mbps} Mbps link is in use.",
		"{pct}% از یک لینک {mbps} Mbps در استفاده است.",
		"bottleneck.network.detail")

	define("No active link to measure against.",
		"هیچ لینک فعالی برای مقایسه وجود ندارد.",
		"bottleneck.network.detailNoLink")

	define("Download: {rate} MB/s",
		"دریافت: {rate} MB/s",
		"bottleneck.network.ev.download")

	define("Upload: {rate} MB/s",
		"ارسال: {rate} MB/s",
		"bottleneck.network.ev.upload")

	define("Link speed: {mbps} Mbps",
		"سرعت لینک: {mbps} Mbps",
		"bottleneck.network.ev.link")

	define("Active adapter: {adapter}",
		"کارت شبکهٔ فعال: {adapter}",
		"bottleneck.network.ev.adapter")

	// ─── Graphics ──────────────────────────────────────────────────────────
	define("GPU utilisation is not exposed by a documented Windows API without a vendor SDK.",
		"استفاده از GPU را هیچ API مستند Windows بدون SDK سازنده در اختیار یک فرایند عادی نمی‌گذارد.",
		"bottleneck.gpu.detail")

	define("Adapter: {adapter}. {body}",
		"کارت گرافیک: {adapter}. {body}",
		"bottleneck.gpu.detailAdapter")

	define("No GPU load counter is available on this system.",
		"هیچ شمارندهٔ بار GPU روی این سیستم در دسترس نیست.",
		"bottleneck.gpu.evidence")

	// ─── Advice ────────────────────────────────────────────────────────────
	define("Sort the Process Manager by CPU and close whatever is at the top if you do not need it.",
		"مدیریت فرایندها را بر اساس CPU مرتب کنید و هر چیزی را که بالای فهرست است، اگر لازم ندارید، ببندید.",
		"bottleneck.advice.cpu1")

	define("A queue above one thread per logical processor with moderate utilisation points "+
		"at many small background tasks rather than one heavy one.",
		"صفی بیش از یک رشته به‌ازای هر پردازندهٔ منطقی، همراه با استفادهٔ متوسط، نشانهٔ چندین کار کوچک پس‌زمینه است، نه یک کار سنگین.",
		"bottleneck.advice.cpu2")

	define("Close the largest applications you are not using; the Process Manager shows them first.",
		"بزرگ‌ترین برنامه‌هایی را که استفاده نمی‌کنید ببندید؛ مدیریت فرایندها آن‌ها را نخست نشان می‌دهد.",
		"bottleneck.advice.memory1")

	define("If memory is routinely this full, more RAM is the only permanent fix.",
		"اگر حافظه به‌طور معمول این‌قدر پر است، RAM بیشتر تنها راه‌حل دائمی است.",
		"bottleneck.advice.memory2")

	define("Look for a process writing heavily: Windows Update, search indexing and antivirus "+
		"scans are the usual causes.",
		"دنبال فرایندی بگردید که زیاد می‌نویسد: Windows Update، ایندکس‌گذاری جست‌وجو و اسکن آنتی‌ویروس معمولاً عامل آن هستند.",
		"bottleneck.advice.disk1")

	define("If the system drive is above 90% full, freeing space restores write performance.",
		"اگر درایو سیستم بیش از 90% پر است، آزادکردن فضا عملکرد نوشتن را بازمی‌گرداند.",
		"bottleneck.advice.disk2")

	define("Identify the application responsible in the Network Detective page.",
		"برنامهٔ مسئول را در صفحهٔ کارآگاه شبکه مشخص کنید.",
		"bottleneck.advice.network1")

	define("On Wi-Fi, moving closer to the access point or switching to 5 GHz usually helps more "+
		"than anything else.",
		"روی Wi-Fi، نزدیک‌شدن به اکسس‌پوینت یا رفتن به باند 5 GHz معمولاً بیش از هر چیز دیگری کمک می‌کند.",
		"bottleneck.advice.network2")
}
