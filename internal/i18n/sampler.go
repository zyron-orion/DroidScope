package i18n

// Messages the sampler itself produces: storage status and the state changes
// that happen without an engine running.
func init() {
	define("Raw samples are kept for 24 hours; hourly averages for 30 days.",
		"نمونه‌های خام 24 ساعت و میانگین‌های ساعتی 30 روز نگه داشته می‌شوند.",
		"timeline.retention")

	define("History storage is not available.",
		"ذخیره‌سازی تاریخچه در دسترس نیست.",
		"timeline.noStorage")

	define("{n} samples recorded",
		"{n} نمونه ثبت شده است",
		"timeline.coverage.samples")

	define("No samples recorded yet.",
		"هنوز نمونه‌ای ثبت نشده است.",
		"timeline.coverage.none")

	define("History was cleared. New observations start from now.",
		"تاریخچه پاک شد. مشاهدات تازه از همین حالا آغاز می‌شود.",
		"leaks.cleared")

	define("The profile manager is not available.",
		"مدیر پروفایل‌ها در دسترس نیست.",
		"profiles.unavailable")

	define("Invalid process identifier.",
		"شناسهٔ فرایند نامعتبر است.",
		"app.invalidPid")

	define("History storage is unavailable: {detail}",
		"ذخیره‌سازی تاریخچه در دسترس نیست: {detail}",
		"storage.unavailable")
}
