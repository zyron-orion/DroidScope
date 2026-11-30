package i18n

// Messages produced by the application fingerprint and the resource leak
// watcher. Every sentence here is written from measured values, so it lives in
// Go rather than in the interface: the English text is what the API, the PDF
// report and the interface have always shown, and the Persian text is the same
// sentence with the same numbers.
//
// Application names, PIDs and the category, trend and confidence identifiers
// are deliberately absent. They are data and identifiers, mapped to their own
// labels by the interface, so they must never be translated here.
func init() {
	define("Profiles are built from the process table every 30 seconds. "+
		"CPU and memory are summed across every process running that executable.",
		"پروفایل‌ها هر 30 ثانیه از جدول فرایندها ساخته می‌شوند. مصرف CPU و حافظهٔ همهٔ فرایندهای در حال اجرای همان فایل اجرایی با هم جمع می‌شود.",
		"apps.note")

	define("A rising working set is reported as a possible leak. Windows grows "+
		"memory for caches and allocators, so only steady growth over several "+
		"minutes is flagged, and never as a certainty.",
		"مجموعهٔ کاری روبه‌رشد به‌عنوان نشتی احتمالی گزارش می‌شود. Windows حافظه را برای کش‌ها و تخصیص‌دهنده‌ها رشد می‌دهد، بنابراین تنها رشد پایدار در چند دقیقه علامت‌گذاری می‌شود و هرگز به‌عنوان قطعیت.",
		"leaks.note")

	define("Leak tracking is turned off in Settings.",
		"پایش نشتی در تنظیمات خاموش است.",
		"leaks.note.disabled")

	define("Working set grew from {from} MB to {to} MB over {minutes} minutes.",
		"مجموعهٔ کاری در {minutes} دقیقه از {from} MB به {to} MB رسید.",
		"leaks.evidence1")

	define("Average growth {rate} MB per minute (fit quality R²={r2}).",
		"میانگین رشد {rate} MB در دقیقه (کیفیت برازش R²={r2}).",
		"leaks.evidence2")

	define("{above} of {total} samples were at or above the starting value.",
		"{above} نمونه از {total} نمونه در حد یا بالاتر از مقدار آغازین بودند.",
		"leaks.evidence3")

	define("Watch this application over a longer session. If it keeps growing "+
		"without ever releasing memory, restarting it periodically is the safe "+
		"workaround; a persistent leak is a bug in that application.",
		"این برنامه را در یک نشست طولانی‌تر زیر نظر بگیرید. اگر رشد آن ادامه پیدا کند و هرگز حافظه آزاد نکند، راه‌اندازی دوبارهٔ دوره‌ای آن راه‌حل مطمئن است؛ نشتی پایدار یک باگ در همان برنامه است.",
		"leaks.suspect.advice")
}
