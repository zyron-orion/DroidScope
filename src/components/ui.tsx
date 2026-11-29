import type { ReactNode } from 'react'
import { AlertTriangle, ArrowUpRight, Cpu, Database, MemoryStick, RefreshCw, Wifi } from 'lucide-react'
import type { Finding, MetricPoint, Severity } from '../types'
import { useI18n } from '../i18n'

export function Panel({ title, subtitle, action, className = '', children }: { title?: string; subtitle?: string; action?: ReactNode; className?: string; children: ReactNode }) {
  return <section className={`panel ${className}`}><div className="panel-heading">{(title || subtitle) && <div>{title && <h2>{title}</h2>}{subtitle && <p>{subtitle}</p>}</div>}{action && <div className="panel-action">{action}</div>}</div>{children}</section>
}

export function StatCard({ kind, label, value, change, points, color }: { kind: 'cpu' | 'memory' | 'disk' | 'network'; label: string; value: string; change: string; points: MetricPoint[]; color: string }) {
  const Icon = kind === 'cpu' ? Cpu : kind === 'memory' ? MemoryStick : kind === 'disk' ? Database : Wifi
  const values = points.map((point) => point[kind === 'cpu' ? 'cpu' : kind === 'memory' ? 'memory' : kind === 'disk' ? 'disk' : 'network'])
  const max = Math.max(...values, 1); const min = Math.min(...values)
  const polyline = values.map((v, i) => `${(i / Math.max(1, values.length - 1)) * 100},${32 - ((v - min) / Math.max(1, max - min)) * 22}`).join(' ')
  return <article className={`stat-card stat-${kind}`}><div className="stat-top"><span className="stat-icon"><Icon size={21} strokeWidth={2.1} /></span><span className="stat-label">{label}</span><span className="live-dot" /></div><div className="stat-value">{value}</div><div className="stat-bottom"><span className="stat-change"><ArrowUpRight size={14} />{change}</span><svg className="sparkline" viewBox="0 0 100 36" preserveAspectRatio="none" aria-label={`${label} trend`}><polyline points={polyline} fill="none" stroke={color} strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" /></svg></div></article>
}

export function EmptyState({ title, detail }: { title: string; detail: string }) { return <div className="empty-state"><span className="empty-orb">✦</span><strong>{title}</strong><p>{detail}</p></div> }
export function LoadingState({ label }: { label?: string }) {
  const { t } = useI18n()
  return <div className="loading-state"><span className="loader" />{label ?? t('app.loadingCounters')}</div>
}

/** A panel covering one page section that could not load. Used when a single
 *  backend call fails without the whole page being unusable. */
export function ErrorState({ title, detail, onRetry }: { title: string; detail: string; onRetry?: () => void }) {
  return <div className="error-state error-state-inline">
    <span className="error-icon"><AlertTriangle size={19} /></span>
    <strong>{title}</strong>
    <p>{detail}</p>
    {onRetry && <RetryButton onClick={onRetry} />}
  </div>
}

/** Shown where a capability genuinely cannot run on this machine, as opposed to
 *  having no data yet. The distinction matters: one is a limit, the other is a
 *  wait. */
export function UnsupportedState({ title, detail, hint }: { title: string; detail: string; hint?: string }) {
  const { t } = useI18n()
  return <div className="unsupported-state">
    <span className="unsupported-badge"><span />{t('app.notAvailable')}</span>
    <strong>{title}</strong>
    <p>{detail}</p>
    {hint && <small>{hint}</small>}
  </div>
}

/** Tabs inside a page. Each tab is a separate view of the same subject, and the
 *  choice is kept in the URL so it survives a reload. */
export function TabBar({ tabs, active, onSelect }: { tabs: Array<{ id: string; label: string; badge?: string | number }>; active: string; onSelect: (id: string) => void }) {
  return <div className="page-tabs" role="tablist">{tabs.map((tab) => <button
    key={tab.id}
    role="tab"
    aria-selected={tab.id === active}
    className={`page-tab ${tab.id === active ? 'page-tab-active' : ''}`}
    onClick={() => onSelect(tab.id)}
  >{tab.label}{tab.badge !== undefined && tab.badge !== '' && <span className="page-tab-badge">{tab.badge}</span>}</button>)}</div>
}

/** The states a page shows before it has any data.
 *
 *  Loading, failure and "nothing recorded yet" are rendered differently on
 *  purpose: presenting a failed request as "nothing to report" would be a false
 *  claim about the machine rather than about the request. */
export function FirstLoad({ title, loading, error, onRetry, emptyTitle, emptyDetail }: {
  title: string
  loading: boolean
  error: string | null
  onRetry: () => void
  emptyTitle: string
  emptyDetail: string
}) {
  const { t } = useI18n()
  return <div className="page-stack"><Panel title={title}>
    {loading
      ? <LoadingState />
      : error
        ? <ErrorState title={`${title} — ${t('state.error')}`} detail={error} onRetry={onRetry} />
        : <EmptyState title={emptyTitle} detail={emptyDetail} />}
  </Panel></div>
}

/** The severity labels used by every engine. Colour alone is not enough, so the
 *  word is always shown too. The values are backend enums; only the wording is
 *  translated. */
export function SeverityBadge({ severity }: { severity: Severity }) {
  const { t } = useI18n()
  const key = `severity.${severity}`
  const translated = t(key)
  return <span className={`severity-badge severity-${severity}`}><i />{translated === key ? severity : translated}</span>
}

/** A small retry control, so every error state offers the same wording. */
export function RetryButton({ onClick }: { onClick: () => void }) {
  const { t } = useI18n()
  return <button className="secondary-button" onClick={onClick}><RefreshCw size={14} /> {t('app.retry')}</button>
}

/** One finding, with the measurements that produced it. Showing the evidence is
 *  the point: the app asserts nothing it did not read. */
export function FindingCard({ finding }: { finding: Finding }) {
  const { t } = useI18n()
  return <article className={`finding-card finding-${finding.severity}`}>
    <div className="finding-head">
      <SeverityBadge severity={finding.severity} />
      <strong dir="auto">{finding.title}</strong>
    </div>
    {finding.detail && <p className="finding-detail" dir="auto">{finding.detail}</p>}
    {finding.evidence && finding.evidence.length > 0 && <ul className="finding-evidence">{finding.evidence.map((item, index) => <li key={`${item}-${index}`} dir="auto">{item}</li>)}</ul>}
    {finding.advice && <p className="finding-advice"><span>{t('finding.suggestedAction')}</span><bdi className="finding-advice-text">{finding.advice}</bdi></p>}
  </article>
}

/** A 0-100 meter. The value is printed next to it so the bar is decoration and
 *  the number is the fact. Pass an empty label to draw the bar alone, which is
 *  how the health breakdown avoids printing the same score twice. */
export function Meter({ value, label, tone = 'blue', suffix = '' }: { value: number; label: string; tone?: 'blue' | 'purple' | 'green' | 'teal' | 'amber' | 'red'; suffix?: string }) {
  const clamped = Math.max(0, Math.min(100, value))
  return <div className={`meter meter-${tone}`}>
    {label !== '' && <div className="meter-head"><span>{label}</span><strong>{Math.round(clamped)}{suffix}</strong></div>}
    <div className="meter-track"><i style={{ width: `${clamped}%` }} /></div>
  </div>
}

/** A circular score, used for the health score and category scores. */
export function ScoreRing({ value, size = 132, label, tone = 'auto' }: { value: number; size?: number; label?: string; tone?: 'auto' | 'blue' }) {
  const clamped = Math.max(0, Math.min(100, value))
  const radius = (size - 14) / 2
  const circumference = 2 * Math.PI * radius
  const offset = circumference * (1 - clamped / 100)
  const resolved = tone === 'blue' ? 'blue' : clamped >= 80 ? 'green' : clamped >= 60 ? 'amber' : 'red'

  return <div className={`score-ring score-ring-${resolved}`} style={{ width: size, height: size }}>
    <svg viewBox={`0 0 ${size} ${size}`} role="img" aria-label={label ? `${label}: ${Math.round(clamped)} out of 100` : `${Math.round(clamped)} out of 100`}>
      <circle className="score-ring-track" cx={size / 2} cy={size / 2} r={radius} fill="none" strokeWidth="8" />
      <circle className="score-ring-value" cx={size / 2} cy={size / 2} r={radius} fill="none" strokeWidth="8" strokeLinecap="round" strokeDasharray={circumference} strokeDashoffset={offset} transform={`rotate(-90 ${size / 2} ${size / 2})`} />
    </svg>
    <div className="score-ring-center"><strong>{Math.round(clamped)}</strong><span>{label ?? 'of 100'}</span></div>
  </div>
}

/** A small state pill for supported / unsupported / active style states. */
export function StatePill({ state, children }: { state: 'ok' | 'warn' | 'off' | 'info'; children: ReactNode }) {
  return <span className={`state-pill state-${state}`}><i />{children}</span>
}
