import { useCallback, useEffect, useMemo, useState } from 'react'
import type { PageId, Route, TabId, Theme } from './types'
import AppLayout, { pageMeta } from './layouts/AppLayout'
import { WorkspacePage, defaultTab, legacyRoutes, pageTabs } from './pages/Workspace'
import { AlertBanner } from './pages/Tools'
import { useMonitorData } from './hooks/useMonitorData'
import { backend } from './services/backend'
import { I18nContext, isRTL, translate } from './i18n'
import type { I18nValue, Lang } from './i18n'

const validPages: PageId[] = [
  'overview', 'detective', 'history', 'apps', 'thermal', 'network',
  'profiles', 'diagnostics', 'analyzer', 'automation', 'settings', 'about',
]

/**
 * Reads the route from the URL hash: `#/page` or `#/page/tab`.
 *
 * Routes from earlier versions pointed straight at detail screens such as
 * `#/cpu`. They are mapped onto their new home instead of being dropped, so a
 * bookmark or a link in the README still lands where it used to.
 */
function routeFromHash(): Route {
  const raw = window.location.hash.replace(/^#\/?/, '')
  const [rawPage, rawTab = ''] = raw.split('/')

  if (validPages.includes(rawPage as PageId)) {
    const page = rawPage as PageId
    const tabs = pageTabs[page] ?? []
    const tab = tabs.some((entry) => entry.id === rawTab) ? rawTab : defaultTab(page)
    return { page, tab }
  }

  const legacy = legacyRoutes[rawPage]
  if (legacy) return legacy

  return { page: 'overview', tab: defaultTab('overview') }
}

export default function App() {
  const [route, setRoute] = useState<Route>(routeFromHash)
  const [theme, setTheme] = useState<Theme>(() => (localStorage.getItem('droidscope-theme') as Theme) || 'dark')
  const [lang, setLang] = useState<Lang>(() => (localStorage.getItem('droidscope-lang') as Lang) || 'en')
  const [query, setQuery] = useState('')

  // The process table is a few hundred rows and only two views render it, so it
  // is not polled while the user is looking at something else.
  const needsProcesses = route.page === 'overview' && (route.tab === 'processes' || route.tab === 'memory')
  const { overview, processes, hardware, appInfo, loading, error, warnings, refresh, killProcess } = useMonitorData(needsProcesses, lang)

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('droidscope-theme', theme)
  }, [theme])

  // The document language and direction drive both the font stack and the
  // mirrored layout, so they are set here rather than inside individual views.
  useEffect(() => {
    document.documentElement.lang = lang
    document.documentElement.dir = isRTL(lang) ? 'rtl' : 'ltr'
    localStorage.setItem('droidscope-lang', lang)
  }, [lang])

  // The analysis engines write their own sentences from measured values, so the
  // language has to reach the backend once per switch. Every bound call then
  // stays free of a language argument, and each page picks up the new text on
  // its next poll.
  useEffect(() => {
    try {
      void backend.setLanguage(lang).catch(() => undefined)
    } catch {
      // A plain browser preview has no backend; the pages already show their
      // own "backend unavailable" state.
    }
  }, [lang])

  const i18n = useMemo<I18nValue>(() => ({
    lang,
    setLang,
    t: (key, vars) => translate(lang, key, vars),
    rtl: isRTL(lang),
  }), [lang])

  useEffect(() => {
    const onHashChange = () => setRoute(routeFromHash())
    window.addEventListener('hashchange', onHashChange)
    return () => window.removeEventListener('hashchange', onHashChange)
  }, [])

  const writeHash = useCallback((page: PageId, tab: TabId) => {
    const target = tab ? `#/${page}/${tab}` : `#/${page}`
    if (window.location.hash !== target) window.location.hash = target
  }, [])

  // The URL is written from an effect rather than from the handlers, so a
  // render never performs a side effect and the hash always matches what is on
  // screen — including when a legacy route has just been remapped.
  useEffect(() => { writeHash(route.page, route.tab) }, [route, writeHash])

  const navigate = useCallback((page: PageId, tab?: TabId) => {
    const requested = tab && (pageTabs[page] ?? []).some((entry) => entry.id === tab) ? tab : defaultTab(page)
    setRoute({ page, tab: requested })
  }, [])

  const selectTab = useCallback((tab: TabId) => {
    setRoute((current) => ({ ...current, tab }))
  }, [])

  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') { event.preventDefault(); document.querySelector<HTMLInputElement>('.search-box input')?.focus() }
      if (event.key === 'Escape') { setQuery(''); (document.activeElement as HTMLElement | null)?.blur() }
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [])

  const search = () => {
    const term = query.trim().toLowerCase()
    if (!term) return
    // Match a page title first, then a tab label, so "leak" and "thermal" both
    // land somewhere useful. Persian titles are searched too.
    const titleOf = (id: PageId) =>
      `${i18n.t(pageMeta[id].titleKey)} ${i18n.t(pageMeta[id].descKey)} ${pageMeta[id].titleKey} ${pageMeta[id].descKey}`.toLowerCase()

    const page = validPages.find((id) => titleOf(id).includes(term))
    if (page) { navigate(page); return }

    for (const id of validPages) {
      const tab = (pageTabs[id] ?? []).find((entry) => i18n.t(entry.labelKey).toLowerCase().includes(term))
      if (tab) { navigate(id, tab.id); return }
    }

    if (['process', 'chrome', 'steam', 'discord', 'explorer'].some((word) => term.includes(word))) navigate('overview', 'processes')
    else if (['temp', 'fan', 'heat'].some((word) => term.includes(word))) navigate('thermal', 'thermal')
    else if (['disk', 'drive', 'space'].some((word) => term.includes(word))) navigate('overview', 'storage')
    else if (['report', 'pdf', 'export'].some((word) => term.includes(word))) navigate('diagnostics', 'report')
    else navigate('overview')
  }

  // A snapshot only counts once the sampler has taken a real measurement.
  const data = overview && overview.timestamp > 0 ? { overview, processes, hardware, appInfo } : null

  const children = useMemo(() => {
    if (error) return <div className="error-state"><strong>{i18n.t('app.unavailableTitle')}</strong><p>{error}</p><button className="primary-button" onClick={refresh}>{i18n.t('app.retry')}</button></div>
    if (!data) return <div className="page-stack"><div className="loading-state"><span className="loader" />{i18n.t('app.loadingCounters')}</div></div>
    return <>
      {warnings.length > 0 && <div className="inline-notice"><span><strong>{i18n.t('app.sourcesProblem')}</strong> {warnings.join(' · ')}</span></div>}
      <WorkspacePage
        page={route.page}
        tab={route.tab}
        data={data}
        query={query}
        appInfo={appInfo}
        theme={theme}
        setTheme={setTheme}
        onNavigate={navigate}
        onSelectTab={selectTab}
        onKill={async (process) => killProcess(process.pid)}
        onRefresh={refresh}
      />
    </>
  }, [error, data, warnings, route, query, theme, navigate, selectTab, refresh, killProcess, appInfo, i18n])

  return <I18nContext.Provider value={i18n}>
    <AppLayout
      page={route.page}
      tab={route.tab}
      setPage={(id) => navigate(id)}
      theme={theme}
      setTheme={setTheme}
      query={query}
      setQuery={setQuery}
      onSearch={search}
      uptime={overview?.system.uptimeSec ?? 0}
      hostname={overview?.system.hostname ?? ''}
      loading={loading}
    >{/* An automation alert outranks the page: it is the one thing that should
      be seen no matter which screen is open. */}
      <AlertBanner onOpen={() => navigate('automation')} />
      {children}</AppLayout>
  </I18nContext.Provider>
}
