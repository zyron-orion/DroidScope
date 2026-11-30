import { createContext, useContext } from 'react'
import { pagesEn, pagesFa } from './pages'
import { advancedEn, advancedFa } from './advanced'
import { toolsEn, toolsFa } from './tools'

export type Lang = 'en' | 'fa'

export const LANGS: Array<{ id: Lang; label: string }> = [
  { id: 'en', label: 'English' },
  { id: 'fa', label: 'فارسی' },
]

/**
 * Interface strings.
 *
 * Numbers are never written into these templates: they are inserted at render
 * time through `t(key, {n: value})`, and every number is formatted with a Latin
 * digit locale so the Persian interface still shows 1 234 rather than 1234.
 */
const coreEn = {
  'app.tagline': 'System Monitor & Analyzer',
  'app.localDevice': 'LOCAL DEVICE',
  'app.live': 'Live',
  'app.starting': 'Starting',
  'app.search': 'Search anything…',
  'app.about': 'About DroidScope',
  'app.appearance': 'Appearance',
  'app.theme': 'THEME',
  'app.uptime': 'System uptime',
  'app.footer': 'Measured on this machine · nothing is simulated',
  'app.language': 'Language',
  'app.status': 'Status',
  'app.reading': 'Reading',
  'app.readingCounters': 'Reading system counters',
  'app.monitoring': 'Monitoring this device',
  'app.firstSample': 'The first sample is being collected.',
  'app.updatesEverySecond': 'Performance counters update once per second.',
  'app.gotIt': 'Got it',
  'app.retry': 'Try again',
  'app.refresh': 'Refresh',
  'app.loadingCounters': 'Reading system counters…',
  'app.unavailableTitle': 'Live system data is unavailable',
  'app.sourcesProblem': 'Some sources reported a problem.',
  'app.pageNotFound': 'Page not found',
  'app.pageNotFoundDetail': 'Choose a destination from the navigation.',
  'app.notAvailable': 'Not available on this device',
  'app.noData': 'no data',
  'app.none': '—',

  // Navigation
  'nav.group.system': 'System',
  'nav.group.insight': 'Insight',
  'nav.group.tools': 'Tools',
  'nav.group.app': 'App',
  'nav.overview': 'Overview',
  'nav.detective': 'System Detective',
  'nav.history': 'Performance History',
  'nav.apps': 'App Intelligence',
  'nav.thermal': 'Hardware & Thermal',
  'nav.network': 'Network Detective',
  'nav.profiles': 'Performance Profiles',
  'nav.diagnostics': 'Diagnostic Center',
  'nav.settings': 'Settings',
  'nav.about': 'About',

  // Page headings
  'page.overview.title': 'Overview',
  'page.overview.desc': 'System health, live load and the current limiting factor',
  'page.detective.title': 'System Detective',
  'page.detective.desc': 'What is wrong, the evidence behind it, and what to do',
  'page.history.title': 'Performance History',
  'page.history.desc': 'Recorded performance read back from this machine',
  'page.apps.title': 'App Intelligence',
  'page.apps.desc': 'How each application behaves, and what keeps growing',
  'page.thermal.title': 'Hardware & Thermal',
  'page.thermal.desc': 'Temperatures, sensors and what this machine is made of',
  'page.network.title': 'Network Detective',
  'page.network.desc': 'Which application is using the connection, and how',
  'page.profiles.title': 'Performance Profiles',
  'page.profiles.desc': 'Reversible Windows power plans for a purpose',
  'page.diagnostics.title': 'Diagnostic Center',
  'page.diagnostics.desc': 'Generate a report and collect support details',
  'page.settings.title': 'Settings',
  'page.settings.desc': 'Personalize your DroidScope experience',
  'page.about.title': 'About DroidScope',
  'page.about.desc': 'A closer look at your system companion',

  // Tabs
  'tab.dashboard': 'Dashboard',
  'tab.health': 'Health',
  'tab.cpu': 'CPU',
  'tab.memory': 'Memory',
  'tab.storage': 'Storage',
  'tab.processes': 'Processes',
  'tab.diagnosis': 'Diagnosis',
  'tab.bottleneck': 'Bottleneck',
  'tab.profiles': 'Application profiles',
  'tab.leaks': 'Leak watcher',
  'tab.thermal': 'Thermal',
  'tab.hardware': 'Hardware',
  'tab.analysis': 'Analysis',
  'tab.traffic': 'Traffic & adapter',
  'tab.report': 'Report',
  'tab.system': 'System information',

  // States
  'state.loading': 'Loading',
  'state.empty': 'Nothing recorded yet',
  'state.error': 'Could not be read',
  'state.unsupported': 'Not available on this device',

  // Health strip
  'health.title': 'System health',
  'health.subtitle': 'Scored from {available} of {total} categories · {confidence} confidence',
  'health.note': 'The score combines processor load, memory pressure, storage headroom, thermal state and stability.',
  'health.limiting': '{factor} is the limiting factor',
  'health.noSaturated': 'No subsystem saturated',
  'health.needsSamples': 'Bottleneck needs more samples',
  'health.breakdown': 'Full breakdown',
  'health.diagnosis': 'Diagnosis',
  'health.errorRead': 'The health score could not be read',
  'health.scoring': 'Scoring this machine…',
  'health.of100': 'of 100',
  'health.category.cpu': 'Processor',
  'health.category.memory': 'Memory',
  'health.category.storage': 'Storage',
  'health.category.thermal': 'Thermal',
  'health.category.stability': 'Stability',
  'confidence.high': 'high',
  'confidence.medium': 'medium',
  'confidence.low': 'low',

  // System information
  'sys.machine': 'This machine',
  'sys.machineSub': 'What a bug report would need to identify the system',
  'sys.hostname': 'Hostname',
  'sys.os': 'Operating system',
  'sys.build': 'Build',
  'sys.architecture': 'Architecture',
  'sys.processor': 'Processor',
  'sys.coresThreads': 'Cores / threads',
  'sys.memory': 'Memory',
  'sys.graphics': 'Graphics',
  'sys.uptime': 'Uptime',
  'sys.app': 'DroidScope',
  'sys.appSub': 'Application and storage state',
  'sys.version': 'Version',
  'sys.runtime': 'Runtime',
  'sys.started': 'Started',
  'sys.elevation': 'Elevation',
  'sys.database': 'Database',
  'sys.databaseSize': 'Database size',
  'sys.samplesStored': 'Samples stored',
  'sys.appProfiles': 'Application profiles',
  'sys.admin': 'Running as administrator',
  'sys.standard': 'Standard user',
  'sys.footprint': "DroidScope's own footprint",
  'sys.footprintSub': 'The monitor is held to the same standard as what it measures',
  'sys.cpu': 'CPU',
  'sys.ofOneCore': 'of one core',
  'sys.handles': 'Handles',
  'sys.kernelObjects': 'kernel objects',
  'sys.goroutines': 'Goroutines',
  'sys.liveThreads': 'live threads',
  'sys.queuedWrites': 'Queued writes',
  'sys.awaitingFlush': 'awaiting flush',
  'sys.workingSet': 'working set',
  'sys.ownUsageUnavailable': 'Own usage unavailable',
  'sys.storageProblem': 'Storage reported a problem.',

  // Severity, as shown on every finding.
  'severity.critical': 'Critical',
  'severity.warning': 'Warning',
  'severity.notice': 'Notice',
  'severity.info': 'Info',
  'finding.suggestedAction': 'Suggested action',
  'format.noChange': 'No change',
  'format.trend': 'trend',
  'wsm.measuring': 'Measuring DroidScope…',
  'wsm.dataSourceFallback': 'Windows performance counters and WMI',
} as const

export type MessageKey = string

/** Persian translations. Keys missing here fall back to English at runtime. */
const coreFa: Record<string, string> = {
  'app.tagline': 'پایشگر و تحلیلگر سیستم',
  'app.localDevice': 'دستگاه محلی',
  'app.live': 'زنده',
  'app.starting': 'در حال شروع',
  'app.search': 'جستجو…',
  'app.about': 'دربارهٔ DroidScope',
  'app.appearance': 'ظاهر',
  'app.theme': 'تم',
  'app.uptime': 'مدت روشن‌بودن',
  'app.footer': 'اندازه‌گیری‌شده روی همین دستگاه · هیچ‌چیز شبیه‌سازی نشده',
  'app.language': 'زبان',
  'app.status': 'وضعیت',
  'app.reading': 'در حال خواندن',
  'app.readingCounters': 'در حال خواندن شمارنده‌های سیستم',
  'app.monitoring': 'در حال پایش این دستگاه',
  'app.firstSample': 'اولین نمونه در حال جمع‌آوری است.',
  'app.updatesEverySecond': 'شمارنده‌های کارایی هر ثانیه به‌روز می‌شوند.',
  'app.gotIt': 'متوجه شدم',
  'app.retry': 'تلاش دوباره',
  'app.refresh': 'به‌روزرسانی',
  'app.loadingCounters': 'در حال خواندن شمارنده‌های سیستم…',
  'app.unavailableTitle': 'دادهٔ زندهٔ سیستم در دسترس نیست',
  'app.sourcesProblem': 'برخی منابع مشکل گزارش کردند.',
  'app.pageNotFound': 'صفحه پیدا نشد',
  'app.pageNotFoundDetail': 'از منوی کنار یک مقصد انتخاب کنید.',
  'app.notAvailable': 'روی این دستگاه در دسترس نیست',
  'app.noData': 'بدون داده',
  'app.none': '—',

  'nav.group.system': 'سیستم',
  'nav.group.insight': 'تحلیل',
  'nav.group.tools': 'ابزارها',
  'nav.group.app': 'برنامه',
  'nav.overview': 'نمای کلی',
  'nav.detective': 'کارآگاه سیستم',
  'nav.history': 'تاریخچهٔ عملکرد',
  'nav.apps': 'هوشمندی برنامه‌ها',
  'nav.thermal': 'سخت‌افزار و دما',
  'nav.network': 'کارآگاه شبکه',
  'nav.profiles': 'پروفایل‌های عملکرد',
  'nav.diagnostics': 'مرکز عیب‌یابی',
  'nav.settings': 'تنظیمات',
  'nav.about': 'درباره',

  'page.overview.title': 'نمای کلی',
  'page.overview.desc': 'سلامت سیستم، بار زنده و عامل محدودکنندهٔ فعلی',
  'page.detective.title': 'کارآگاه سیستم',
  'page.detective.desc': 'چه چیزی اشکال دارد، شواهدش چیست و چه باید کرد',
  'page.history.title': 'تاریخچهٔ عملکرد',
  'page.history.desc': 'عملکرد ثبت‌شده که از همین دستگاه بازخوانی می‌شود',
  'page.apps.title': 'هوشمندی برنامه‌ها',
  'page.apps.desc': 'رفتار هر برنامه و اینکه چه چیزی مدام رشد می‌کند',
  'page.thermal.title': 'سخت‌افزار و دما',
  'page.thermal.desc': 'دماها، سنسورها و آنچه این دستگاه از آن ساخته شده',
  'page.network.title': 'کارآگاه شبکه',
  'page.network.desc': 'کدام برنامه از اتصال استفاده می‌کند و چگونه',
  'page.profiles.title': 'پروفایل‌های عملکرد',
  'page.profiles.desc': 'پلن‌های توان ویندوز، هدفمند و قابل بازگشت',
  'page.diagnostics.title': 'مرکز عیب‌یابی',
  'page.diagnostics.desc': 'ساخت گزارش و جمع‌آوری اطلاعات پشتیبانی',
  'page.settings.title': 'تنظیمات',
  'page.settings.desc': 'تجربهٔ DroidScope را شخصی‌سازی کنید',
  'page.about.title': 'دربارهٔ DroidScope',
  'page.about.desc': 'نگاهی نزدیک‌تر به همراه سیستم شما',

  'tab.dashboard': 'داشبورد',
  'tab.health': 'سلامت',
  'tab.cpu': 'پردازنده',
  'tab.memory': 'حافظه',
  'tab.storage': 'ذخیره‌سازی',
  'tab.processes': 'فرایندها',
  'tab.diagnosis': 'تشخیص',
  'tab.bottleneck': 'گلوگاه',
  'tab.profiles': 'پروفایل برنامه‌ها',
  'tab.leaks': 'ناظر نشتی',
  'tab.thermal': 'دما',
  'tab.hardware': 'سخت‌افزار',
  'tab.analysis': 'تحلیل',
  'tab.traffic': 'ترافیک و کارت شبکه',
  'tab.report': 'گزارش',
  'tab.system': 'اطلاعات سیستم',

  'state.loading': 'در حال بارگذاری',
  'state.empty': 'هنوز چیزی ثبت نشده',
  'state.error': 'خوانده نشد',
  'state.unsupported': 'روی این دستگاه در دسترس نیست',

  'health.title': 'سلامت سیستم',
  'health.subtitle': 'از {available} از {total} دسته امتیاز گرفته شده · اطمینان {confidence}',
  'health.note': 'این امتیاز از بار پردازنده، فشار حافظه، فضای ذخیره‌سازی، وضعیت حرارتی و پایداری ساخته می‌شود.',
  'health.limiting': '{factor} عامل محدودکننده است',
  'health.noSaturated': 'هیچ زیرسیستمی اشباع نیست',
  'health.needsSamples': 'تشخیص گلوگاه به نمونهٔ بیشتری نیاز دارد',
  'health.breakdown': 'جزئیات کامل',
  'health.diagnosis': 'تشخیص',
  'health.errorRead': 'امتیاز سلامت خوانده نشد',
  'health.scoring': 'در حال امتیازدهی به این دستگاه…',
  'health.of100': 'از 100',
  'health.category.cpu': 'پردازنده',
  'health.category.memory': 'حافظه',
  'health.category.storage': 'ذخیره‌سازی',
  'health.category.thermal': 'حرارتی',
  'health.category.stability': 'پایداری',
  'confidence.high': 'بالا',
  'confidence.medium': 'متوسط',
  'confidence.low': 'پایین',

  'sys.machine': 'این دستگاه',
  'sys.machineSub': 'اطلاعاتی که برای شناسایی سیستم در یک گزارش خطا لازم است',
  'sys.hostname': 'نام دستگاه',
  'sys.os': 'سیستم‌عامل',
  'sys.build': 'ساخت',
  'sys.architecture': 'معماری',
  'sys.processor': 'پردازنده',
  'sys.coresThreads': 'هسته / رشته',
  'sys.memory': 'حافظه',
  'sys.graphics': 'گرافیک',
  'sys.uptime': 'مدت روشن‌بودن',
  'sys.app': 'DroidScope',
  'sys.appSub': 'وضعیت برنامه و ذخیره‌سازی',
  'sys.version': 'نسخه',
  'sys.runtime': 'زمان اجرا',
  'sys.started': 'شروع',
  'sys.elevation': 'سطح دسترسی',
  'sys.database': 'دیتابیس',
  'sys.databaseSize': 'حجم دیتابیس',
  'sys.samplesStored': 'نمونه‌های ذخیره‌شده',
  'sys.appProfiles': 'پروفایل برنامه‌ها',
  'sys.admin': 'در حال اجرا با دسترسی مدیر',
  'sys.standard': 'کاربر عادی',
  'sys.footprint': 'مصرف خود DroidScope',
  'sys.footprintSub': 'پایشگر با همان معیاری سنجیده می‌شود که خودش می‌سنجد',
  'sys.cpu': 'پردازنده',
  'sys.ofOneCore': 'از یک هسته',
  'sys.handles': 'هندل‌ها',
  'sys.kernelObjects': 'اشیای کرنل',
  'sys.goroutines': 'گوروتین‌ها',
  'sys.liveThreads': 'رشته‌های فعال',
  'sys.queuedWrites': 'نوشتن‌های در صف',
  'sys.awaitingFlush': 'در انتظار تخلیه',
  'sys.workingSet': 'حافظهٔ کاری',
  'sys.ownUsageUnavailable': 'مصرف خود برنامه در دسترس نیست',
  'sys.storageProblem': 'ذخیره‌سازی مشکلی گزارش کرد.',

  'severity.critical': 'بحرانی',
  'severity.warning': 'هشدار',
  'severity.notice': 'توجه',
  'severity.info': 'اطلاع',
  'finding.suggestedAction': 'اقدام پیشنهادی',
  'format.noChange': 'بدون تغییر',
  'format.trend': 'روند',
  'wsm.measuring': 'در حال اندازه‌گیری DroidScope…',
  'wsm.dataSourceFallback': 'شمارنده‌های کارایی ویندوز و WMI',
}

/** Page-owned dictionaries are merged over the core ones, so a page can add its
 *  own keys without every translation living in one file. */
const en: Record<string, string> = { ...coreEn, ...pagesEn, ...advancedEn, ...toolsEn }
const fa: Record<string, string> = { ...coreFa, ...pagesFa, ...advancedFa, ...toolsFa }

const dictionaries: Record<Lang, Record<string, string>> = { en, fa }

export type Translate = (key: MessageKey, vars?: Record<string, string | number>) => string

/** Looks a key up in the active language, then English, then the key itself. */
export function translate(lang: Lang, key: MessageKey, vars?: Record<string, string | number>): string {
  const template = dictionaries[lang][key] ?? en[key] ?? key
  if (!vars) return template
  return template.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in vars ? String(vars[name]) : match)
}

export interface I18nValue {
  lang: Lang
  setLang: (lang: Lang) => void
  t: Translate
  /** Right-to-left layout is active. */
  rtl: boolean
}

export const I18nContext = createContext<I18nValue>({
  lang: 'en',
  setLang: () => undefined,
  t: (key, vars) => translate('en', key, vars),
  rtl: false,
})

export const useI18n = () => useContext(I18nContext)

export const isRTL = (lang: Lang) => lang === 'fa'

/** Locale used for every number and date, in both languages.
 *
 *  Deliberately not the system locale: the Persian interface must still show
 *  Latin digits, so nothing here is allowed to fall back to `fa-IR`. */
export const NUMBER_LOCALE = 'en-US'
