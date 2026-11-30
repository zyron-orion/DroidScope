package i18n

// Messages produced by the thermal collector. One entry per sentence: the
// English text is what the API and the paper report have always shown, and the
// Persian text is the same sentence with the same measured values. Units (°C,
// MHz) and the source identifiers are not translated.
func init() {
	define("No temperature sensor is exposed by this device.",
		"هیچ سنسور دمایی روی این دستگاه در دسترس نیست.",
		"thermal.availability.none")

	define("{n} sensor(s) responded",
		"{n} سنسور پاسخ داد",
		"thermal.availability.count")

	define("No temperature sensor responded, so throttling cannot be inferred.",
		"هیچ سنسور دمایی پاسخ نداد، بنابراین نمی‌توان دربارهٔ افت فرکانس نتیجه‌گیری کرد.",
		"thermal.throttle.noSensor")

	define("The processor does not report its clock speed.",
		"پردازنده فرکانس خود را گزارش نمی‌کند.",
		"thermal.throttle.noClock")

	define("The processor is running at {current} MHz against a {base} MHz rating "+
		"({ratio}%) at {temp}°C, which indicates thermal throttling.",
		"پردازنده با فرکانس {current} MHz در برابر فرکانس نامی {base} MHz ({ratio}%) در {temp}°C کار می‌کند، که نشانهٔ افت فرکانس حرارتی است.",
		"thermal.throttle.thermal")

	define("Running at {current} MHz, above its {base} MHz base clock, at {temp}°C. "+
		"No throttling detected.",
		"با فرکانس {current} MHz کار می‌کند، بالاتر از فرکانس پایهٔ {base} MHz، در {temp}°C. افت فرکانسی شناسایی نشد.",
		"thermal.throttle.aboveBase")

	define("Running at its {base} MHz base clock at {temp}°C. No throttling detected.",
		"با فرکانس پایهٔ {base} MHz در {temp}°C کار می‌کند. افت فرکانسی شناسایی نشد.",
		"thermal.throttle.atBase")

	define("Running warm at {temp}°C, with the clock at {current} MHz against a {base} MHz base. "+
		"Below base while hot — watch this over time.",
		"در {temp}°C گرم کار می‌کند و فرکانس روی {current} MHz در برابر پایهٔ {base} MHz است. پایین‌تر از پایه در حالت گرم — این را در طول زمان پیگیری کنید.",
		"thermal.throttle.warmBelowBase")

	define("Clock is at {current} MHz against a {base} MHz base at {temp}°C. "+
		"Clocking below base while idle is normal and is not throttling.",
		"فرکانس روی {current} MHz در برابر پایهٔ {base} MHz در {temp}°C است. پایین‌تر از پایه در حالت بی‌کار عادی است و افت فرکانس نیست.",
		"thermal.throttle.idleBelowBase")

	define("Processor package",
		"بستهٔ پردازنده",
		"thermal.sensor.processorPackage")

	define("ACPI zone {n}",
		"ناحیهٔ ACPI {n}",
		"thermal.sensor.acpiZone")

	define("{value}°C",
		"{value}°C",
		"thermal.probe.celsius")

	define("{n} zone(s)",
		"{n} ناحیه",
		"thermal.probe.zones")

	define("{n} device(s)",
		"{n} دستگاه",
		"thermal.probe.devices")

	define("class not present on this system",
		"این کلاس روی این سیستم وجود ندارد",
		"thermal.probe.noClass")

	define("no device reported a temperature",
		"هیچ دستگاهی دمایی گزارش نکرد",
		"thermal.probe.noDeviceTemperature")

	define("no fan reports a speed",
		"هیچ فنی سرعت گزارش نکرد",
		"thermal.probe.noFanSpeed")
}
