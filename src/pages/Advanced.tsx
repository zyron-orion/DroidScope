import { useEffect, useMemo, useState } from 'react'
import {
  Activity, AlertTriangle, ArrowDown, ArrowRight, ArrowUp, Brain, Check, CheckCircle2,
  Clock, Database, FileText, Gauge, HardDrive, Info, Layers, MemoryStick,
  Network, RotateCcw, Search, ShieldAlert, ShieldCheck, Sparkles,
  Thermometer, TrendingUp, Users, Zap,
} from 'lucide-react'
import type {
  AppProfile, BottleneckVerdict, Diagnosis, HealthReport, LeakReport,
  NetworkDetectivePayload, PerformanceProfile, ProfilePayload, ProfileOption,
  ReportOptions, ReportResult, ThermalState, TimelinePoint, TimelineStats,
} from '../types'
import { EmptyState, FindingCard, FirstLoad, Meter, Panel, ScoreRing, StatePill, UnsupportedState } from '../components/ui'
import { ScoreHistoryChart, StoredHistoryChart } from '../components/Charts'
import { usePolled } from '../hooks/usePolled'
import { backend } from '../services/backend'
import { formatBytes, formatRate } from '../services/format'
import { useI18n } from '../i18n'
import type { Translate } from '../i18n'

// ─── Shared helpers ────────────────────────────────────────────────────────

const dateTimeOf = (unixSeconds: number) =>
  unixSeconds > 0 ? new Date(unixSeconds * 1000).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }) : '—'

const minutesOf = (t: Translate, value: number) => value >= 90
  ? t('adv.duration.hours', { n: (value / 60).toFixed(1) })
  : t('adv.duration.minutes', { n: Math.round(value) })

const ageOf = (t: Translate, unixSeconds: number, now: number) => {
  if (!unixSeconds) return '—'
  const seconds = Math.max(0, now - unixSeconds)
  if (seconds < 60) return t('adv.age.seconds', { n: Math.round(seconds) })
  if (seconds < 3600) return t('adv.age.minutes', { n: Math.round(seconds / 60) })
  if (seconds < 86400) return t('adv.age.hours', { n: Math.round(seconds / 3600) })
  return t('adv.age.days', { n: Math.round(seconds / 86400) })
}

/** A counted noun. English needs a plural form, Persian does not; the number
 *  always arrives as a placeholder so it is printed with Latin digits. */
const counted = (t: Translate, n: number, one: string, many: string) => t(n === 1 ? one : many, { n })

/** Backend enums are shown as words. An unmapped value falls through as itself,
 *  so a new value from the engine still renders instead of disappearing. */
const confidenceKeys: Record<string, string> = {
  high: 'adv.confidence.high', medium: 'adv.confidence.medium', low: 'adv.confidence.low', none: 'adv.confidence.none',
}
const confidenceLabel = (t: Translate, value: string) => t(confidenceKeys[value] ?? value)

const pressureKeys: Record<string, string> = {
  cool: 'adv.pressure.cool', warm: 'adv.pressure.warm', hot: 'adv.pressure.hot',
  critical: 'adv.pressure.critical', unknown: 'adv.pressure.unknown',
}
const pressureLabel = (t: Translate, value: string) => t(pressureKeys[value] ?? value)

const gradeKeys: Record<string, string> = {
  Excellent: 'adv.grade.excellent', Good: 'adv.grade.good', Fair: 'adv.grade.fair',
  Poor: 'adv.grade.poor', Critical: 'adv.grade.critical', Unavailable: 'adv.grade.unavailable',
}
const gradeLabel = (t: Translate, value: string) => t(gradeKeys[value] ?? value)

const trendKeys: Record<string, string> = {
  rising: 'adv.trend.rising', falling: 'adv.trend.falling', steady: 'adv.trend.steady', new: 'adv.trend.new',
}
const trendLabel = (t: Translate, value: string) => t(trendKeys[value] ?? value)

// The engine classifies an application into one of these roles and sends the
// identifier; the label itself is translated here.
const categoryKeys: Record<string, string> = {
  Browser: 'adv.apps.category.browser', Development: 'adv.apps.category.development',
  Runtime: 'adv.apps.category.runtime', Game: 'adv.apps.category.game',
  Media: 'adv.apps.category.media', Communication: 'adv.apps.category.communication',
  Security: 'adv.apps.category.security', Windows: 'adv.apps.category.windows',
  Application: 'adv.apps.category.application',
}
const categoryLabel = (t: Translate, value: string) => categoryKeys[value] ? t(categoryKeys[value]) : value

// TCP states come from the kernel as fixed English identifiers; the table shows
// a translated label with the same meaning.
const tcpStateKeys: Record<string, string> = {
  Established: 'adv.network.state.established', Listen: 'adv.network.state.listen',
  Listening: 'adv.network.state.listen', SynSent: 'adv.network.state.synSent',
  SynRecv: 'adv.network.state.synRecv', FinWait1: 'adv.network.state.finWait1',
  FinWait2: 'adv.network.state.finWait2', TimeWait: 'adv.network.state.timeWait',
  CloseWait: 'adv.network.state.closeWait', LastAck: 'adv.network.state.lastAck',
  Closing: 'adv.network.state.closing', Closed: 'adv.network.state.closed',
  DeleteTCB: 'adv.network.state.deleteTcb', Unknown: 'adv.network.state.unknown',
}
const tcpStateLabel = (t: Translate, value: string) => tcpStateKeys[value] ? t(tcpStateKeys[value]) : value

/** The latency source is either "Gateway <address>", a bare address, or
 *  "unreachable" — the first is our own word, the rest are data. */
const latencySourceLabel = (t: Translate, value: string) => {
  if (!value) return t('adv.network.notMeasured')
  if (value === 'unreachable') return t('adv.network.unreachable')
  if (value.startsWith('Gateway ')) return t('adv.network.viaGateway', { address: value.slice('Gateway '.length) })
  return value
}

const sensorKindKeys: Record<string, string> = {
  cpu: 'adv.sensorKind.cpu', gpu: 'adv.sensorKind.gpu', storage: 'adv.sensorKind.storage',
  motherboard: 'adv.sensorKind.motherboard', fan: 'adv.sensorKind.fan',
}
const sensorKindLabel = (t: Translate, value: string) => t(sensorKindKeys[value] ?? value)

/** A tiny inline sparkline. Values are real samples; a flat series draws flat. */
function Spark({ values, color = '#318dff' }: { values: number[]; color?: string }) {
  if (values.length < 2) return <svg className="app-spark" viewBox="0 0 100 34" aria-hidden="true" />
  const max = Math.max(...values, 1)
  const min = Math.min(...values)
  const span = Math.max(1, max - min)
  const points = values.map((value, index) =>
    `${(index / (values.length - 1)) * 100},${32 - ((value - min) / span) * 26}`).join(' ')
  return <svg className="app-spark" viewBox="0 0 100 34" preserveAspectRatio="none" aria-hidden="true">
    <polyline points={points} stroke={color} />
  </svg>
}

/** The list of findings every engine returns, with its own empty state. */
function FindingList({ findings, emptyTitle, emptyDetail }: { findings: Diagnosis['findings']; emptyTitle: string; emptyDetail: string }) {
  const list = findings ?? []
  if (!list.length) return <EmptyState title={emptyTitle} detail={emptyDetail} />
  return <div className="finding-list">{list.map((finding, index) => <FindingCard key={`${finding.title}-${index}`} finding={finding} />)}</div>
}

// ─── 1. System Detective ───────────────────────────────────────────────────

export function DetectivePage() {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled<Diagnosis>(() => backend.diagnosis(), 5000)
  const [now, setNow] = useState(() => Date.now() / 1000)

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now() / 1000), 10000)
    return () => window.clearInterval(timer)
  }, [])

  if (!data) return <FirstLoad
    title={t('adv.detective.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.detective.noDiagnosis')}
    emptyDetail={t('adv.detective.noDiagnosisDetail')}
  />

  const critical = (data.findings ?? []).filter((finding) => finding.severity === 'critical').length
  const warnings = (data.findings ?? []).filter((finding) => finding.severity === 'warning').length
  const notices = (data.findings ?? []).filter((finding) => finding.severity === 'notice').length

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className={`metric-icon ${data.healthy ? 'green' : 'red'}`}>{data.healthy ? <CheckCircle2 size={20} /> : <ShieldAlert size={20} />}</span><div><span>{t('adv.detective.overallVerdict')}</span><strong className="health-value">{data.healthy ? t('adv.detective.healthy') : t('adv.detective.needsAttention')}</strong><em>{t('adv.detective.evaluated', { age: ageOf(t, data.at, now) })}</em></div></div>
      <div className="metric-card"><span className="metric-icon red"><AlertTriangle size={20} /></span><div><span>{t('adv.detective.critical')}</span><strong>{critical}</strong><em>{t('adv.detective.criticalCaption')}</em></div></div>
      <div className="metric-card"><span className="metric-icon amber"><Info size={20} /></span><div><span>{t('adv.detective.warningsNotices')}</span><strong>{warnings + notices}</strong><em>{t('adv.detective.warningCount', { warnings, notices })}</em></div></div>
      <div className="metric-card"><span className="metric-icon blue"><Layers size={20} /></span><div><span>{t('adv.detective.rulesEvaluated')}</span><strong>{data.rulesRun}</strong><em>{t('adv.detective.rulesFired', { n: data.rulesFired })}</em></div></div>
    </div>

    <Panel title={t('adv.detective.panelTitle')} subtitle={t('adv.detective.panelSubtitle')} action={<StatePill state="info">{t('adv.detective.runsEvery', { n: 10 })}</StatePill>}>
      <div className="verdict-banner">
        <span className={`verdict-icon ${data.healthy ? 'verdict-icon-clear' : ''}`}>{data.healthy ? <Check size={20} /> : <AlertTriangle size={20} />}</span>
        <div className="verdict-copy">
          <h3>{data.headline || t('adv.detective.noVerdict')}</h3>
          <p>{data.summary || t('adv.detective.noSummary')}</p>
        </div>
      </div>
    </Panel>

    <Panel title={t('adv.detective.findings')} subtitle={t('adv.detective.findingsSubtitle')}>
      <FindingList findings={data.findings} emptyTitle={t('adv.detective.nothingToReport')} emptyDetail={t('adv.detective.nothingToReportDetail')} />
    </Panel>

    <div className="inline-notice"><ShieldCheck size={16} /><span><strong>{t('adv.detective.howItWorksTitle')}</strong> {t('adv.detective.howItWorks')}</span></div>
  </div>
}

// ─── 2. Performance Timeline ───────────────────────────────────────────────

const timelineRanges = ['15m', '1h', '6h', '24h', '7d', '30d'] as const

export function TimelinePage() {
  const { t } = useI18n()
  const [range, setRange] = useState<string>('1h')
  const [now, setNow] = useState(() => Date.now() / 1000)
  const [clearing, setClearing] = useState(false)
  const [notice, setNotice] = useState('')

  const points = usePolled<TimelinePoint[]>(() => backend.timeline(range), 5000)
  const stats = usePolled<TimelineStats>(() => backend.timelineStats(), 5000)

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now() / 1000), 15000)
    return () => window.clearInterval(timer)
  }, [])

  const clear = async () => {
    setClearing(true)
    const message = await backend.clearHistory()
    setClearing(false)
    setNotice(message || t('adv.timeline.deleted'))
    points.reload()
    stats.reload()
  }

  const list = points.data ?? []
  const summary = useMemo(() => {
    if (!list.length) return null
    const average = (key: 'cpu' | 'memory' | 'disk') => list.reduce((sum, point) => sum + point[key], 0) / list.length
    const peak = (key: 'cpu' | 'memory' | 'disk') => Math.max(...list.map((point) => point[key]))
    return { cpu: average('cpu'), cpuPeak: peak('cpu'), memory: average('memory'), memoryPeak: peak('memory'), disk: average('disk'), diskPeak: peak('disk') }
  }, [list])

  const info = stats.data

  // How much wall time the stored samples actually span. The backend sends a
  // sentence describing this, which belongs in the small print rather than in a
  // large number slot.
  const spanLabel = (() => {
    if (!info?.oldestAt || !info?.newestAt) return '—'
    const seconds = Math.max(0, info.newestAt - info.oldestAt)
    if (seconds < 90) return t('adv.duration.seconds', { n: Math.round(seconds) })
    if (seconds < 5400) return t('adv.duration.minutes', { n: Math.round(seconds / 60) })
    if (seconds < 172800) return t('adv.duration.hours', { n: (seconds / 3600).toFixed(1) })
    return t('adv.duration.days', { n: Math.round(seconds / 86400) })
  })()

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><Database size={20} /></span><div><span>{t('adv.timeline.samplesStored')}</span><strong>{info ? info.sampleCount.toLocaleString('en-US') : '—'}</strong><em>{info?.hourlyCount ? t('adv.timeline.hourlyBuckets', { n: info.hourlyCount.toLocaleString('en-US') }) : t('adv.timeline.noHourly')}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><HardDrive size={20} /></span><div><span>{t('adv.timeline.databaseSize')}</span><strong>{info ? formatBytes(info.sizeBytes) : '—'}</strong><em>{info?.retention || t('adv.timeline.retentionUnavailable')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Clock size={20} /></span><div><span>{t('adv.timeline.coverage')}</span><strong>{spanLabel}</strong><em>{info?.coverage || t('adv.timeline.noHistory')}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><Activity size={20} /></span><div><span>{t('adv.timeline.latestSample')}</span><strong>{info?.newestAt ? ageOf(t, info.newestAt, now) : '—'}</strong><em>{t('adv.timeline.writtenOncePerSecond')}</em></div></div>
    </div>

    <Panel title={t('adv.timeline.storedHistory')} subtitle={t('adv.timeline.storedHistorySubtitle')} action={<div className="range-switch">{timelineRanges.map((item) => <button key={item} onClick={() => setRange(item)} className={range === item ? 'selected' : ''}>{item}</button>)}</div>}>
      {summary && <div className="timeline-summary">
        <div className="timeline-stat"><span>{t('adv.metric.cpuAverage')}</span><strong>{summary.cpu.toFixed(1)}%</strong><small>{t('adv.metric.peak', { n: summary.cpuPeak.toFixed(0) })}</small></div>
        <div className="timeline-stat"><span>{t('adv.metric.memoryAverage')}</span><strong>{summary.memory.toFixed(1)}%</strong><small>{t('adv.metric.peak', { n: summary.memoryPeak.toFixed(0) })}</small></div>
        <div className="timeline-stat"><span>{t('adv.metric.diskAverage')}</span><strong>{summary.disk.toFixed(1)}%</strong><small>{t('adv.metric.peak', { n: summary.diskPeak.toFixed(0) })}</small></div>
        <div className="timeline-stat"><span>{t('adv.timeline.buckets')}</span><strong>{list.length}</strong><small>{t('adv.timeline.samples', { n: list.reduce((sum, point) => sum + point.samples, 0).toLocaleString('en-US') })}</small></div>
      </div>}

      {list.length ? <StoredHistoryChart data={list} /> : <EmptyState title={t('adv.timeline.emptyTitle')} detail={info?.path ? t('adv.timeline.emptyDetailPath', { path: info.path }) : t('adv.timeline.emptyDetailNoPath')} />}

      {info?.lastError && <div className="inline-notice" style={{ marginTop: 11 }}><AlertTriangle size={16} /><span><strong>{t('adv.timeline.storageProblem')}</strong> {info.lastError}</span></div>}
    </Panel>

    <div className="two-col-grid">
      <Panel title={t('adv.timeline.storageLocation')} subtitle={t('adv.timeline.storageLocationSubtitle')}><div className="info-list">
        <div><span>{t('adv.timeline.databaseFile')}</span><strong style={{ wordBreak: 'break-all', textAlign: 'right' }}>{info?.path || t('adv.common.notAvailable')}</strong></div>
        <div><span>{t('adv.timeline.retention')}</span><strong>{info?.retention || '—'}</strong></div>
        <div><span>{t('adv.timeline.newestSample')}</span><strong>{info?.newestAt ? dateTimeOf(info.newestAt) : '—'}</strong></div>
        <div><span>{t('adv.timeline.oldestSample')}</span><strong>{info?.oldestAt ? dateTimeOf(info.oldestAt) : '—'}</strong></div>
      </div></Panel>
      <Panel title={t('adv.timeline.clearHistory')} subtitle={t('adv.timeline.clearHistorySubtitle')}>
        <p style={{ margin: '0 0 4px', color: 'var(--muted)', fontSize: 10, lineHeight: 1.6 }}>{t('adv.timeline.clearWarning')}</p>
        <button className="secondary-button" onClick={() => void clear()} disabled={clearing}><RotateCcw size={15} /> {clearing ? t('adv.timeline.clearing') : t('adv.timeline.deleteHistory')}</button>
        {notice && <div className="inline-notice" style={{ marginTop: 11 }}><Check size={16} /><span>{notice}</span></div>}
      </Panel>
    </div>
  </div>
}

// ─── 3. App Behavior Fingerprint ───────────────────────────────────────────

const trendTone: Record<string, 'ok' | 'warn' | 'off' | 'info'> = {
  rising: 'warn', falling: 'ok', steady: 'off', new: 'info',
}

export function AppsPage() {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled(() => backend.fingerprints(), 15000)
  const [now, setNow] = useState(() => Date.now() / 1000)
  const [search, setSearch] = useState('')

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now() / 1000), 15000)
    return () => window.clearInterval(timer)
  }, [])

  const apps = useMemo(() => {
    const list = data?.apps ?? []
    const term = search.trim().toLowerCase()
    return term ? list.filter((app) => app.name.includes(term) || app.category.toLowerCase().includes(term)) : list
  }, [data, search])

  if (!data) return <FirstLoad
    title={t('adv.apps.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.apps.noProfilesYet')}
    emptyDetail={t('adv.apps.noProfilesDetail')}
  />

  const running = (data.apps ?? []).filter((app) => app.running).length
  const heaviest = [...(data.apps ?? [])].sort((a, b) => b.memPeak - a.memPeak)[0]

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><Users size={20} /></span><div><span>{t('adv.apps.profiled')}</span><strong>{data.tracked}</strong><em>{t('adv.apps.runningNow', { n: running })}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><MemoryStick size={20} /></span><div><span>{t('adv.apps.heaviestPeak')}</span><strong>{heaviest ? formatBytes(heaviest.memPeak * 1024 * 1024) : '—'}</strong><em>{heaviest?.name ?? t('adv.apps.noDataYet')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Clock size={20} /></span><div><span>{t('adv.apps.observationWindow')}</span><strong>{data.windowHours} <small>{t('adv.unit.hours')}</small></strong><em>{t('adv.apps.sampledEvery', { n: 30 })}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><TrendingUp size={20} /></span><div><span>{t('adv.apps.trendingUp')}</span><strong>{(data.apps ?? []).filter((app) => app.trend === 'rising').length}</strong><em>{t('adv.apps.memoryGrew')}</em></div></div>
    </div>

    <Panel title={t('adv.apps.title')} subtitle={data.note} action={<label className="panel-search"><Search size={14} /><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('adv.apps.filterPlaceholder')} aria-label={t('adv.apps.filterAria')} /></label>}>
      {apps.length ? <div className="app-grid">{apps.map((app) => <AppCard key={app.name} app={app} now={now} />)}</div> : <EmptyState title={search ? t('adv.apps.noMatch') : t('adv.apps.noProfilesRecorded')} detail={search ? t('adv.apps.clearFilterDetail') : t('adv.apps.profileAppearsDetail')} />}
    </Panel>
  </div>
}

function AppCard({ app, now }: { app: AppProfile; now: number }) {
  const { t } = useI18n()
  const history = app.history ?? []
  const memorySeries = history.map((sample) => sample.memory)
  const growth = app.memLast - app.memFirst

  return <article className="app-card">
    <div className="app-card-head">
      <div style={{ minWidth: 0 }}>
        <strong>{app.name}</strong>
        <small>{categoryLabel(t, app.category)} · {t('adv.apps.seen', { age: ageOf(t, app.lastSeen, now) })}</small>
      </div>
      <StatePill state={app.running ? 'ok' : 'off'}>{app.running ? t('adv.apps.running') : t('adv.apps.idle')}</StatePill>
    </div>

    <div className="app-metrics">
      <div className="app-metric"><span>{t('adv.metric.cpuAverage')}</span><strong>{app.cpuAvg.toFixed(1)}%</strong></div>
      <div className="app-metric"><span>{t('adv.metric.cpuPeak')}</span><strong>{app.cpuPeak.toFixed(0)}%</strong></div>
      <div className="app-metric"><span>{t('adv.metric.memoryAverage')}</span><strong>{formatBytes(app.memAvg * 1024 * 1024)}</strong></div>
      <div className="app-metric"><span>{t('adv.metric.memoryPeak')}</span><strong>{formatBytes(app.memPeak * 1024 * 1024)}</strong></div>
    </div>

    <Spark values={memorySeries} color={app.trend === 'rising' ? '#ffb040' : '#318dff'} />

    <div className="profile-options" style={{ marginTop: 4 }}>
      <div className="profile-option"><span>{t('adv.apps.samples')}</span><b>{app.samples} · {counted(t, app.runs, 'adv.apps.runOne', 'adv.apps.runMany')}</b></div>
      <div className="profile-option"><span>{t('adv.apps.memoryChange')}</span><b>{growth >= 0 ? '+' : ''}{growth.toFixed(0)} MB</b></div>
      {(app.diskRead > 0 || app.diskWrite > 0) && <div className="profile-option"><span>{t('adv.apps.diskIo')}</span><b>{formatBytes(app.diskRead)} / {formatBytes(app.diskWrite)}</b></div>}
      <div className="profile-option"><span>{t('adv.apps.trend')}</span><StatePill state={trendTone[app.trend] ?? 'off'}>{trendLabel(t, app.trend)}</StatePill></div>
    </div>
  </article>
}

// ─── 4. Thermal Intelligence ───────────────────────────────────────────────

const pressureTone: Record<string, 'ok' | 'warn' | 'off' | 'info'> = {
  cool: 'ok', warm: 'info', hot: 'warn', critical: 'warn', unknown: 'off',
}

export function ThermalPage() {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled<ThermalState>(() => backend.thermal(), 10000)

  if (!data) return <FirstLoad
    title={t('adv.thermal.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.thermal.noData')}
    emptyDetail={t('adv.thermal.noDataDetail')}
  />

  const sensors = data.sensors ?? []
  const attempts = data.sourcesTried ?? []
  const responded = attempts.filter((attempt) => attempt.ok).length

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className={`metric-icon ${data.available ? 'green' : 'amber'}`}><Thermometer size={20} /></span><div><span>{t('adv.thermal.cpuTemp')}</span><strong>{data.cpuTemp === null ? '—' : `${Math.round(data.cpuTemp)}`}<small>{data.cpuTemp === null ? '' : ' °C'}</small></strong><em>{data.availability || t('adv.thermal.noSensorResponded')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Zap size={20} /></span><div><span>{t('adv.thermal.peakTemp')}</span><strong>{data.peakTemp === null ? '—' : `${Math.round(data.peakTemp)}`}<small>{data.peakTemp === null ? '' : ' °C'}</small></strong><em>{t('adv.thermal.acrossSensors')}</em></div></div>
      <div className="metric-card"><span className="metric-icon blue"><Gauge size={20} /></span><div><span>{t('adv.thermal.pressure')}</span><strong className="health-value" style={{ textTransform: 'capitalize' }}>{pressureLabel(t, data.pressure)}</strong><em><StatePill state={pressureTone[data.pressure] ?? 'off'}>{data.pressureScore}/100</StatePill></em></div></div>
      <div className="metric-card"><span className={`metric-icon ${data.throttling ? 'red' : 'green'}`}>{data.throttling ? <AlertTriangle size={20} /> : <ShieldCheck size={20} />}</span><div><span>{t('adv.thermal.throttling')}</span><strong className="health-value">{data.throttling ? t('adv.thermal.detected') : t('adv.thermal.notDetected')}</strong><em>{data.throttleNote || t('adv.thermal.clockStays')}</em></div></div>
    </div>

    <Panel title={t('adv.thermal.sensors')} subtitle={data.available ? t('adv.thermal.sensorSubtitle', { readings: counted(t, sensors.length, 'adv.thermal.readingOne', 'adv.thermal.readingMany'), sources: counted(t, responded, 'adv.thermal.sourceOne', 'adv.thermal.sourceMany') }) : t('adv.thermal.sensorSubtitleNone')}>
      {sensors.length ? <div className="table-wrap"><table className="data-table sensor-table"><thead><tr><th>{t('adv.thermal.colSensor')}</th><th>{t('adv.thermal.colKind')}</th><th>{t('adv.thermal.colReading')}</th><th>{t('adv.thermal.colSource')}</th><th>{t('adv.thermal.colLimits')}</th></tr></thead><tbody>
        {sensors.map((sensor, index) => <tr key={`${sensor.label}-${index}`}>
          <td><strong className="process-name">{sensor.label}</strong></td>
          <td>{sensorKindLabel(t, sensor.kind)}</td>
          <td>{sensor.value.toFixed(1)} <span className="sensor-unit">{sensor.unit}</span></td>
          <td>{sensor.source}</td>
          <td>{sensor.critical !== null ? t('adv.thermal.limitCritical', { n: sensor.critical.toFixed(0), unit: sensor.unit }) : sensor.max !== null ? t('adv.thermal.limitMax', { n: sensor.max.toFixed(0), unit: sensor.unit }) : '—'}</td>
        </tr>)}
      </tbody></table></div> : <UnsupportedState
        title={t('adv.thermal.noSensorResponded')}
        detail={t('adv.thermal.unsupportedDetail')}
        hint={t('adv.thermal.unsupportedHint')}
      />}

      <div className="source-log">
        <div className="source-log-head"><span>{t('adv.thermal.sourcesProbed')}</span><span>{t('adv.thermal.respondedOf', { responded, total: attempts.length })}</span></div>
        <ul>{attempts.map((attempt, index) => <li key={`${attempt.name}-${index}`}>
          <span className={`source-dot ${attempt.ok ? 'source-dot-on' : ''}`} />
          <b>{attempt.name}</b>
          <em>{attempt.ok ? counted(t, attempt.count, 'adv.thermal.readingOne', 'adv.thermal.readingMany') : attempt.message || t('adv.common.noData')}</em>
        </li>)}</ul>
      </div>
    </Panel>

    <div className="two-col-grid">
      <Panel title={t('adv.thermal.findings')} subtitle={t('adv.thermal.findingsSubtitle')}>
        <FindingList findings={data.findings} emptyTitle={t('adv.thermal.nothingThermal')} emptyDetail={data.available ? t('adv.thermal.nothingThermalDetail') : t('adv.thermal.nothingThermalDetailNoSensor')} />
      </Panel>
      <Panel title={t('adv.thermal.whyTitle')} subtitle={t('adv.thermal.whySubtitle')}>
        <p style={{ margin: 0, color: 'var(--muted)', fontSize: 10, lineHeight: 1.65 }}>{t('adv.thermal.whyBody')}</p>
        <div className="info-list" style={{ marginTop: 8 }}>
          <div><span>{t('adv.thermal.readingsAvailable')}</span><strong>{data.available ? t('adv.thermal.yes') : t('adv.thermal.no')}</strong></div>
          <div><span>{t('adv.thermal.updateInterval')}</span><strong>{t('adv.thermal.everySeconds', { n: 15 })}</strong></div>
          <div><span>{t('adv.thermal.historyKept')}</span><strong>{t('adv.thermal.points', { n: (data.history ?? []).length })}</strong></div>
        </div>
      </Panel>
    </div>
  </div>
}

// ─── 5. Network Detective ──────────────────────────────────────────────────

export function NetworkDetectivePage() {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled<NetworkDetectivePayload>(() => backend.networkDetail(), 5000)
  const [filter, setFilter] = useState<'all' | 'established' | 'listening'>('all')
  const [search, setSearch] = useState('')

  const connections = useMemo(() => {
    const list = data?.connections ?? []
    const term = search.trim().toLowerCase()
    return list.filter((entry) => {
      if (filter === 'established' && entry.state !== 'Established') return false
      if (filter === 'listening' && entry.state !== 'Listen') return false
      if (!term) return true
      return entry.processName.toLowerCase().includes(term) || entry.remoteAddr.includes(term) || entry.localAddr.includes(term)
    })
  }, [data, filter, search])

  if (!data) return <FirstLoad
    title={t('adv.network.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.network.noData')}
    emptyDetail={t('adv.network.noDataDetail')}
  />

  const download = formatRate(data.downloadBps)
  const upload = formatRate(data.uploadBps)
  const apps = data.apps ?? []

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><ArrowDown size={20} /></span><div><span>{t('adv.network.download')}</span><strong>{download.value} <small>{download.unit}</small></strong><em>{data.activeAdapter || t('adv.network.noAdapter')}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><ArrowUp size={20} /></span><div><span>{t('adv.network.upload')}</span><strong>{upload.value} <small>{upload.unit}</small></strong><em>{t('adv.network.sentSinceBoot', { amount: formatBytes(data.totalSent) })}</em></div></div>      <div className="metric-card"><span className="metric-icon teal"><Network size={20} /></span><div><span>{t('adv.network.tcpEndpoints')}</span><strong>{data.connectionCount}</strong><em>{t('adv.network.establishedListening', { established: data.established, listening: data.listening })}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><Gauge size={20} /></span><div><span>{t('adv.network.latency')}</span><strong>{data.latencyMs === null ? '—' : Math.round(data.latencyMs)} <small>ms</small></strong><em>{latencySourceLabel(t, data.latencySource)}</em></div></div>
    </div>

    <Panel title={t('adv.network.usageTitle')} subtitle={t('adv.network.usageSubtitle')}>
      {apps.length ? <div className="table-wrap"><table className="data-table"><thead><tr><th>{t('adv.network.colApp')}</th><th>{t('adv.network.colPid')}</th><th>{t('adv.network.colSockets')}</th><th>{t('adv.network.colShare')}</th><th>{t('adv.network.colDownload')}</th><th>{t('adv.network.colUpload')}</th></tr></thead><tbody>
        {apps.map((app) => <tr key={`${app.name}-${app.pid}`}>
          <td><strong className="process-name">{app.name}</strong></td>
          <td>{app.pid}</td>
          <td>{app.conns}</td>
          <td><div className="mini-progress" style={{ minWidth: 74 }}><i style={{ width: `${Math.min(100, app.share)}%` }} /></div><span style={{ marginLeft: 7, fontSize: 9, color: 'var(--muted)' }}>{app.share.toFixed(0)}%</span></td>
          <td>{formatRate(app.recvBps).value} {formatRate(app.recvBps).unit}</td>
          <td>{formatRate(app.sendBps).value} {formatRate(app.sendBps).unit}</td>
        </tr>)}
      </tbody></table></div> : <EmptyState title={t('adv.network.noSocketTitle')} detail={t('adv.network.noSocketDetail')} />}
      <div className="inline-notice" style={{ marginTop: 11 }}><Info size={16} /><span><strong>{t('adv.network.estimateTitle')}</strong> {data.perProcessNote}</span></div>
    </Panel>

    <Panel title={t('adv.network.connectionTable')} subtitle={data.connectionsNote} action={<div className="panel-action-buttons"><select className="filter-select" value={filter} onChange={(event) => setFilter(event.target.value as typeof filter)} aria-label={t('adv.network.filterByState')}><option value="all">{t('adv.network.allStates')}</option><option value="established">{t('adv.network.optEstablished')}</option><option value="listening">{t('adv.network.optListening')}</option></select></div>}>
      <div className="table-toolbar"><label className="table-search"><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('adv.network.filterPlaceholder')} aria-label={t('adv.network.filterAria')} /></label><span className="result-count">{t('adv.network.endpoints', { n: connections.length, total: data.connectionCount })}</span></div>
      {connections.length ? <div className="table-wrap" style={{ maxHeight: 420, overflowY: 'auto' }}><table className="data-table conn-table"><thead><tr><th>{t('adv.network.colProcess')}</th><th>{t('adv.network.colPid')}</th><th>{t('adv.network.colProtocol')}</th><th>{t('adv.network.colLocal')}</th><th>{t('adv.network.colRemote')}</th><th>{t('adv.network.colState')}</th></tr></thead><tbody>
        {connections.slice(0, 300).map((entry, index) => <tr key={`${entry.localPort}-${entry.remotePort}-${index}`}>
          <td className="conn-name" title={entry.processName}><strong className="process-name">{entry.processName || t('adv.network.system')}</strong></td>
          <td>{entry.pid || '—'}</td>
          <td>{entry.protocol}</td>
          <td className="conn-addr">{entry.localAddr}:{entry.localPort}</td>
          <td className="conn-addr">{entry.remoteAddr ? `${entry.remoteAddr}:${entry.remotePort}` : '—'}</td>
          <td><span className={stateClass(entry.state)}>{tcpStateLabel(t, entry.state)}</span></td>
        </tr>)}
      </tbody></table></div> : <EmptyState title={t('adv.network.noMatch')} detail={t('adv.network.noMatchDetail')} />}
      {connections.length > 300 && <p style={{ margin: '8px 0 0', color: 'var(--muted-2)', fontSize: 9 }}>{t('adv.network.showingFirst', { shown: 300, total: connections.length })}</p>}
    </Panel>

    <Panel title={t('adv.network.findings')}>
      <FindingList findings={data.findings} emptyTitle={t('adv.network.nothingUnusual')} emptyDetail={t('adv.network.nothingUnusualDetail')} />
    </Panel>
  </div>
}

function stateClass(state: string) {
  if (state === 'Established') return 'state-established'
  if (state === 'Listen') return 'state-listen'
  if (state.startsWith('Time') || state === 'CloseWait') return 'state-timewait'
  return 'state-closed'
}

// ─── 6. Bottleneck Detector ────────────────────────────────────────────────

export function BottleneckPage() {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled<BottleneckVerdict>(() => backend.bottleneck(), 5000)

  if (!data) return <FirstLoad
    title={t('adv.bottleneck.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.bottleneck.collecting')}
    emptyDetail={t('adv.bottleneck.collectingDetail', { n: 15 })}
  />

  const signals = data.signals ?? []
  const primary = signals.find((signal) => signal.name === data.primary)
  const clear = data.primary === 'none' || data.primary === 'unknown'

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className={`metric-icon ${clear ? 'green' : 'amber'}`}>{clear ? <CheckCircle2 size={20} /> : <AlertTriangle size={20} />}</span><div><span>{t('adv.bottleneck.limitingFactor')}</span><strong className="health-value">{clear ? t('adv.bottleneck.none') : data.primary}</strong><em>{data.primaryNote || t('adv.bottleneck.noSaturated')}</em></div></div>
      <div className="metric-card"><span className="metric-icon blue"><Gauge size={20} /></span><div><span>{t('adv.bottleneck.confidence')}</span><strong className="health-value" style={{ textTransform: 'capitalize' }}>{confidenceLabel(t, data.confidence)}</strong><em>{t('adv.bottleneck.confidenceCaption', { n: data.samplesUsed, window: data.windowSec })}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><Layers size={20} /></span><div><span>{t('adv.bottleneck.pattern')}</span><strong className="health-value">{data.combination ? t('adv.bottleneck.combined') : clear ? t('adv.bottleneck.balanced') : t('adv.bottleneck.single')}</strong><em>{data.combination ? t('adv.bottleneck.moreThanOne') : t('adv.bottleneck.oneDominant')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Activity size={20} /></span><div><span>{t('adv.bottleneck.signalsMeasured')}</span><strong>{signals.filter((signal) => signal.available).length} <small>/ {signals.length}</small></strong><em>{t('adv.bottleneck.unavailableExcluded')}</em></div></div>
    </div>

    <Panel title={t('adv.bottleneck.verdict')} subtitle={t('adv.bottleneck.verdictSubtitle')}>
      <div className="verdict-banner">
        <span className={`verdict-icon ${clear ? 'verdict-icon-clear' : ''}`}>{clear ? <Check size={20} /> : <Zap size={20} />}</span>
        <div className="verdict-copy">
          <h3>{clear ? t('adv.bottleneck.noBottleneck') : t('adv.bottleneck.isLimiting', { factor: data.primary })}</h3>
          <p>{data.explanation || t('adv.bottleneck.noExplanation')}</p>
          {(data.advice ?? []).length > 0 && <ul className="advice-list">{(data.advice ?? []).map((item, index) => <li key={`${item}-${index}`}>{item}</li>)}</ul>}
        </div>
      </div>
    </Panel>

    <Panel title={t('adv.bottleneck.subsystemPressure')} subtitle={t('adv.bottleneck.subsystemPressureSubtitle')}>
      <div className="signal-grid">
        {signals.map((signal) => <article key={signal.name} className={`signal-card ${signal.name === data.primary ? 'signal-card-primary' : ''}`}>
          <div className="signal-top">
            <span>{signal.name}</span>
            {signal.available ? (signal.name === data.primary && !clear ? <StatePill state="warn">{t('adv.bottleneck.limiting')}</StatePill> : <StatePill state="ok">{t('adv.bottleneck.measured')}</StatePill>) : <StatePill state="off">{t('adv.bottleneck.unavailable')}</StatePill>}
          </div>
          <div className="signal-value">{signal.available ? signal.value.toFixed(signal.unit === '%' ? 0 : 1) : '—'}<small>{signal.available ? signal.unit : ''}</small></div>
          {signal.available && <div style={{ marginTop: 8 }}><Meter value={signal.pressure} label={t('adv.bottleneck.pressure')} tone={signal.name === data.primary && !clear ? 'amber' : 'blue'} /></div>}
          <p className="signal-detail">{signal.detail}</p>
        </article>)}
      </div>
    </Panel>

    {primary && <Panel title={t('adv.bottleneck.why', { name: primary.name })} subtitle={t('adv.bottleneck.whySubtitle')}>
      <div className="info-list">{(primary.evidence ?? []).map((item, index) => <div key={`${item}-${index}`}><span>{t('adv.bottleneck.measurement')}</span><strong>{item}</strong></div>)}</div>
      {!(primary.evidence ?? []).length && <EmptyState title={t('adv.bottleneck.noEvidence')} detail={t('adv.bottleneck.noEvidenceDetail')} />}
    </Panel>}

    <div className="inline-notice"><Info size={16} /><span><strong>{t('adv.bottleneck.gpuTitle')}</strong> {t('adv.bottleneck.gpuBody')}</span></div>
  </div>
}

// ─── 7. Resource Leak Watcher ──────────────────────────────────────────────

export function LeaksPage() {
  const { t } = useI18n()
  const { data, loading, error, reload, set } = usePolled<LeakReport>(() => backend.leaks(), 20000)
  const [busy, setBusy] = useState(false)
  const [threshold, setThreshold] = useState('')

  useEffect(() => {
    if (data && threshold === '') setThreshold(String(data.thresholdMb))
  }, [data, threshold])

  if (!data) return <FirstLoad
    title={t('adv.leaks.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.leaks.noAnalysis')}
    emptyDetail={t('adv.leaks.noAnalysisDetail')}
  />

  const suspects = data.suspects ?? []

  const toggle = async () => {
    setBusy(true)
    try { set(await backend.setLeakTracking(!data.enabled)) } finally { setBusy(false) }
  }

  const applyThreshold = async () => {
    const value = Number(threshold)
    if (!Number.isFinite(value) || value <= 0) return
    setBusy(true)
    try { set(await backend.setLeakThreshold(value)) } finally { setBusy(false) }
  }

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className={`metric-icon ${suspects.length ? 'amber' : 'green'}`}>{suspects.length ? <AlertTriangle size={20} /> : <ShieldCheck size={20} />}</span><div><span>{t('adv.leaks.possibleLeaks')}</span><strong>{suspects.length}</strong><em>{t('adv.leaks.steadyGrowth')}</em></div></div>
      <div className="metric-card"><span className="metric-icon blue"><Users size={20} /></span><div><span>{t('adv.leaks.processesTracked')}</span><strong>{data.tracked}</strong><em>{t('adv.apps.sampledEvery', { n: 30 })}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><Clock size={20} /></span><div><span>{t('adv.leaks.window')}</span><strong>{minutesOf(t, data.windowMinutes)}</strong><em>{t('adv.leaks.needsMinutes', { n: Math.round(data.windowMinutes / 2) })}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><TrendingUp size={20} /></span><div><span>{t('adv.leaks.totalGrowth')}</span><strong>{formatBytes(data.totalGrowthMb * 1024 * 1024)}</strong><em>{t('adv.leaks.acrossSuspects')}</em></div></div>
    </div>

    <Panel title={t('adv.leaks.candidates')} subtitle={t('adv.leaks.candidatesSubtitle')}>
      {suspects.length ? <div className="finding-list">{suspects.map((suspect) => <article className="leak-card" key={`${suspect.name}-${suspect.pid}`}>
        <div className="leak-head">
          <div style={{ minWidth: 0 }}>
            <strong>{suspect.name}</strong>
            <div style={{ marginTop: 4 }}><StatePill state={suspect.confidence === 'high' ? 'warn' : 'info'}>{t('adv.confidence.suffix', { level: confidenceLabel(t, suspect.confidence) })}</StatePill></div>
          </div>
          <Spark values={(suspect.history ?? []).map((sample) => sample.memory)} color="#ffb040" />
        </div>
        <div className="leak-figures">
          <div className="leak-figure"><span>{t('adv.leaks.started')}</span><strong>{formatBytes(suspect.firstMb * 1024 * 1024)}</strong></div>
          <div className="leak-figure"><span>{t('adv.leaks.now')}</span><strong>{formatBytes(suspect.currentMb * 1024 * 1024)}</strong></div>
          <div className="leak-figure"><span>{t('adv.leaks.growth')}</span><strong>+{formatBytes(suspect.growthMb * 1024 * 1024)}</strong></div>
          <div className="leak-figure"><span>{t('adv.leaks.rate')}</span><strong>{t('adv.leaks.ratePerMin', { n: suspect.slopeMbPerMin.toFixed(1) })}</strong></div>
          <div className="leak-figure"><span>{t('adv.leaks.over')}</span><strong>{minutesOf(t, suspect.durationMin)}</strong></div>
        </div>
        {(suspect.evidence ?? []).length > 0 && <ul className="finding-evidence" style={{ marginTop: 9 }}>{(suspect.evidence ?? []).map((item, index) => <li key={`${item}-${index}`}>{item}</li>)}</ul>}
        <p className="leak-note"><strong>{t('adv.leaks.possibleNotConfirmed')}</strong> {suspect.advice || t('adv.leaks.fallbackAdvice')}</p>
      </article>)}</div> : <EmptyState title={t('adv.leaks.noGrowth')} detail={data.enabled ? data.note || t('adv.leaks.noGrowthDetail') : t('adv.leaks.trackingOff')} />}
    </Panel>

    <div className="two-col-grid">
      <Panel title={t('adv.leaks.trackingPanel')} subtitle={t('adv.leaks.trackingSubtitle')}>
        <div className="toggle-row">
          <div><strong>{t('adv.leaks.leakTracking')}</strong><p>{t('adv.leaks.leakTrackingDesc')}</p></div>
          <button role="switch" aria-checked={data.enabled} className={`switch ${data.enabled ? 'switch-on' : ''}`} onClick={() => void toggle()} disabled={busy}><i /></button>
        </div>
        <div className="toggle-row">
          <div><strong>{t('adv.leaks.alertThreshold')}</strong><p>{t('adv.leaks.alertThresholdDesc', { n: 24 })}</p></div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 7 }}>
            <input className="threshold-input" value={threshold} onChange={(event) => setThreshold(event.target.value)} inputMode="decimal" aria-label={t('adv.leaks.thresholdAria')} />
            <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => void applyThreshold()} disabled={busy}>{t('adv.leaks.apply')}</button>
          </div>
        </div>
      </Panel>
      <Panel title={t('adv.leaks.howTitle')} subtitle={t('adv.leaks.howSubtitle')}>
        <p style={{ margin: 0, color: 'var(--muted)', fontSize: 10, lineHeight: 1.65 }}>{t('adv.leaks.howBody')}</p>
        <div className="info-list" style={{ marginTop: 8 }}>
          <div><span>{t('adv.leaks.minimumWindow')}</span><strong>{t('adv.leaks.minimumWindowValue', { n: 6 })}</strong></div>
          <div><span>{t('adv.leaks.minimumSamples')}</span><strong>4</strong></div>
          <div><span>{t('adv.leaks.trendQuality')}</span><strong>{t('adv.leaks.r2', { n: 0.55 })}</strong></div>
          <div><span>{t('adv.leaks.status')}</span><strong>{data.enabled ? t('adv.leaks.tracking') : t('adv.leaks.paused')}</strong></div>
        </div>
      </Panel>
    </div>
  </div>
}

// ─── 8. Smart Performance Profiles ─────────────────────────────────────────

export function ProfilesPage() {
  const { t } = useI18n()
  const { data, loading, error, reload, set } = usePolled<ProfilePayload>(() => backend.profiles(), 15000)
  const [busy, setBusy] = useState('')
  const [message, setMessage] = useState('')

  if (!data) return <FirstLoad
    title={t('adv.profiles.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.profiles.unavailableTitle')}
    emptyDetail={t('adv.profiles.unavailableDetail')}
  />

  const apply = async (id: string) => {
    setBusy(id)
    setMessage('')
    try {
      const next = await backend.applyProfile(id)
      set(next)
      setMessage(next.lastResult || t('adv.profiles.applied'))
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : t('adv.profiles.applyFailed'))
    } finally {
      setBusy('')
    }
  }

  const restore = async () => {
    setBusy('restore')
    setMessage('')
    try {
      const next = await backend.restoreProfile()
      set(next)
      setMessage(next.lastResult || t('adv.profiles.restored'))
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : t('adv.profiles.restoreFailed'))
    } finally {
      setBusy('')
    }
  }

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><Zap size={20} /></span><div><span>{t('adv.profiles.activePlan')}</span><strong className="health-value">{data.activeScheme || t('adv.profiles.unknown')}</strong><em>{t('adv.profiles.readFromWindows')}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><ShieldCheck size={20} /></span><div><span>{t('adv.profiles.restorePoint')}</span><strong className="health-value">{data.baselineSet ? t('adv.profiles.saved') : t('adv.profiles.notYet')}</strong><em>{data.baselineScheme || t('adv.profiles.restorePointHint')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Users size={20} /></span><div><span>{t('adv.profiles.elevation')}</span><strong className="health-value">{data.elevated ? t('adv.profiles.administrator') : t('adv.profiles.standard')}</strong><em>{data.canApply ? t('adv.profiles.canApply') : t('adv.profiles.mayBeRefused')}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><Layers size={20} /></span><div><span>{t('adv.profiles.available')}</span><strong>{(data.profiles ?? []).length}</strong><em>{t('adv.profiles.builtOnPlans')}</em></div></div>
    </div>

    <Panel title={t('adv.profiles.panelTitle')} subtitle={t('adv.profiles.panelSubtitle')} action={data.baselineSet ? <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => void restore()} disabled={busy === 'restore'}><RotateCcw size={14} /> {busy === 'restore' ? t('adv.profiles.restoring') : t('adv.profiles.restorePrevious')}</button> : undefined}>
      <div className="profile-grid">
        {(data.profiles ?? []).map((profile) => <ProfileCard key={profile.id} profile={profile} busy={busy === profile.id} disabled={Boolean(busy)} onApply={() => void apply(profile.id)} />)}
      </div>
      {message && <div className="inline-notice" style={{ marginTop: 12 }}><Info size={16} /><span>{message}</span></div>}
    </Panel>

    <Panel title={t('adv.profiles.whatItDoes')} subtitle={t('adv.profiles.whatItDoesSubtitle')}>
      <div className="inline-notice" style={{ margin: 0 }}><ShieldCheck size={16} /><span>{data.applyNote}</span></div>
      <div className="info-list" style={{ marginTop: 10 }}>
        <div><span>{t('adv.profiles.mechanism')}</span><strong>{t('adv.profiles.mechanismValue')}</strong></div>
        <div><span>{t('adv.profiles.servicesStopped')}</span><strong>{t('adv.profiles.none')}</strong></div>
        <div><span>{t('adv.profiles.registryEdits')}</span><strong>{t('adv.profiles.none')}</strong></div>
        <div><span>{t('adv.profiles.securityTouched')}</span><strong>{t('adv.profiles.none')}</strong></div>
        <div><span>{t('adv.profiles.undo')}</span><strong>{t('adv.profiles.restorePrevious')}</strong></div>
      </div>
    </Panel>
  </div>
}

function ProfileCard({ profile, busy, disabled, onApply }: { profile: PerformanceProfile; busy: boolean; disabled: boolean; onApply: () => void }) {
  const { t } = useI18n()
  const options = profile.options ?? []
  const blocked = !profile.applies

  return <article className={`profile-card ${profile.active ? 'profile-card-active' : ''} ${blocked ? 'profile-card-unsupported' : ''}`}>
    <div className="profile-head">
      <div><h3>{profile.name}</h3><p>{profile.description}</p></div>
      {profile.active ? <StatePill state="ok">{t('adv.profiles.active')}</StatePill> : blocked ? <StatePill state="off">{t('adv.bottleneck.unavailable')}</StatePill> : null}
    </div>

    <div className="profile-options">
      {options.map((option) => <ProfileOptionRow key={option.key} option={option} />)}
    </div>

    {(profile.warnings ?? []).length > 0 && <p className="profile-warning">{(profile.warnings ?? [])[0]}</p>}

    <button className={`profile-apply ${profile.active ? '' : 'profile-apply-primary'}`} onClick={onApply} disabled={disabled || profile.active || blocked}>
      {busy ? t('adv.profiles.applying') : profile.active ? t('adv.profiles.alreadyActive') : blocked ? t('adv.profiles.notAvailableDevice') : t('adv.profiles.applyNamed', { name: profile.name })}
    </button>
  </article>
}

function ProfileOptionRow({ option }: { option: ProfileOption }) {
  const { t } = useI18n()
  return <div className="profile-option">
    <span title={option.note}>{option.label}</span>
    <b>{option.supported ? option.target : t('adv.profiles.unsupported')}</b>
  </div>
}

// ─── 9. System Health Score ────────────────────────────────────────────────

export function HealthPage({ onReport }: { onReport: () => void }) {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled<HealthReport>(() => backend.health(), 20000)

  if (!data) return <FirstLoad
    title={t('adv.health.title')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('adv.health.noScore')}
    emptyDetail={t('adv.health.noScoreDetail')}
  />

  const categories = data.categories ?? []

  return <div className="page-stack">
    <Panel title={t('adv.health.scorePanel')} subtitle={t('adv.health.subtitle', { available: data.available, total: data.total, confidence: confidenceLabel(t, data.confidence) })}>
      <div className="health-hero">
        <ScoreRing value={data.score} size={148} label={t('adv.health.of100')} />
        <div className="health-hero-copy">
          <h3>{gradeLabel(t, data.grade)}</h3>
          <p>{data.gradeNote || t('adv.health.gradeNoteFallback')}</p>
          <span className="health-grade"><Sparkles size={13} />{t('adv.confidence.suffix', { level: confidenceLabel(t, data.confidence) })}</span>
        </div>
      </div>
    </Panel>

    <div className="two-col-grid">
      <Panel title={t('adv.health.breakdown')} subtitle={t('adv.health.breakdownSubtitle')}>
        <div className="category-list">
          {categories.map((category) => <div key={category.key} className={`category-row ${category.available ? '' : 'category-unavailable'}`}>
            <div className="category-label">{category.label}<small>{category.detail}</small></div>
            {category.available
              ? <Meter value={category.score} label="" tone={category.score >= 80 ? 'green' : category.score >= 60 ? 'amber' : 'red'} />
              : <span style={{ color: 'var(--muted-2)', fontSize: 9 }}>{t('adv.health.noDataWeight')}</span>}
            <div className="category-score">{category.available ? category.score : '—'}</div>
          </div>)}
        </div>
      </Panel>

      <Panel title={t('adv.health.affected')} subtitle={t('adv.health.affectedSubtitle')}>
        {(data.topIssues ?? []).length > 0
          ? <ul className="advice-list" style={{ marginTop: 0 }}>{(data.topIssues ?? []).map((issue, index) => <li key={`${issue}-${index}`}>{issue}</li>)}</ul>
          : <EmptyState title={t('adv.health.nothingLowered')} detail={t('adv.health.nothingLoweredDetail')} />}
        {(data.advice ?? []).length > 0 && <>
          <div className="eyebrow" style={{ marginTop: 14, display: 'block' }}>{t('adv.health.recommended')}</div>
          <ul className="advice-list">{(data.advice ?? []).map((item, index) => <li key={`${item}-${index}`}>{item}</li>)}</ul>
        </>}
      </Panel>
    </div>

    <Panel title={t('adv.health.history')} subtitle={t('adv.health.historySubtitle')} action={<button className="secondary-button" style={{ marginTop: 0 }} onClick={onReport}><FileText size={14} /> {t('adv.health.exportReport')}</button>}>
      {(data.history ?? []).length > 1
        ? <ScoreHistoryChart data={data.history ?? []} />
        : <EmptyState
            title={(data.history ?? []).length === 1 ? t('adv.health.oneEvaluation') : t('adv.health.notEnoughHistory')}
            detail={(data.history ?? []).length === 1
              ? t('adv.health.oneEvaluationDetail', { score: data.score, at: dateTimeOf((data.history ?? [])[0].at) })
              : t('adv.health.notEnoughDetail')} />}
    </Panel>

    <div className="inline-notice"><Info size={16} /><span><strong>{t('adv.health.howBuiltTitle')}</strong> {t('adv.health.weights', { cpu: 24, memory: 26, storage: 20, thermal: 16, stability: 14 })} {t('adv.health.redistribute')}</span></div>
  </div>
}

// ─── 10. Diagnostic report ─────────────────────────────────────────────────

const defaultReportOptions: ReportOptions = {
  includeTimeline: true,
  includeApps: true,
  includeThermal: true,
  includeNetwork: true,
  includeHealth: true,
  includeProcs: true,
}

const reportOptionLabels: Array<{ key: keyof ReportOptions; labelKey: string }> = [
  { key: 'includeHealth', labelKey: 'adv.report.optHealth' },
  { key: 'includeProcs', labelKey: 'adv.report.optProcs' },
  { key: 'includeThermal', labelKey: 'adv.report.optThermal' },
  { key: 'includeNetwork', labelKey: 'adv.report.optNetwork' },
  { key: 'includeTimeline', labelKey: 'adv.report.optTimeline' },
  { key: 'includeApps', labelKey: 'adv.report.optApps' },
]

export function ReportPage() {
  const { t } = useI18n()
  const [options, setOptions] = useState<ReportOptions>(defaultReportOptions)
  const [result, setResult] = useState<ReportResult | null>(null)
  const [busy, setBusy] = useState(false)
  const [folderNotice, setFolderNotice] = useState('')
  const [path, setPath] = useState('')

  useEffect(() => {
    let cancelled = false
    backend.defaultReportPath().then((value) => { if (!cancelled) setPath(value) }).catch(() => { /* shown when generating */ })
    return () => { cancelled = true }
  }, [])

  const generate = async () => {
    setBusy(true)
    setResult(null)
    setFolderNotice('')
    try {
      setResult(await backend.generateReport(options, ''))
    } catch (cause) {
      setResult({ ok: false, path: '', bytes: 0, pages: 0, sections: 0, error: cause instanceof Error ? cause.message : t('adv.report.couldNotGenerate'), generated: 0 })
    } finally {
      setBusy(false)
    }
  }

  const openFolder = async () => {
    const message = await backend.openReportFolder()
    setFolderNotice(message || t('adv.report.openedFolder'))
  }

  const toggle = (key: keyof ReportOptions) => setOptions((current) => ({ ...current, [key]: !current[key] }))

  return <div className="page-stack">
    <Panel title={t('adv.report.panelTitle')} subtitle={t('adv.report.panelSubtitle')}>
      <div className="report-actions">
        {reportOptionLabels.map(({ key, labelKey }) => <label className="report-option" key={key}><input type="checkbox" checked={options[key]} onChange={() => toggle(key)} />{t(labelKey)}</label>)}
      </div>

      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 9, alignItems: 'center', marginTop: 13 }}>
        <button className="primary-button" style={{ marginTop: 0 }} onClick={() => void generate()} disabled={busy}><FileText size={15} /> {busy ? t('adv.report.generating') : t('adv.report.generate')}</button>
        <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => void openFolder()}><ArrowRight size={14} /> {t('adv.report.openFolder')}</button>
      </div>

      {path && <p style={{ margin: '11px 0 0', color: 'var(--muted-2)', fontSize: 9.5, wordBreak: 'break-all' }}>{t('adv.report.nextSavedTo', { path })}</p>}

      {result && <div className={`report-result ${result.ok ? '' : 'report-result-failed'}`}>
        {result.ok ? <CheckCircle2 size={17} /> : <AlertTriangle size={17} />}
        <div>
          <strong>{result.ok ? t('adv.report.generated') : t('adv.report.couldNotWrite')}</strong>
          <p>{result.ok ? `${counted(t, result.pages, 'adv.report.pagesOne', 'adv.report.pagesMany')} · ${t('adv.report.sections', { n: result.sections })} · ${formatBytes(result.bytes)}` : result.error}</p>
          {result.ok && <p>{result.path}</p>}
          {result.ok && <button onClick={() => void openFolder()}>{t('adv.report.showInFolder')}</button>}
        </div>
      </div>}
      {folderNotice && <div className="inline-notice" style={{ marginTop: 11 }}><Info size={16} /><span>{folderNotice}</span></div>}
    </Panel>

    <div className="two-col-grid">
      <Panel title={t('adv.report.whatGoes')} subtitle={t('adv.report.whatGoesSubtitle')}>
        <div className="info-list">
          <div><span>{t('adv.report.optHealth')}</span><strong>{t('adv.report.vHealth')}</strong></div>
          <div><span>{t('adv.detective.panelTitle')}</span><strong>{t('adv.report.vDiagnosis')}</strong></div>
          <div><span>{t('adv.common.bottleneck')}</span><strong>{t('adv.report.vBottleneck')}</strong></div>
          <div><span>{t('adv.report.lProcesses')}</span><strong>{t('adv.report.vProcesses')}</strong></div>
          <div><span>{t('adv.report.lThermal')}</span><strong>{t('adv.report.vThermal')}</strong></div>
          <div><span>{t('adv.report.optNetwork')}</span><strong>{t('adv.report.vNetwork')}</strong></div>
          <div><span>{t('adv.report.optTimeline')}</span><strong>{t('adv.report.vHistory')}</strong></div>
          <div><span>{t('adv.report.lProvenance')}</span><strong>{t('adv.report.vProvenance')}</strong></div>
        </div>
      </Panel>
      <Panel title={t('adv.report.privacy')} subtitle={t('adv.report.privacySubtitle')}>
        <div className="privacy-callout"><ShieldCheck size={20} /><div><strong>{t('adv.report.privacyTitle')}</strong><p>{t('adv.report.privacyBody')}</p></div></div>
        <div className="info-list" style={{ marginTop: 10 }}>
          <div><span>{t('adv.report.format')}</span><strong>{t('adv.report.formatValue')}</strong></div>
          <div><span>{t('adv.report.location')}</span><strong>{t('adv.report.locationValue')}</strong></div>
          <div><span>{t('adv.report.naming')}</span><strong>{t('adv.report.namingValue')}</strong></div>
        </div>
      </Panel>
    </div>
  </div>
}

// ─── Overview of the analysis suite (dashboard card) ───────────────────────

export function AnalysisSummary({ onNavigate }: { onNavigate: (page: string) => void }) {
  const { t } = useI18n()
  const health = usePolled<HealthReport>(() => backend.health(), 30000)
  const diagnosis = usePolled<Diagnosis>(() => backend.diagnosis(), 15000)
  const bottleneck = usePolled<BottleneckVerdict>(() => backend.bottleneck(), 15000)

  const score = health.data?.score
  const findings = (diagnosis.data?.findings ?? []).length
  const verdict = bottleneck.data

  return <Panel title={t('adv.summary.title')} subtitle={t('adv.summary.subtitle')} action={<button className="text-link" onClick={() => onNavigate('health')}>{t('adv.summary.openHealth')} <ArrowRight size={14} /></button>}>
    <div className="health-hero" style={{ gap: 18 }}>
      {score !== undefined ? <ScoreRing value={score} size={104} label={t('adv.summary.healthLabel')} /> : <div className="empty-orb" style={{ width: 44, height: 44 }}><Brain size={19} /></div>}
      <div className="health-hero-copy">
        <h3>{health.data?.grade ? gradeLabel(t, health.data.grade) : t('adv.summary.evaluating')}</h3>
        <p>{findings === 0 ? t('adv.summary.noFindings') : counted(t, findings, 'adv.summary.findingsOne', 'adv.summary.findingsMany')}{verdict && verdict.primary !== 'none' && verdict.primary !== 'unknown' ? ` ${t('adv.summary.limitingLook', { factor: verdict.primary })}` : ''}</p>
        <div style={{ display: 'flex', gap: 7, flexWrap: 'wrap', marginTop: 9 }}>
          <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => onNavigate('detective')}>{t('adv.detective.panelTitle')}</button>
          <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => onNavigate('bottleneck')}>{t('adv.common.bottleneck')}</button>
          <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => onNavigate('report')}>{t('adv.summary.report')}</button>
        </div>
      </div>
    </div>
  </Panel>
}
