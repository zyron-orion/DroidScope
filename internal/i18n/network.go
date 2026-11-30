package i18n

// Messages produced by the network detective. Protocol names, TCP state names,
// addresses, process names and PIDs are not in this catalog: they are technical
// identifiers and are shown exactly as Windows reported them. The two error
// sentences keep the operating system's own error text verbatim, inserted as
// {error}.
func init() {
	define("Per-application traffic is apportioned from the sockets each process owns "+
		"and the system-wide byte counters. Windows exposes no per-process network "+
		"counter, so these shares are an estimate, not a measurement.",
		"ترافیک هر برنامه بر پایهٔ سوکت‌هایی که هر فرایند در اختیار دارد و شمارنده‌های سراسری بایت تقسیم می‌شود. ویندوز هیچ شمارندهٔ شبکه‌ای برای هر فرایند در اختیار نمی‌گذارد، بنابراین این سهم‌ها تخمین‌اند، نه اندازه‌گیری.",
		"network.per-app.note")

	define("Read from the Windows TCP table; includes the owning process for every endpoint.",
		"از جدول TCP ویندوز خوانده می‌شود؛ برای هر نقطهٔ پایانی، فرایند مالک آن را نیز شامل می‌شود.",
		"network.connections.note")

	define("The TCP table could not be read: {error}",
		"جدول TCP خوانده نشد: {error}",
		"network.connections.error")

	define("Per-process attribution is unavailable: {error}",
		"انتساب ترافیک به فرایندها در دسترس نیست: {error}",
		"network.per-app.error")
}
