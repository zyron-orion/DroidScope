package i18n

// Messages produced by the performance profile manager.
//
// Profile identifiers, option keys, the plan names Windows itself reports and
// the RequiresAdmin/Supported flags are deliberately absent: they are
// identifiers the interface and Windows own, not words this package may rewrite.
// Only the sentences around them are translated.
func init() {
	// ── The four profiles ───────────────────────────────────────────────────

	define("Gaming",
		"بازی",
		"profiles.gaming.name")

	define("The highest-performance plan Windows offers: no core parking, no power-driven downclocking.",
		"بالاترین پلن عملکردی که Windows ارائه می‌دهد: بدون پارک‌شدن هسته‌ها و بدون کاهش فرکانس بر پایهٔ توان.",
		"profiles.gaming.description")

	define("Uses the Ultimate Performance plan, which is the highest-performance plan "+
		"Windows provides. No promise of higher frame rates is made: the effect "+
		"depends on whether the machine was power-limited to begin with.",
		"از پلن Ultimate Performance استفاده می‌کند که بالاترین پلن عملکردی Windows است. هیچ وعده‌ای دربارهٔ نرخ فریم بالاتر داده نمی‌شود: اثر آن بستگی دارد به اینکه دستگاه از آغاز محدود به توان بوده باشد یا نه.",
		"profiles.gaming.note")

	define("Laptop battery life will drop noticeably.",
		"عمر باتری لپ‌تاپ به‌طور محسوس کاهش می‌یابد.",
		"profiles.gaming.warning1")

	define("The fan will run more often.",
		"فن بیشتر کار می‌کند.",
		"profiles.gaming.warning2")

	define("Productivity",
		"بهره‌وری",
		"profiles.productivity.name")

	define("Holds the processor out of its low-power states while keeping a sane power draw.",
		"پردازنده را از حالت‌های کم‌مصرف بیرون نگه می‌دارد و در همان حال مصرف توان را معقول نگه می‌دارد.",
		"profiles.productivity.description")

	define("Uses the High performance plan, which keeps the processor out of its "+
		"lowest power states. This is one step below Gaming and a step above Balanced.",
		"از پلن High performance استفاده می‌کند که پردازنده را از پایین‌ترین حالت‌های مصرف توان بیرون نگه می‌دارد. این پروفایل یک پله پایین‌تر از «بازی» و یک پله بالاتر از Balanced است.",
		"profiles.productivity.note")

	define("Laptop battery life will be shorter than on Balanced.",
		"عمر باتری لپ‌تاپ کوتاه‌تر از پلن Balanced خواهد بود.",
		"profiles.productivity.warning1")

	define("Power Saving",
		"صرفه‌جویی در انرژی",
		"profiles.power-saving.name")

	define("Lowers clocks and display brightness to extend battery life.",
		"فرکانس پردازنده و روشنایی نمایشگر را کاهش می‌دهد تا عمر باتری بیشتر شود.",
		"profiles.power-saving.description")

	define("Uses the Power saver plan. Expect lower peak performance.",
		"از پلن Power saver استفاده می‌کند. انتظار عملکرد اوج پایین‌تر را داشته باشید.",
		"profiles.power-saving.note")

	define("Heavy compiles, renders and games will be noticeably slower.",
		"کامپایل‌های سنگین، رندرها و بازی‌ها به‌طور محسوس کندتر می‌شوند.",
		"profiles.power-saving.warning1")

	define("Balanced",
		"متوازن",
		"profiles.balanced.name")

	define("Windows defaults: clocks follow demand, nothing is forced.",
		"پیش‌فرض‌های Windows: فرکانس تابع نیاز است و هیچ‌چیز تحمیل نمی‌شود.",
		"profiles.balanced.description")

	define("Restores the standard Windows behaviour.",
		"رفتار استاندارد Windows را بازمی‌گرداند.",
		"profiles.balanced.note")

	// ── The setting a profile would change ──────────────────────────────────

	define("Windows power plan",
		"پلن توان Windows",
		"profiles.option.powerPlan")

	define("{plan} (available to enable)",
		"{plan} (قابل فعال‌سازی)",
		"profiles.option.targetUnavailable")

	define("This device does not currently list the {plan} plan. Applying this profile "+
		"enables it from the built-in Windows template first.",
		"این دستگاه در حال حاضر پلن {plan} را فهرست نمی‌کند. اعمال این پروفایل نخست آن را از قالب داخلی Windows فعال می‌کند.",
		"profiles.option.note.missing")

	define("{plan} is not listed by Windows right now; applying will enable it.",
		"پلن {plan} هم‌اکنون از سوی Windows فهرست نمی‌شود؛ اعمال پروفایل آن را فعال می‌کند.",
		"profiles.option.warning.missing")

	// ── What a profile does, and what it does not ───────────────────────────

	define("Profiles switch the Windows power plan. This is a supported, "+
		"instantly reversible setting and needs no administrator rights. Nothing else "+
		"is changed: no services are stopped, no registry keys are edited, and no "+
		"security feature is touched.",
		"پروفایل‌ها پلن توان Windows را عوض می‌کنند. این تنظیمی پشتیبانی‌شده و بی‌درنگ بازگشت‌پذیر است و به دسترسی مدیر نیاز ندارد. هیچ‌چیز دیگری تغییر نمی‌کند: هیچ سرویسی متوقف نمی‌شود، هیچ کلید رجیستری ویرایش نمی‌شود و هیچ قابلیت امنیتی دستکاری نمی‌شود.",
		"profiles.apply.note")

	define("The active power plan could not be read: {err}",
		"پلن توان فعال خوانده نشد: {err}",
		"profiles.apply.error")

	// ── The result of the last action ───────────────────────────────────────
	//
	// The result is recorded in English and rendered again in the language the
	// user picked when the page is read, so switching language does not require
	// repeating an action that changes the machine.

	define("Unknown profile {name}.",
		"پروفایل {name} شناخته نشد.",
		"profiles.result.unknownProfile")

	define("Could not read the current power plan: {err}",
		"پلن توان فعلی خوانده نشد: {err}",
		"profiles.result.readFailed")

	define("{profile} has no plan template, so it cannot be applied.",
		"پروفایل {profile} هیچ قالب پلنی ندارد، بنابراین قابل اعمال نیست.",
		"profiles.result.noTemplate")

	define("Could not enable the {plan} plan: {err}",
		"پلن {plan} فعال نشد: {err}",
		"profiles.result.enableFailed")

	define("{profile} is already active ({plan}).",
		"{profile} از قبل فعال است ({plan}).",
		"profiles.result.alreadyActive")

	define("Windows refused the change: {err}",
		"Windows تغییر را نپذیرفت: {err}",
		"profiles.result.refused")

	define("Applied {profile} — power plan is now {plan}.",
		"{profile} اعمال شد — پلن توان اکنون {plan} است.",
		"profiles.result.applied")

	define("No previous plan was recorded.",
		"هیچ پلن قبلی ثبت نشده بود.",
		"profiles.result.noBaseline")

	define("No previous plan was recorded, so there is nothing to restore.",
		"هیچ پلن قبلی ثبت نشده بود، بنابراین چیزی برای بازگردانی نیست.",
		"profiles.result.nothingToRestore")

	define("Windows refused the restore: {err}",
		"Windows بازگردانی را نپذیرفت: {err}",
		"profiles.result.restoreRefused")

	define("Restored the original power plan ({plan}).",
		"پلن توان اصلی بازگردانده شد ({plan}).",
		"profiles.result.restored")

	define("Baseline cleared; the current plan is now the reference.",
		"مبنای مرجع پاک شد؛ از این پس پلن فعلی مرجع است.",
		"profiles.result.baselineCleared")
}
