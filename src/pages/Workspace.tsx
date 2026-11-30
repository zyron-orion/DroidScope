import { ArrowRight, Info } from 'lucide-react'
import type {
  AppInfo, BottleneckVerdict, HealthReport, PageId, SelfUsage,
  StorageStatsPayload, TabId, Theme,
} from '../types'
import { EmptyState, ErrorState, LoadingState, Meter, Panel, ScoreRing, StatePill, TabBar } from '../components/ui'
import { useI18n } from '../i18n'
import type { MessageKey } from '../i18n'
import { usePolled } from '../hooks/usePolled'
import { backend } from '../services/backend'
import { formatBytes } from '../services/format'
import { AboutPage, CpuPage, Dashboard, HardwarePage, InfoList, MemoryPage, NetworkPage, ProcessPage, SettingsPage, StoragePage } from './Pages'
import type { PageData } from './Pages'
import { AppsPage, BottleneckPage, DetectivePage, HealthPage, LeaksPage, NetworkDetectivePage, ProfilesPage, ReportPage, ThermalPage, TimelinePage } from './Advanced'
import { AutomationPage, DriversPanel, StorageAnalyzerPage } from './Tools'

/** Navigate to a page, optionally opening one of its tabs. The tab is part of
 *  the route so a link can point at a specific view. */
export type Navigate = (page: PageId, tab?: TabId) => void

// ─── Overview ──────────────────────────────────────────────────────────────

/** The headline of the Overview page: one score, what drove it, and the single
 *  most useful next step. Everything here comes from the health and bottleneck
 *  engines; nothing is derived in the frontend. */
function HealthStrip({ onNavigate }: { onNavigate: Navigate }) {
  const { t } = useI18n()
  const health = usePolled<HealthReport>(() => backend.health(), 20000)
  const bottleneck = usePolled<BottleneckVerdict>(() => backend.bottleneck(), 15000)

  // Backend labels are English; the category keys are stable, so the head is
  // translated by key and only the sentence stays as the engine wrote it.
  const categoryLabel = (key: string, fallback: string) => {
    const translated = t(`health.category.${key}` as MessageKey)
    return translated === `health.category.${key}` ? fallback : translated
  }
  const confidenceLabel = (level: string) => t(`confidence.${level}` as MessageKey)

  if (health.error && !health.data) {
    return <Panel title={t('health.title')} subtitle={t('health.breakdown')}>
      <ErrorState title={t('health.errorRead')} detail={health.error} onRetry={health.reload} />
    </Panel>
  }

  if (!health.data) {
    return <Panel title={t('health.title')} subtitle={t('health.breakdown')}>
      <LoadingState label={t('health.scoring')} />
    </Panel>
  }

  const report = health.data
  const categories = report.categories ?? []
  const verdict = bottleneck.data
  const limiting = verdict && verdict.primary !== 'none' && verdict.primary !== 'unknown' ? verdict.primary : null

  return <Panel
    title={t('health.title')}
    subtitle={t('health.subtitle', { available: report.available, total: report.total, confidence: confidenceLabel(report.confidence) })}
    className="overview-health"
    action={<button className="text-link" onClick={() => health.reload()}>{t('app.refresh')} <ArrowRight size={14} /></button>}
  >
    <div className="health-strip">
      <div className="health-strip-score">
        <ScoreRing value={report.score} size={132} label={t('health.of100')} />
        <div className="health-strip-grade">
          <strong>{report.grade}</strong>
          <span>{confidenceLabel(report.confidence)}</span>
        </div>
      </div>

      <div className="health-strip-body">
        <p className="health-strip-note">{report.gradeNote || t('health.note')}</p>

        <div className="health-strip-categories">
          {categories.map((category) => <div key={category.key} className={`health-strip-category ${category.available ? '' : 'category-unavailable'}`}>
            <div className="health-strip-category-head">
              <span>{categoryLabel(category.key, category.label)}</span>
              <strong>{category.available ? category.score : '—'}</strong>
            </div>
            {category.available
              ? <Meter value={category.score} label="" tone={category.score >= 80 ? 'green' : category.score >= 60 ? 'amber' : 'red'} />
              : <span className="health-strip-missing">{t('app.noData')}</span>}
          </div>)}
        </div>

        <div className="health-strip-footer">
          {limiting
            ? <StatePill state="warn">{t('health.limiting', { factor: limiting })}</StatePill>
            : verdict && verdict.confidence !== 'none'
              ? <StatePill state="ok">{t('health.noSaturated')}</StatePill>
              : <StatePill state="off">{t('health.needsSamples')}</StatePill>}
          {(report.topIssues ?? []).slice(0, 2).map((issue, index) => <span className="health-strip-issue" key={`${issue}-${index}`}>{issue}</span>)}
          <button className="text-link" onClick={() => onNavigate('overview', 'health')}>{t('health.breakdown')} <ArrowRight size={14} /></button>
          <button className="text-link" onClick={() => onNavigate('detective', 'diagnosis')}>{t('health.diagnosis')} <ArrowRight size={14} /></button>
        </div>
      </div>
    </div>
  </Panel>
}

export function OverviewPage({ data, onNavigate }: { data: PageData; onNavigate: Navigate }) {
  return <>
    <HealthStrip onNavigate={onNavigate} />
    <Dashboard data={data} onNavigate={(id) => onNavigate(id)} />
  </>
}

// ─── Diagnostic Center ─────────────────────────────────────────────────────

/** Support information: the things a person would be asked for when reporting a
 *  problem. Every value is read from the backend. */
function SystemInformationPanel({ data, appInfo }: { data: PageData; appInfo: AppInfo | null }) {
  const { t } = useI18n()
  const self = usePolled<SelfUsage>(() => backend.selfUsage(), 10000)
  const storage = usePolled<StorageStatsPayload>(() => backend.storageStats(), 15000)
  const overview = data.overview

  return <div className="page-stack">
    <div className="two-col-grid">
      <Panel title={t('sys.machine')} subtitle={t('sys.machineSub')}>
        <InfoList rows={[
          [t('sys.hostname'), overview.system.hostname || '—'],
          [t('sys.os'), [overview.system.osName, overview.system.osVersion].filter(Boolean).join(' ') || '—'],
          [t('sys.build'), overview.system.osBuild || '—'],
          [t('sys.architecture'), overview.system.architecture || '—'],
          [t('sys.processor'), overview.cpu.model || '—'],
          [t('sys.coresThreads'), `${overview.cpu.cores} / ${overview.cpu.threads}`],
          [t('sys.memory'), formatBytes(overview.memory.total)],
          [t('sys.graphics'), (overview.system.gpu ?? []).join(', ') || '—'],
          [t('sys.uptime'), `${Math.floor(overview.system.uptimeSec / 3600)} h ${Math.floor((overview.system.uptimeSec % 3600) / 60)} m`],
        ]} />
      </Panel>

      <Panel title={t('sys.app')} subtitle={t('sys.appSub')}>
        <InfoList rows={[
          [t('sys.version'), appInfo ? `${appInfo.version}${appInfo.build ? ` · ${appInfo.build}` : ''}` : '—'],
          [t('sys.runtime'), appInfo?.runtime ?? '—'],
          [t('sys.started'), appInfo?.startedAt ?? '—'],
          [t('sys.elevation'), appInfo ? (appInfo.elevated ? t('sys.admin') : t('sys.standard')) : '—'],
          [t('sys.database'), storage.data?.path || '—'],
          [t('sys.databaseSize'), storage.data ? formatBytes(storage.data.sizeBytes) : '—'],
          [t('sys.samplesStored'), storage.data ? storage.data.sampleCount.toLocaleString('en-US') : '—'],
          [t('sys.appProfiles'), storage.data ? String(storage.data.appCount) : '—'],
        ]} />
        {storage.data?.lastError && <div className="inline-notice" style={{ marginTop: 10 }}><Info size={16} /><span><strong>{t('sys.storageProblem')}</strong> {storage.data.lastError}</span></div>}
      </Panel>
    </div>

    <Panel title={t('sys.footprint')} subtitle={t('sys.footprintSub')}>
      {self.error && !self.data
        ? <ErrorState title={t('sys.ownUsageUnavailable')} detail={self.error} onRetry={self.reload} />
        : self.data
          ? <div className="timeline-summary" style={{ marginBottom: 0 }}>
            <div className="timeline-stat"><span>{t('sys.cpu')}</span><strong>{self.data.cpuPercent.toFixed(2)}%</strong><small>{t('sys.ofOneCore')}</small></div>
            <div className="timeline-stat"><span>{t('sys.memory')}</span><strong>{formatBytes(self.data.memoryMb * 1024 * 1024)}</strong><small>{t('sys.workingSet')}</small></div>
            <div className="timeline-stat"><span>{t('sys.handles')}</span><strong>{self.data.handles}</strong><small>{t('sys.kernelObjects')}</small></div>
            <div className="timeline-stat"><span>{t('sys.goroutines')}</span><strong>{self.data.goroutines}</strong><small>{t('sys.liveThreads')}</small></div>
            <div className="timeline-stat"><span>{t('sys.queuedWrites')}</span><strong>{self.data.storeQueued}</strong><small>{t('sys.awaitingFlush')}</small></div>
          </div>
          : <LoadingState label={t('wsm.measuring')} />}
    </Panel>
  </div>
}

// ─── The eight pages ───────────────────────────────────────────────────────

type TabSpec = { id: string; labelKey: MessageKey }

const overviewTabs: TabSpec[] = [
  { id: 'dashboard', labelKey: 'tab.dashboard' },
  { id: 'health', labelKey: 'tab.health' },
  { id: 'cpu', labelKey: 'tab.cpu' },
  { id: 'memory', labelKey: 'tab.memory' },
  { id: 'storage', labelKey: 'tab.storage' },
  { id: 'processes', labelKey: 'tab.processes' },
]

const detectiveTabs: TabSpec[] = [
  { id: 'diagnosis', labelKey: 'tab.diagnosis' },
  { id: 'bottleneck', labelKey: 'tab.bottleneck' },
]

const appTabs: TabSpec[] = [
  { id: 'fingerprints', labelKey: 'tab.profiles' },
  { id: 'leaks', labelKey: 'tab.leaks' },
]

const thermalTabs: TabSpec[] = [
  { id: 'thermal', labelKey: 'tab.thermal' },
  { id: 'hardware', labelKey: 'tab.hardware' },
  { id: 'drivers', labelKey: 'tab.drivers' },
]

const networkTabs: TabSpec[] = [
  { id: 'analysis', labelKey: 'tab.analysis' },
  { id: 'traffic', labelKey: 'tab.traffic' },
]

const diagnosticsTabs: TabSpec[] = [
  { id: 'report', labelKey: 'tab.report' },
  { id: 'system', labelKey: 'tab.system' },
]

export interface WorkspaceProps {
  page: PageId
  tab: TabId
  data: PageData
  query: string
  appInfo: AppInfo | null
  theme: Theme
  setTheme: (theme: Theme) => void
  onNavigate: Navigate
  onSelectTab: (tab: TabId) => void
  onKill: (process: import('../types').ProcessInfo) => Promise<string>
  onRefresh: () => void
}

/** Wraps a page body with its tab bar. The bar only appears when a page really
 *  has more than one view. */
function TabbedPage({ tabs, active, onSelect, children }: { tabs: TabSpec[]; active: string; onSelect: (id: string) => void; children: React.ReactNode }) {
  const { t } = useI18n()
  return <>
    <TabBar tabs={tabs.map((entry) => ({ id: entry.id, label: t(entry.labelKey) }))} active={active} onSelect={onSelect} />
    <div className="page-stack">{children}</div>
  </>
}

export function WorkspacePage(props: WorkspaceProps) {
  const { t } = useI18n()
  const { page, tab, data, query, appInfo, theme, setTheme, onNavigate, onSelectTab, onKill, onRefresh } = props
  const dataSource = data.hardware?.dataSource || t('wsm.dataSourceFallback')

  switch (page) {
    case 'overview':
      return <TabbedPage tabs={overviewTabs} active={tab} onSelect={onSelectTab}>
        {tab === 'health' && <HealthPage onReport={() => onNavigate('diagnostics', 'report')} />}
        {tab === 'cpu' && <CpuPage data={data} />}
        {tab === 'memory' && <MemoryPage data={data} />}
        {tab === 'storage' && <StoragePage data={data} />}
        {tab === 'processes' && <ProcessPage data={data} query={query} onKill={onKill} onRefresh={onRefresh} />}
        {(tab === 'dashboard' || !overviewTabs.some((entry) => entry.id === tab)) &&
          <OverviewPage data={data} onNavigate={onNavigate} />}
      </TabbedPage>

    case 'detective':
      return <TabbedPage tabs={detectiveTabs} active={tab} onSelect={onSelectTab}>
        {(tab === 'bottleneck') ? <BottleneckPage /> : <DetectivePage />}
      </TabbedPage>

    case 'history':
      return <TimelinePage />

    case 'apps':
      return <TabbedPage tabs={appTabs} active={tab} onSelect={onSelectTab}>
        {(tab === 'leaks') ? <LeaksPage /> : <AppsPage />}
      </TabbedPage>

    case 'thermal':
      return <TabbedPage tabs={thermalTabs} active={tab} onSelect={onSelectTab}>
        {tab === 'hardware' ? <HardwarePage data={data} /> : tab === 'drivers' ? <DriversPanel /> : <ThermalPage />}
      </TabbedPage>

    case 'network':
      return <TabbedPage tabs={networkTabs} active={tab} onSelect={onSelectTab}>
        {(tab === 'traffic') ? <NetworkPage data={data} /> : <NetworkDetectivePage />}
      </TabbedPage>

    case 'profiles':
      return <ProfilesPage />

    case 'diagnostics':
      return <TabbedPage tabs={diagnosticsTabs} active={tab} onSelect={onSelectTab}>
        {(tab === 'system') ? <SystemInformationPanel data={data} appInfo={appInfo} /> : <ReportPage />}
      </TabbedPage>

    case 'analyzer':
      return <StorageAnalyzerPage data={data} />

    case 'automation':
      return <AutomationPage />

    case 'settings':
      return <SettingsPage theme={theme} setTheme={setTheme} onReload={onRefresh} appInfo={appInfo} dataSource={dataSource} />

    case 'about':
      return <AboutPage onNavigate={(id) => onNavigate(id)} appInfo={appInfo} dataSource={dataSource} />

    default:
      return <EmptyState title={t('app.pageNotFound')} detail={t('app.pageNotFoundDetail')} />
  }
}

/** Tab definitions live here so the layout and the page agree on the order and
 *  on which tab a page opens with. */
export const pageTabs: Partial<Record<PageId, TabSpec[]>> = {
  overview: overviewTabs,
  detective: detectiveTabs,
  apps: appTabs,
  thermal: thermalTabs,
  network: networkTabs,
  diagnostics: diagnosticsTabs,
}

/** The tab a page opens on when the URL does not name one. */
export function defaultTab(page: PageId): string {
  return pageTabs[page]?.[0]?.id ?? ''
}

/** Routes from earlier versions. Only the ids that no longer exist as pages need
 *  an entry: everything else is already a valid page id and lands on its first
 *  tab. */
export const legacyRoutes: Record<string, { page: PageId; tab: TabId }> = {
  dashboard: { page: 'overview', tab: 'dashboard' },
  cpu: { page: 'overview', tab: 'cpu' },
  memory: { page: 'overview', tab: 'memory' },
  storage: { page: 'overview', tab: 'storage' },
  processes: { page: 'overview', tab: 'processes' },
  health: { page: 'overview', tab: 'health' },
  hardware: { page: 'thermal', tab: 'hardware' },
  netdetective: { page: 'network', tab: 'analysis' },
  timeline: { page: 'history', tab: '' },
  leaks: { page: 'apps', tab: 'leaks' },
  bottleneck: { page: 'detective', tab: 'bottleneck' },
  report: { page: 'diagnostics', tab: 'report' },
}
