import { useState } from 'react'
import { Activity, Bell, BellRing, ChevronDown, FileText, House, Info, Layers, Menu, Monitor, Moon, Network, PieChart, Power, Radar, Search, Settings, Sun, Thermometer, Timer, X, Zap } from 'lucide-react'
import type { PageId, TabId, Theme } from '../types'
import { formatUptime } from '../services/format'
import { defaultTab, pageTabs } from '../pages/Workspace'
import { useI18n } from '../i18n'
import type { MessageKey } from '../i18n'

/** Titles and descriptions live in the dictionary; this keeps the ids that the
 *  router and the page map agree on. */
export const pageMeta: Record<PageId, { titleKey: MessageKey; descKey: MessageKey }> = {
  overview: { titleKey: 'page.overview.title', descKey: 'page.overview.desc' },
  detective: { titleKey: 'page.detective.title', descKey: 'page.detective.desc' },
  history: { titleKey: 'page.history.title', descKey: 'page.history.desc' },
  apps: { titleKey: 'page.apps.title', descKey: 'page.apps.desc' },
  thermal: { titleKey: 'page.thermal.title', descKey: 'page.thermal.desc' },
  network: { titleKey: 'page.network.title', descKey: 'page.network.desc' },
  profiles: { titleKey: 'page.profiles.title', descKey: 'page.profiles.desc' },
  diagnostics: { titleKey: 'page.diagnostics.title', descKey: 'page.diagnostics.desc' },
  analyzer: { titleKey: 'page.analyzer.title', descKey: 'page.analyzer.desc' },
  automation: { titleKey: 'page.automation.title', descKey: 'page.automation.desc' },
  settings: { titleKey: 'page.settings.title', descKey: 'page.settings.desc' },
  about: { titleKey: 'page.about.title', descKey: 'page.about.desc' },
}

type NavEntry = { id: PageId; labelKey: MessageKey; icon: typeof House }
type NavGroup = { labelKey: MessageKey; items: NavEntry[] }

/** The eight capability pages, grouped by what the user is trying to do. The
 *  detailed monitor screens live as tabs inside these pages rather than as
 *  separate sidebar entries, so the sidebar stays short enough to read. */
const navGroups: NavGroup[] = [
  {
    labelKey: 'nav.group.system',
    items: [
      { id: 'overview', labelKey: 'nav.overview', icon: House },
      { id: 'detective', labelKey: 'nav.detective', icon: Radar },
    ],
  },
  {
    labelKey: 'nav.group.insight',
    items: [
      { id: 'history', labelKey: 'nav.history', icon: Timer },
      { id: 'apps', labelKey: 'nav.apps', icon: Layers },
      { id: 'thermal', labelKey: 'nav.thermal', icon: Thermometer },
      { id: 'network', labelKey: 'nav.network', icon: Network },
    ],
  },
  {
    labelKey: 'nav.group.tools',
    items: [
      { id: 'profiles', labelKey: 'nav.profiles', icon: Zap },
      { id: 'diagnostics', labelKey: 'nav.diagnostics', icon: FileText },
      { id: 'analyzer', labelKey: 'nav.analyzer', icon: PieChart },
      { id: 'automation', labelKey: 'nav.automation', icon: BellRing },
    ],
  },
  {
    labelKey: 'nav.group.app',
    items: [
      { id: 'settings', labelKey: 'nav.settings', icon: Settings },
      { id: 'about', labelKey: 'nav.about', icon: Info },
    ],
  },
]

const navItems: NavEntry[] = navGroups.flatMap((group) => group.items)

export default function AppLayout({ page, tab, setPage, theme, setTheme, children, query, setQuery, onSearch, uptime, hostname, loading }: {
  page: PageId
  tab: TabId
  setPage: (id: PageId) => void
  theme: Theme
  setTheme: (theme: Theme) => void
  children: React.ReactNode
  query: string
  setQuery: (query: string) => void
  onSearch: () => void
  uptime: number
  hostname: string
  loading: boolean
}) {
  const { t, lang, setLang } = useI18n()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [noticeOpen, setNoticeOpen] = useState(false)
  const navigate = (id: PageId) => { setPage(id); setMobileOpen(false) }
  const meta = pageMeta[page]
  const PageIcon = navItems.find((item) => item.id === page)?.icon ?? House

  // The current tab names itself in the breadcrumb, so the header says exactly
  // which view is on screen.
  const tabs = pageTabs[page] ?? []
  const activeTab = tab || defaultTab(page)
  const activeTabSpec = tabs.find((entry) => entry.id === activeTab)
  const activeTabLabel = activeTabSpec ? t(activeTabSpec.labelKey) : ''

  return <div className="app-shell">
    {mobileOpen && <button className="mobile-scrim" aria-label={t('nav.overview')} onClick={() => setMobileOpen(false)} />}
    <aside className={`sidebar ${mobileOpen ? 'sidebar-open' : ''}`}>
      <div className="brand"><div className="brand-mark"><Monitor size={29} strokeWidth={2.2} /><Activity className="brand-pulse" size={17} strokeWidth={2.6} /></div><div className="brand-copy"><strong>DroidScope</strong><span>{t('app.tagline')}</span></div><button className="icon-button close-sidebar" onClick={() => setMobileOpen(false)} aria-label={t('nav.about')}><X size={18} /></button></div>
      <div className="sidebar-rule"><span /></div>
      <nav className="side-nav side-nav-scroll" aria-label={t('nav.group.system')}>{navGroups.map((group) => <div key={group.labelKey}><div className="nav-group-label">{t(group.labelKey)}</div>{group.items.map(({ id, labelKey, icon: Icon }) => <button key={id} onClick={() => navigate(id)} className={`nav-item ${page === id ? 'active' : ''}`} aria-current={page === id ? 'page' : undefined}><Icon size={18} strokeWidth={2} fill={id === 'overview' && page === id ? 'currentColor' : 'none'} className={`nav-icon nav-icon-${id}`} /><span>{t(labelKey)}</span>{page === id && <span className="nav-active-mark" />}</button>)}</div>)}</nav>
      <div className="sidebar-footer">
        <div className="theme-label">{t('app.appearance')} <span>{t('app.theme')}</span></div>
        <div className="theme-toggle"><button className={theme === 'light' ? 'selected' : ''} onClick={() => setTheme('light')} aria-label="Light"><Sun size={17} /></button><button className={theme === 'dark' ? 'selected' : ''} onClick={() => setTheme('dark')} aria-label="Dark"><Moon size={17} /></button></div>
        <div className="theme-label">{t('app.language')} <span>{lang === 'fa' ? 'FA' : 'EN'}</span></div>
        <div className="theme-toggle lang-toggle"><button className={lang === 'en' ? 'selected' : ''} onClick={() => setLang('en')} aria-label="English">EN</button><button className={lang === 'fa' ? 'selected' : ''} onClick={() => setLang('fa')} aria-label="فارسی">فا</button></div>
        <div className="uptime-card"><span className="uptime-icon"><Power size={19} /></span><div><span>{t('app.uptime')}</span><strong>{formatUptime(uptime)}</strong></div><span className="uptime-dot" /></div>
        <div className="sidebar-footnote"><span className="demo-pip" />{hostname || t('app.localDevice')}</div>
      </div>
    </aside>
    <main className="main-area">
      <header className="topbar"><button className="icon-button menu-button" onClick={() => setMobileOpen(true)} aria-label={t('nav.overview')}><Menu size={19} /></button><label className="search-box"><Search size={17} /><input value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => event.key === 'Enter' && onSearch()} placeholder={t('app.search')} aria-label={t('app.search')} /><kbd>Ctrl K</kbd></label><div className="topbar-spacer" /><button className={`icon-button notification-button ${noticeOpen ? 'is-on' : ''}`} onClick={() => setNoticeOpen(!noticeOpen)} aria-label={t('app.status')}><Bell size={18} /><span className="notification-dot" /></button><div className="top-divider" />{noticeOpen && <div className="notification-popover"><div className="popover-title"><span>{t('app.status')}</span><span className="new-pill">{loading ? t('app.reading') : t('app.live')}</span></div><div className="notification-item"><span className="notice-icon"><Zap size={15} /></span><div><strong>{loading ? t('app.readingCounters') : t('app.monitoring')}</strong><p>{loading ? t('app.firstSample') : t('app.updatesEverySecond')}</p><small>{hostname || t('app.localDevice')}</small></div></div><button className="popover-dismiss" onClick={() => setNoticeOpen(false)}>{t('app.gotIt')}</button></div>}</header>
      <div className="content-area">
        <div className="page-heading">
          <div className="heading-icon"><PageIcon size={21} strokeWidth={2.2} fill={page === 'overview' ? 'currentColor' : 'none'} /></div>
          <div className="heading-copy">
            <div className="breadcrumb">DROIDSCOPE <span>/</span> {t(meta.titleKey).toUpperCase()}{activeTabLabel && <><span>/</span> {activeTabLabel.toUpperCase()}</>}</div>
            <h1>{t(meta.titleKey)}</h1>
            <p>{t(meta.descKey)}</p>
          </div>
          <div className="heading-right"><span className="demo-badge"><span />{t('app.localDevice')}</span><div className="live-badge"><span className="live-pulse" />{loading ? t('app.starting') : t('app.live')}</div></div>
        </div>
        {children}
        <footer className="app-footer"><span><span className="footer-dot" /> {t('app.footer')}</span><button onClick={() => navigate('about')}>{t('app.about')} <ChevronDown size={13} /></button></footer>
      </div>
    </main>
  </div>
}
