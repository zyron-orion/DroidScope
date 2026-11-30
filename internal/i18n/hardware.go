package i18n

// Messages produced by the hardware collector. One entry per label or detail
// fragment: the English text is what the specification sheet has always shown,
// and the Persian text is the same fragment with the same measured values.
// Model names, firmware dates, driver versions, bus names (NVMe, SATA, SAS, USB,
// RAID, Virtual) and the units (GHz, MT/s, GB) are not translated.
func init() {
	define("Windows WMI and kernel APIs",
		"WMI ویندوز و APIهای کرنل",
		"hardware.dataSource")

	define("Processor",
		"پردازنده",
		"hardware.label.processor")

	define("Memory",
		"حافظه",
		"hardware.label.memory")

	define("Motherboard",
		"مادربورد",
		"hardware.label.motherboard")

	define("Graphics",
		"گرافیک",
		"hardware.label.graphics")

	define("Operating System",
		"سیستم‌عامل",
		"hardware.label.os")

	define("System Model",
		"مدل سیستم",
		"hardware.label.systemModel")

	define("BIOS / Firmware",
		"BIOS / فریم‌ور",
		"hardware.label.bios")

	define("Storage Device",
		"دستگاه ذخیره‌سازی",
		"hardware.label.storage")

	define("{cores} cores · {threads} threads",
		"{cores} هسته · {threads} رشته",
		"hardware.cpu.cores")

	define("{ghz} GHz base",
		"{ghz} GHz پایه",
		"hardware.cpu.frequency")

	define("{used} of {total} slots used",
		"{used} از {total} اسلات استفاده شده",
		"hardware.memory.slots")

	define("driver {version}",
		"درایور {version}",
		"hardware.gpu.driver")

	define("Build {build}",
		"ساخت {build}",
		"hardware.os.build")

	// The two firmware flags. These are sentences this package writes, not data
	// the operating system reported, so they follow the interface language.
	define("Enabled",
		"فعال",
		"hardware.secureBoot.enabled")

	define("Disabled",
		"غیرفعال",
		"hardware.secureBoot.disabled")

	define("Not available",
		"در دسترس نیست",
		"hardware.secureBoot.unavailable")

	define("Not available (legacy BIOS or key missing)",
		"در دسترس نیست (BIOS قدیمی یا نبود کلید رجیستری)",
		"hardware.secureBoot.legacyUnavailable")

	define("Firmware virtualization enabled",
		"مجازی‌سازی فریمور فعال است",
		"hardware.hypervisor.enabled")

	define("Not reported",
		"گزارش نشده است",
		"hardware.hypervisor.notReported")

	// The kill path. The operating system's own refusal text is passed through
	// verbatim by winapi.DescribeProcessError, so only the two sentences this
	// package writes are translated.
	define("This is a Windows system process and cannot be terminated.",
		"این یک فرایند سیستمی ویندوز است و نمی‌توان آن را پایان داد.",
		"process.kill.system")

	define("The process has already exited.",
		"این فرایند از قبل پایان یافته است.",
		"process.kill.exited")
}
