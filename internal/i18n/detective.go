package i18n

// Messages produced by the system detective. One entry per sentence: the
// English text is what the paper report and the API have always shown, and the
// Persian text is the same sentence with the same measured values.
func init() {
	define("No problems detected",
		"هیچ مشکلی یافت نشد",
		"detective.summary.clean")

	define("All {n} checks passed on the current sample. Nothing was flagged in CPU, "+
		"memory, storage, network or process behaviour.",
		"هر {n} بررسی روی نمونهٔ فعلی قبول شد. در پردازنده، حافظه، ذخیره‌سازی، شبکه یا رفتار فرایندها چیزی علامت‌گذاری نشد.",
		"detective.summary.cleanDetail")

	define("{title} — and {n} more issue(s)",
		"{title} — و {n} مورد دیگر",
		"detective.headline.critical")

	define("{title} — and {n} more",
		"{title} — و {n} مورد دیگر",
		"detective.headline.more")

	define("{n} check(s) flagged something: {critical} critical, {warning} warning, {notice} notice.",
		"{n} بررسی چیزی را علامت‌گذاری کرد: {critical} بحرانی، {warning} هشدار، {notice} توجه.",
		"detective.summary.flagged")

	define("Processor is consistently busy ({pct}% average)",
		"پردازنده به‌طور پیوسته مشغول است (میانگین {pct}%)",
		"detective.cpu-saturated.title")

	define("The processor has been near its limit across the recent samples, not just "+
		"at this instant. Sustained load at this level makes every interactive task "+
		"wait for CPU time.",
		"پردازنده در نمونه‌های اخیر نزدیک به سقف خود بوده است، نه فقط در همین لحظه. بار پایدار در این سطح باعث می‌شود هر کار تعاملی برای گرفتن زمان پردازنده منتظر بماند.",
		"detective.cpu-saturated.detail")

	define("Average over the last {n} samples: {avg}%",
		"میانگین در {n} نمونهٔ اخیر: {avg}%",
		"detective.cpu-saturated.ev.samples")

	define("Current reading: {value}%",
		"خوانش فعلی: {value}%",
		"detective.cpu-saturated.ev.current")

	define("Processor queue length: {q} threads",
		"طول صف پردازنده: {q} رشته",
		"detective.cpu-saturated.ev.queue")

	define("Processes running: {procs}, threads: {threads}",
		"فرایندهای در حال اجرا: {procs}، رشته‌ها: {threads}",
		"detective.cpu-saturated.ev.processes")

	define("Open the Process Manager and sort by CPU to find what is responsible. "+
		"Closing or pausing that application is the direct fix; a background indexer "+
		"or an update will usually settle on its own.",
		"مدیریت فرایندها را باز کنید و بر اساس CPU مرتب کنید تا عامل آن مشخص شود. بستن یا متوقف‌کردن آن برنامه راه‌حل مستقیم است؛ یک ایندکسر پس‌زمینه یا به‌روزرسانی معمولاً خودبه‌خود فروکش می‌کند.",
		"detective.cpu-saturated.advice")
}

// Messages produced by the remaining detective rules. Keys follow the rule id
// from allRules(), with .title, .detail, .advice and .evN for the evidence in
// the order the rule lists it.
func init() {
	// ── CPU ─────────────────────────────────────────────────────────────────

	define("Work is queuing for the processor ({q} waiting threads)",
		"کارها در صف پردازنده انباشته شده‌اند ({q} رشته در انتظار)",
		"detective.cpu-queue.title")

	define("More threads are ready to run than there are cores to run them, so "+
		"everything waits its turn. This is what makes a machine feel sluggish even "+
		"when the utilisation percentage looks moderate.",
		"تعداد رشته‌های آمادهٔ اجرا از تعداد هسته‌ها بیشتر است، بنابراین همه‌چیز در نوبت می‌ماند. همین است که باعث می‌شود دستگاه حتی وقتی درصد مصرف پردازنده متوسط به نظر می‌رسد، کند حس شود.",
		"detective.cpu-queue.detail")

	define("Processor queue: {q} threads",
		"صف پردازنده: {q} رشته",
		"detective.cpu-queue.ev1")

	define("Logical processors: {n}",
		"پردازنده‌های منطقی: {n}",
		"detective.cpu-queue.ev2")

	define("Queue per logical processor: {ratio}",
		"صف به ازای هر پردازندهٔ منطقی: {ratio}",
		"detective.cpu-queue.ev3")

	define("Total threads in the system: {n}",
		"کل رشته‌های سیستم: {n}",
		"detective.cpu-queue.ev4")

	define("Reduce the number of concurrent background tasks. If the queue stays high "+
		"with low utilisation, look for applications polling in tight loops in the "+
		"Process Manager.",
		"تعداد کارهای پس‌زمینهٔ هم‌زمان را کم کنید. اگر صف با وجود مصرف پایین پردازنده همچنان بالا می‌ماند، در مدیریت فرایندها به دنبال برنامه‌هایی بگردید که در حلقه‌های تنگ polling می‌کنند.",
		"detective.cpu-queue.advice")

	define("{name} is using {pct}% of the processor",
		"{name} در حال مصرف {pct}% از پردازنده است",
		"detective.cpu-single-process.title")

	define("One process accounts for most of the current processor load. This is "+
		"normal during a build, a render or a game, and a problem when it is not "+
		"something you started deliberately.",
		"یک فرایند بیشتر بار فعلی پردازنده را به خود اختصاص داده است. این وضعیت هنگام build، رندر یا بازی طبیعی است و زمانی مشکل است که خودتان آگاهانه آن را شروع نکرده باشید.",
		"detective.cpu-single-process.detail")

	define("Process: {name} (PID {pid})",
		"فرایند: {name} (PID {pid})",
		"detective.cpu-single-process.ev1")

	define("CPU share: {pct}%",
		"سهم از CPU: {pct}%",
		"detective.cpu-single-process.ev2")

	define("Memory: {mb} MB",
		"حافظه: {mb} MB",
		"detective.cpu-single-process.ev3")

	define("Threads: {n}",
		"رشته‌ها: {n}",
		"detective.cpu-single-process.ev4")

	define("If {name} should not be busy right now, end it from the Process "+
		"Manager. If it is a browser, closing unused tabs usually brings it down.",
		"اگر {name} الان نباید مشغول باشد، آن را از مدیریت فرایندها ببندید. اگر مرورگر است، بستن زبانه‌های بی‌استفاده معمولاً مصرفش را پایین می‌آورد.",
		"detective.cpu-single-process.advice")

	// ── Memory ──────────────────────────────────────────────────────────────

	define("Memory is {pct}% full",
		"حافظه {pct}% پر شده است",
		"detective.memory-pressure.title")

	define("Physical memory is nearly exhausted. Windows is already trimming "+
		"working sets and paging to disk, which is why switching between applications "+
		"feels slow.",
		"حافظهٔ فیزیکی تقریباً تمام شده است. ویندوز در حال کوچک‌کردن working setها و انتقال صفحه‌ها به دیسک است و همین است که جابه‌جایی بین برنامه‌ها کند حس می‌شود.",
		"detective.memory-pressure.detail")

	define("In use: {used} GB of {total} GB ({pct}%)",
		"در استفاده: {used} GB از {total} GB ({pct}%)",
		"detective.memory-pressure.ev1")

	define("Available: {gb} GB",
		"در دسترس: {gb} GB",
		"detective.memory-pressure.ev2")

	define("Recent average: {avg}% over {n} samples",
		"میانگین اخیر: {avg}% در {n} نمونه",
		"detective.memory-pressure.ev3")

	define("Committed: {committed} GB of {limit} GB limit",
		"commit‌شده: {committed} GB از سقف {limit} GB",
		"detective.memory-pressure.ev4")

	define("Close applications you are not using, starting with the largest ones in "+
		"the Process Manager. If this is normal for your workload, adding RAM is the "+
		"only durable fix.",
		"برنامه‌هایی را که استفاده نمی‌کنید ببندید، از بزرگ‌ترین‌ها در مدیریت فرایندها شروع کنید. اگر این وضعیت برای بار کاری شما عادی است، افزودن RAM تنها راه‌حل پایدار است.",
		"detective.memory-pressure.advice")

	define("Commit charge is at {pct}% of the limit",
		"میزان commit به {pct}% از سقف رسیده است",
		"detective.memory-commit.title")

	define("Committed memory includes the page file. When it approaches the limit, "+
		"Windows cannot grant new allocations and applications start failing to "+
		"allocate rather than merely slowing down.",
		"حافظهٔ commit‌شده فایل page را هم در بر می‌گیرد. وقتی به سقف نزدیک شود، ویندوز نمی‌تواند تخصیص تازه بدهد و برنامه‌ها به‌جای آنکه فقط کند شوند، در گرفتن حافظه شکست می‌خورند.",
		"detective.memory-commit.detail")

	define("Committed: {gb} GB",
		"commit‌شده: {gb} GB",
		"detective.memory-commit.ev1")

	define("Commit limit: {gb} GB",
		"سقف commit: {gb} GB",
		"detective.memory-commit.ev2")

	define("Page file contribution: {gb} GB",
		"سهم فایل page: {gb} GB",
		"detective.memory-commit.ev3")

	define("Close memory-heavy applications, or let Windows manage the page file size. "+
		"A fixed, small page file is a common cause of this warning.",
		"برنامه‌های سنگین از نظر حافظه را ببندید، یا بگذارید ویندوز اندازهٔ فایل page را مدیریت کند. اندازهٔ ثابت و کوچک فایل page از علت‌های رایج این هشدار است.",
		"detective.memory-commit.advice")

	// ── Storage ─────────────────────────────────────────────────────────────

	define("Drive {mount} is {pct}% full",
		"درایو {mount} تا {pct}% پر است",
		"detective.storage-full.title")

	define("A nearly full volume slows the whole system: Windows cannot grow the "+
		"page file, updates fail, and temporary files compete for the remaining space.",
		"درایوی که تقریباً پر است کل سیستم را کند می‌کند: ویندوز نمی‌تواند فایل page را بزرگ‌تر کند، به‌روزرسانی‌ها شکست می‌خورند و فایل‌های موقت بر سر فضای باقی‌مانده رقابت می‌کنند.",
		"detective.storage-full.detail")

	define("Volume: {mount} ({name})",
		"درایو: {mount} ({name})",
		"detective.storage-full.ev1")

	define("Used: {used} GB of {total} GB ({pct}%)",
		"مصرف‌شده: {used} GB از {total} GB ({pct}%)",
		"detective.storage-full.ev2")

	define("Free: {gb} GB",
		"آزاد: {gb} GB",
		"detective.storage-full.ev3")

	define("File system: {fs}",
		"سیستم فایل: {fs}",
		"detective.storage-full.ev4")

	define("Free space with Disk Cleanup, remove old downloads, or move large files "+
		"to another volume. Aim for at least 10% free on the system drive.",
		"با Disk Cleanup فضا آزاد کنید، دانلودهای قدیمی را پاک کنید یا فایل‌های بزرگ را به درایو دیگری منتقل کنید. هدف‌تان دست‌کم 10% فضای آزاد روی درایو سیستم باشد.",
		"detective.storage-full.advice")

	define("Disk is busy {pct}% of the time",
		"دیسک {pct}% از زمان را مشغول است",
		"detective.storage-busy.title")

	define("The storage device is saturated. When the disk is the limiting component, "+
		"the whole desktop stalls because every application eventually waits on it.",
		"دستگاه ذخیره‌سازی اشباع شده است. وقتی دیسک گلوگاه باشد، کل دسکتاپ می‌ایستد، چون هر برنامه‌ای در نهایت منتظر آن می‌ماند.",
		"detective.storage-busy.detail")

	define("Average busy time: {pct}% over {n} samples",
		"میانگین زمان مشغولی: {pct}% در {n} نمونه",
		"detective.storage-busy.ev1")

	define("Current busy time: {pct}%",
		"زمان مشغولی فعلی: {pct}%",
		"detective.storage-busy.ev2")

	define("Read: {mbps} MB/s",
		"خواندن: {mbps} MB/s",
		"detective.storage-busy.ev3")

	define("Write: {mbps} MB/s",
		"نوشتن: {mbps} MB/s",
		"detective.storage-busy.ev4")

	define("Check which process is writing heavily. Windows Update, search indexing "+
		"and antivirus scans are the usual causes and finish on their own.",
		"بررسی کنید کدام فرایند سنگین می‌نویسد. Windows Update، ایندکس‌گذاری جستجو و اسکن آنتی‌ویروس معمولاً علت‌های اصلی‌اند و خودشان تمام می‌شوند.",
		"detective.storage-busy.advice")

	define("Drive {mount} reports {health} health",
		"درایو {mount} سلامت {health} را گزارش می‌کند",
		"detective.disk-health.title")

	define("The storage driver is reporting a degraded condition for this device. "+
		"This is the one warning worth acting on before anything else.",
		"درایور ذخیره‌سازی برای این دستگاه وضعیت نامطلوب گزارش می‌کند. این همان هشداری است که پیش از هر کار دیگری باید جدی گرفته شود.",
		"detective.disk-health.detail")

	define("Volume: {mount} ({name})",
		"درایو: {mount} ({name})",
		"detective.disk-health.ev1")

	define("Reported health: {health}",
		"سلامت گزارش‌شده: {health}",
		"detective.disk-health.ev2")

	define("Device type: {type}",
		"نوع دستگاه: {type}",
		"detective.disk-health.ev3")

	define("Back up the data on this drive now. Check the manufacturer's tool for "+
		"a SMART report and replace the device if the warning persists.",
		"همین حالا از داده‌های این درایو نسخهٔ پشتیبان بگیرید. با ابزار سازنده گزارش SMART را بررسی کنید و اگر هشدار ادامه یافت، دستگاه را تعویض کنید.",
		"detective.disk-health.advice")

	// ── Thermal ─────────────────────────────────────────────────────────────

	define("Processor temperature is {temp}°C",
		"دمای پردازنده {temp}°C است",
		"detective.thermal-high.title")

	define("The processor is running hot. Above roughly 90°C most laptops begin "+
		"reducing clock speed, so the machine gets slower exactly when it is working hardest.",
		"پردازنده داغ کار می‌کند. بالای حدود 90°C بیشتر لپ‌تاپ‌ها فرکانس را کاهش می‌دهند، بنابراین دستگاه دقیقاً وقتی سخت‌ترین کار را انجام می‌دهد کندتر می‌شود.",
		"detective.thermal-high.detail")

	define("Measured temperature: {temp}°C",
		"دمای اندازه‌گیری‌شده: {temp}°C",
		"detective.thermal-high.ev1")

	define("Sensor: {sensor}",
		"حسگر: {sensor}",
		"detective.thermal-high.ev2")

	define("Thermal pressure: {pressure}",
		"فشار حرارتی: {pressure}",
		"detective.thermal-high.ev3")

	define("Check that vents are clear and fans are spinning. On a laptop, a stand "+
		"that lifts the base helps. If the temperature stays this high while idle, the "+
		"cooling system needs servicing.",
		"بررسی کنید دریچه‌های هوا باز باشند و فن‌ها بچرخند. روی لپ‌تاپ پایه‌ای که بدنه را بالا نگه دارد کمک می‌کند. اگر دما در حالت بی‌کاری هم همین‌قدر بالا بماند، سیستم خنک‌کننده نیاز به سرویس دارد.",
		"detective.thermal-high.advice")

	define("The processor appears to be throttling",
		"به نظر می‌رسد پردازنده در حال کاهش فرکانس (throttling) است",
		"detective.thermal-throttle.title")

	define("Current clock: {mhz} MHz",
		"فرکانس فعلی: {mhz} MHz",
		"detective.thermal-throttle.ev1")

	define("Rated clock: {mhz} MHz",
		"فرکانس نامی: {mhz} MHz",
		"detective.thermal-throttle.ev2")

	define("Temperature: {temp}",
		"دما: {temp}",
		"detective.thermal-throttle.ev3")

	define("unavailable",
		"در دسترس نیست",
		"detective.thermal-throttle.unavailable")

	define("Sustained throttling means the cooling system cannot keep up with the "+
		"workload. Cleaning the fans and improving airflow is the practical fix.",
		"ادامه‌دار بودن throttling یعنی سیستم خنک‌کننده از پس بار کاری برنمی‌آید. تمیزکردن فن‌ها و بهترکردن جریان هوا راه‌حل عملی است.",
		"detective.thermal-throttle.advice")

	// ── Network ─────────────────────────────────────────────────────────────

	define("No network adapter is connected",
		"هیچ آداپتور شبکه‌ای متصل نیست",
		"detective.network-down.title")

	define("No interface reports an active link, so anything that needs the network "+
		"will fail or hang. This is often a cable, a disabled adapter or airplane mode.",
		"هیچ رابطی لینک فعال گزارش نمی‌کند، بنابراین هر کاری که به شبکه نیاز داشته باشد شکست می‌خورد یا معلق می‌ماند. علت معمولاً کابل، آداپتور غیرفعال یا حالت هواپیما است.",
		"detective.network-down.detail")

	define("Adapters detected: {n}",
		"آداپتورهای یافت‌شده: {n}",
		"detective.network-down.ev1")

	define("Active adapters: {n}",
		"آداپتورهای فعال: {n}",
		"detective.network-down.ev2")

	define("TCP connections: {n}",
		"اتصال‌های TCP: {n}",
		"detective.network-down.ev3")

	define("Check the adapter state in Windows network settings and confirm Wi-Fi is "+
		"enabled. If you are on Ethernet, reseat the cable.",
		"وضعیت آداپتور را در تنظیمات شبکهٔ ویندوز بررسی کنید و مطمئن شوید Wi-Fi روشن است. اگر با کابل وصل هستید، کابل را جدا و دوباره محکم وصل کنید.",
		"detective.network-down.advice")

	define("High latency to the local gateway ({ms} ms)",
		"تأخیر زیاد تا گیت‌وی محلی ({ms} ms)",
		"detective.network-latency.title")

	define("The first hop is already slow, which means the delay is local — the "+
		"router, the wireless link or the adapter — not the internet connection.",
		"همان اولین گام شبکه کند است؛ یعنی تأخیر محلی است — روتر، لینک بی‌سیم یا آداپتور — نه اتصال اینترنت.",
		"detective.network-latency.detail")

	define("Latency: {ms} ms",
		"تأخیر: {ms} ms",
		"detective.network-latency.ev1")

	define("Measured to: {target}",
		"اندازه‌گیری تا: {target}",
		"detective.network-latency.ev2")

	define("Adapter: {adapter}",
		"آداپتور: {adapter}",
		"detective.network-latency.ev3")

	define("Move closer to the access point or use a cable. On Wi-Fi, interference "+
		"from other networks and Bluetooth is the usual cause.",
		"به نقطهٔ دسترسی نزدیک‌تر شوید یا از کابل استفاده کنید. در Wi-Fi تداخل شبکه‌های دیگر و بلوتوث معمولاً علت اصلی است.",
		"detective.network-latency.advice")

	define("{name} is using {pct}% of network traffic",
		"{name} در حال مصرف {pct}% از ترافیک شبکه است",
		"detective.network-hog.title")

	define("One process is responsible for most of the current transfer. This is "+
		"expected during downloads and cloud sync, and suspicious when it is not.",
		"یک فرایند مسئول بیشتر انتقال فعلی است. این وضعیت هنگام دانلود و همگام‌سازی ابری طبیعی است و اگر خودتان چنین کاری را شروع نکرده باشید، مشکوک.",
		"detective.network-hog.detail")

	define("Process: {name} (PID {pid})",
		"فرایند: {name} (PID {pid})",
		"detective.network-hog.ev1")

	define("Download: {mbps} MB/s",
		"دانلود: {mbps} MB/s",
		"detective.network-hog.ev2")

	define("Upload: {mbps} MB/s",
		"آپلود: {mbps} MB/s",
		"detective.network-hog.ev3")

	define("Share of current traffic: {pct}%",
		"سهم از ترافیک فعلی: {pct}%",
		"detective.network-hog.ev4")

	define("If this is not a download you started, check the application's settings "+
		"for background sync, or end it from the Process Manager.",
		"اگر این دانلودی نیست که خودتان شروع کرده‌اید، تنظیمات همگام‌سازی پس‌زمینهٔ آن برنامه را بررسی کنید یا آن را از مدیریت فرایندها ببندید.",
		"detective.network-hog.advice")

	// ── Processes and stability ─────────────────────────────────────────────

	define("Possible memory growth in {name} (+{mb} MB)",
		"رشد احتمالی حافظه در {name} (+{mb} MB)",
		"detective.leak-suspect.title")

	define("This process has grown steadily without releasing memory. That is the "+
		"signature of a leak, but it is also how caches behave, so it is reported as "+
		"a possibility rather than a fault.",
		"این فرایند پیوسته رشد کرده و حافظه را آزاد نکرده است. این نشانهٔ نشتی است، اما رفتار cacheها هم همین‌طور است، بنابراین آن را به‌عنوان یک احتمال گزارش می‌کنیم نه یک نقص قطعی.",
		"detective.leak-suspect.detail")

	define("Confidence: {confidence}",
		"اطمینان: {confidence}",
		"detective.leak-suspect.ev1")

	define("{name} holds {n} handles",
		"{name} دارای {n} handle است",
		"detective.process-handles.title")

	define("A very high handle count usually means kernel objects are being created "+
		"without being released. Eventually the process hits its limit and fails.",
		"تعداد بسیار زیاد handle معمولاً یعنی اشیای هسته ساخته می‌شوند و آزاد نمی‌شوند. در نهایت فرایند به سقف خود می‌رسد و از کار می‌افتد.",
		"detective.process-handles.detail")

	define("Process: {name} (PID {pid})",
		"فرایند: {name} (PID {pid})",
		"detective.process-handles.ev1")

	define("Handles: {n}",
		"handleها: {n}",
		"detective.process-handles.ev2")

	define("Threads: {n}",
		"رشته‌ها: {n}",
		"detective.process-handles.ev3")

	define("Memory: {mb} MB",
		"حافظه: {mb} MB",
		"detective.process-handles.ev4")

	define("Restart the application to release the handles. If the count climbs back "+
		"to this level, it is a bug in that application worth reporting.",
		"برنامه را دوباره راه‌اندازی کنید تا handleها آزاد شوند. اگر شمارش دوباره به این سطح رسید، نقصی در آن برنامه است و ارزش گزارش‌دادن دارد.",
		"detective.process-handles.advice")

	define("{n} instances of {name} are running",
		"{n} نمونه از {name} در حال اجرا است",
		"detective.service-restart.title")

	define("Many copies of one executable usually means it is being restarted "+
		"repeatedly, either by a supervisor or because it crashes on start.",
		"وجود نسخه‌های متعدد از یک فایل اجرایی معمولاً یعنی مرتب دوباره راه‌اندازی می‌شود، یا به‌دست یک supervisor یا چون هنگام شروع کرش می‌کند.",
		"detective.service-restart.detail")

	define("Executable: {name}",
		"فایل اجرایی: {name}",
		"detective.service-restart.ev1")

	define("Running instances: {n}",
		"نمونه‌های در حال اجرا: {n}",
		"detective.service-restart.ev2")

	define("Check the application's logs or Event Viewer for repeated crashes. "+
		"Updating or reinstalling it usually stops the loop.",
		"لاگ‌های برنامه یا Event Viewer را برای کرش‌های تکراری بررسی کنید. به‌روزرسانی یا نصب دوباره معمولاً این چرخه را متوقف می‌کند.",
		"detective.service-restart.advice")

	define("The system has been running for {days} days",
		"سیستم {days} روز است که بدون راه‌اندازی دوباره کار می‌کند",
		"detective.uptime-reboot.title")

	define("Long uptimes accumulate leaked memory, stale handles and pending updates. "+
		"A restart clears all of it and is the single most effective maintenance step.",
		"کارکرد طولانی و پیوسته باعث انباشته‌شدن حافظهٔ نشت‌کرده، handleهای کهنه و به‌روزرسانی‌های معلق می‌شود. یک راه‌اندازی دوباره همهٔ این‌ها را پاک می‌کند و مؤثرترین گام نگهداری است.",
		"detective.uptime-reboot.detail")

	define("Uptime: {days} days",
		"زمان کارکرد: {days} روز",
		"detective.uptime-reboot.ev1")

	define("Boot time: {time}",
		"زمان بوت: {time}",
		"detective.uptime-reboot.ev2")

	define("Memory in use: {pct}%",
		"حافظهٔ در استفاده: {pct}%",
		"detective.uptime-reboot.ev3")

	define("Restart when convenient. If uptime keeps reaching this level, enable "+
		"automatic restarts for updates.",
		"هر وقت مناسب بود سیستم را دوباره راه‌اندازی کنید. اگر زمان کارکرد مدام به این سطح می‌رسد، راه‌اندازی خودکار برای به‌روزرسانی‌ها را روشن کنید.",
		"detective.uptime-reboot.advice")

	// ── Diagnostics ─────────────────────────────────────────────────────────

	define("Some data sources are unavailable",
		"برخی منابع داده در دسترس نیستند",
		"detective.data-source.title")

	define("These collectors could not read their source on the last pass. The rest of "+
		"the readings are still valid; the affected fields show as unavailable rather "+
		"than a guessed value.",
		"این جمع‌آورنده‌ها در آخرین اجرا نتوانستند منبع خود را بخوانند. بقیهٔ خوانش‌ها هنوز معتبرند؛ فیلدهای متأثر به‌جای یک مقدار حدسی، در دسترس‌نبودن را نشان می‌دهند.",
		"detective.data-source.detail")

	define("This is usually a permission or driver limitation rather than a fault. "+
		"Running DroidScope as administrator resolves most of them.",
		"این معمولاً محدودیت دسترسی یا درایور است، نه یک نقص. اجرای DroidScope با دسترسی administrator بیشترشان را حل می‌کند.",
		"detective.data-source.advice")
}
