import { useState } from 'react'
import {
  AlertTriangle, BellRing, Clock, FileText, FolderOpen, FolderTree, HardDrive,
  Info, Pencil, PieChart, Plus, ShieldCheck, Trash2, X,
} from 'lucide-react'
import { ResponsiveContainer, Tooltip, Treemap } from 'recharts'
import type {
  AutomationAlert, AutomationRule, AutomationState, DiskScan, DriverReport, Severity,
} from '../types'
import { EmptyState, ErrorState, FirstLoad, LoadingState, Meter, Panel, SeverityBadge, StatePill } from '../components/ui'
import { usePolled } from '../hooks/usePolled'
import { backend } from '../services/backend'
import { formatBytes } from '../services/format'
import { NUMBER_LOCALE, useI18n } from '../i18n'
import type { Translate } from '../i18n'
import type { PageData } from './Pages'

// ─── Shared helpers ────────────────────────────────────────────────────────

/** Numbers are printed with the same Latin-digit locale in both languages, so a
 *  Persian page still shows 1,204 rather than ۱٬۲۰۴. */
const num = (value: number) => value.toLocaleString(NUMBER_LOCALE)

/** Every timestamp in these payloads is Unix seconds, matching the rest of the
 *  app. A zero timestamp means the engine had nothing to report. */
const dateOf = (unixSeconds: number) => unixSeconds > 0
  ? new Date(unixSeconds * 1000).toLocaleDateString(NUMBER_LOCALE, { year: 'numeric', month: 'short', day: 'numeric' })
  : '—'

const dateTimeOf = (unixSeconds: number) => unixSeconds > 0
  ? new Date(unixSeconds * 1000).toLocaleString(NUMBER_LOCALE, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
  : '—'

/** The containing folder of a file path, for the "Open" action and the folder
 *  column. Works with both separators Windows hands back, and keeps a bare
 *  drive root as "C:\" rather than "C:". */
const folderOf = (path: string) => {
  const index = path.search(/[\\/][^\\/]*$/)
  const folder = index > 0 ? path.slice(0, index) : path
  return /^[A-Za-z]:$/.test(folder) ? `${folder}\\` : folder
}

const percentValue = (value: number | null) => (value === null ? '—' : `${value.toFixed(1)}%`)
const temperatureValue = (value: number | null) => (value === null ? '—' : `${value.toFixed(1)} °C`)

// ─── A. Storage Analyzer ───────────────────────────────────────────────────

/** The preset roots. The backend has no "known paths" call, so these are the
 *  conventional Windows locations and a free-text field for anything else. */
const ANALYZER_ROOTS = ['C:\\', 'C:\\Users', 'C:\\Program Files', 'C:\\Windows\\Temp']

const TREEMAP_COLORS = ['#318dff', '#a967ff', '#25c9dc', '#3bdba5', '#ffb040', '#4fc9ff', '#9b7bff', '#48d9a4', '#ff8a9b', '#5b8cff', '#d98f3f', '#c58bff']

const suggestionKeys: Record<string, string> = {
  temp: 'tools.suggest.temp',
  'windows-temp': 'tools.suggest.windows-temp',
  'update-cache': 'tools.suggest.update-cache',
  'recycle-bin': 'tools.suggest.recycle-bin',
  installers: 'tools.suggest.installers',
  logs: 'tools.suggest.logs',
  cache: 'tools.suggest.cache',
}
/** An unknown kind still renders as itself instead of vanishing. */
const suggestionLabel = (t: Translate, kind: string) => suggestionKeys[kind] ? t(suggestionKeys[kind]) : kind

interface TreemapCellProps {
  x?: number
  y?: number
  width?: number
  height?: number
  name?: string
  size?: number
  index?: number
  depth?: number
}

/** One treemap rectangle with its name and size. Labels are dropped rather than
 *  clipped when the rectangle is too small to read them. */
function TreemapCell({ x = 0, y = 0, width = 0, height = 0, name = '', size = 0, index = 0, depth = 0 }: TreemapCellProps) {
  if (depth === 0 || width <= 0 || height <= 0) return null
  const color = TREEMAP_COLORS[index % TREEMAP_COLORS.length]
  const maxChars = Math.max(3, Math.floor((width - 14) / 6.4))
  const label = name.length > maxChars ? `${name.slice(0, Math.max(1, maxChars - 1))}…` : name

  return <g>
    <title>{`${name} — ${formatBytes(size)}`}</title>
    <rect x={x + 1} y={y + 1} width={Math.max(0, width - 2)} height={Math.max(0, height - 2)} rx={3} fill={color} fillOpacity={0.88} />
    {width > 46 && height > 18 && <text x={x + 7} y={y + 15} fill="#f7fbff" fontSize={10} fontWeight={600}>{label}</text>}
    {width > 62 && height > 32 && <text x={x + 7} y={y + 27} fill="#eaf2ff" fillOpacity={0.84} fontSize={9}>{formatBytes(size)}</text>}
  </g>
}

/** The scan output. Kept apart from the form so the page body stays about
 *  choosing a folder and the results stay about reading them. */
function ScanResults({ scan, onOpen }: { scan: DiskScan; onOpen: (path: string) => void }) {
  const { t } = useI18n()
  const entries = [...(scan.entries ?? [])].sort((a, b) => b.size - a.size).slice(0, 12)
  const files = [...(scan.largeFiles ?? [])].sort((a, b) => b.size - a.size)
  const suggestions = scan.suggestions ?? []
  const treemap = entries.map((entry) => ({ name: entry.name, size: entry.size, share: entry.share }))

  return <>
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><HardDrive size={20} /></span><div><span>{t('tools.analyzer.totalSize')}</span><strong>{formatBytes(scan.totalBytes)}</strong><em>{t('tools.analyzer.scannedRoot', { root: scan.root })}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><FileText size={20} /></span><div><span>{t('tools.analyzer.files')}</span><strong>{num(scan.files)}</strong><em>{t('tools.analyzer.filesCaption')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><FolderTree size={20} /></span><div><span>{t('tools.analyzer.folders')}</span><strong>{num(scan.dirs)}</strong><em>{t('tools.analyzer.foldersCaption')}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><Clock size={20} /></span><div><span>{t('tools.analyzer.duration')}</span><strong>{t('tools.analyzer.seconds', { n: (scan.durationMs / 1000).toFixed(2) })}</strong><em>{t('tools.analyzer.durationCaption')}</em></div></div>
    </div>

    <div className="inline-notice"><ShieldCheck size={16} /><span><strong>{t('tools.analyzer.readOnly')}</strong> {t('tools.analyzer.readOnlyDetail')}</span></div>

    {scan.truncated && <div className="inline-notice tool-warning"><AlertTriangle size={16} /><span>{t('tools.analyzer.truncated', { skipped: t('tools.analyzer.skipped', { n: num(scan.skipped) }) })}</span></div>}
    {scan.error && <div className="inline-notice tool-warning"><AlertTriangle size={16} /><span><strong>{t('tools.analyzer.scanError')}</strong> {scan.error}</span></div>}

    <Panel title={t('tools.analyzer.treemap')} subtitle={t('tools.analyzer.treemapSubtitle', { n: treemap.length, root: scan.root })}>
      {treemap.length
        ? <div className="tool-treemap"><ResponsiveContainer width="100%" height="100%">
          <Treemap
            data={treemap}
            dataKey="size"
            nameKey="name"
            aspectRatio={4 / 3}
            isAnimationActive={false}
            content={<TreemapCell />}
          >
            <Tooltip
              contentStyle={{ background: 'var(--tooltip)', border: '1px solid var(--line)', borderRadius: 10, color: 'var(--text)', fontSize: 12 }}
              formatter={(value: number) => formatBytes(value)}
            />
          </Treemap>
        </ResponsiveContainer></div>
        : <EmptyState title={t('tools.analyzer.noEntries')} detail={t('tools.analyzer.noEntriesDetail')} />}
    </Panel>

    <Panel title={t('tools.analyzer.entries')} subtitle={t('tools.analyzer.entriesSubtitle')}>
      {entries.length
        ? <div className="tool-bars">{entries.map((entry) => <div className="tool-bar-row" key={entry.path || entry.name}>
          <span className="tool-bar-name" title={entry.path}>
            {entry.isDir ? <FolderTree size={12} aria-hidden="true" /> : <FileText size={12} aria-hidden="true" />}
            <bdi className="tool-bar-label">{entry.name}</bdi>
          </span>
          <Meter value={entry.share} label="" tone={entry.isDir ? 'blue' : 'purple'} />
          <strong className="tool-bar-size">{formatBytes(entry.size)}</strong>
          <span className="tool-bar-share">{entry.share.toFixed(1)}%</span>
        </div>)}</div>
        : <EmptyState title={t('tools.analyzer.noEntries')} detail={t('tools.analyzer.noEntriesDetail')} />}
    </Panel>

    <Panel title={t('tools.analyzer.largeFiles')} subtitle={t('tools.analyzer.largeFilesSubtitle')}>
      {files.length
        ? <div className="table-wrap"><table className="data-table"><thead><tr>
          <th>{t('tools.analyzer.colName')}</th>
          <th>{t('tools.analyzer.colFolder')}</th>
          <th>{t('tools.analyzer.colSize')}</th>
          <th>{t('tools.analyzer.colModified')}</th>
          <th>{t('tools.analyzer.colAction')}</th>
        </tr></thead><tbody>
          {files.map((file) => <tr key={file.path}>
            <td><strong className="process-name" dir="auto">{file.name}</strong></td>
            <td dir="auto">{folderOf(file.path)}</td>
            <td>{formatBytes(file.size)}</td>
            <td>{dateOf(file.modTime)}</td>
            <td><button className="text-link" onClick={() => onOpen(folderOf(file.path))}><FolderOpen size={13} /> {t('tools.common.open')}</button></td>
          </tr>)}
        </tbody></table></div>
        : <EmptyState title={t('tools.analyzer.noLargeFiles')} detail={t('tools.analyzer.noLargeFilesDetail')} />}
    </Panel>

    <Panel title={t('tools.analyzer.suggestions')} subtitle={t('tools.analyzer.suggestionsSubtitle')}>
      <div className="inline-notice" style={{ marginBottom: 11 }}><Info size={16} /><span>{t('tools.analyzer.suggestionNote')}</span></div>
      {suggestions.length
        ? <div className="tool-suggestions">{suggestions.map((item, index) => <article className="tool-suggestion" key={`${item.path}-${index}`}>
          <div className="tool-suggestion-head"><span className="tool-suggestion-kind">{suggestionLabel(t, item.kind)}</span><strong>{formatBytes(item.size)}</strong></div>
          <p className="tool-suggestion-path" dir="auto">{item.path}</p>
          <button className="secondary-button" onClick={() => onOpen(item.path)}><FolderOpen size={13} /> {t('tools.common.open')}</button>
        </article>)}</div>
        : <EmptyState title={t('tools.analyzer.noSuggestions')} detail={t('tools.analyzer.noSuggestionsDetail')} />}
    </Panel>
  </>
}

export function StorageAnalyzerPage({ data }: { data: PageData }) {
  const { t } = useI18n()
  const [root, setRoot] = useState('C:\\Users')
  const [scan, setScan] = useState<DiskScan | null>(null)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const [openError, setOpenError] = useState('')

  // The home folder is the one preset that needs a real value from the machine;
  // it is offered only once the overview has reported a username.
  const username = data.overview.system.username
  const presets = username ? [...ANALYZER_ROOTS, `C:\\Users\\${username}`] : ANALYZER_ROOTS

  const analyze = async () => {
    const target = root.trim()
    if (!target || busy) return
    setBusy(true)
    setFailure(null)
    setOpenError('')
    try {
      const result = await backend.scanDisk(target)
      setScan(result)
    } catch (cause) {
      setScan(null)
      setFailure(cause instanceof Error ? cause.message : t('tools.analyzer.failedDetail'))
    } finally {
      setBusy(false)
    }
  }

  const open = async (path: string) => {
    setOpenError('')
    try {
      const message = await backend.openPath(path)
      if (message) setOpenError(message)
    } catch (cause) {
      setOpenError(cause instanceof Error ? cause.message : t('tools.common.openFailed'))
    }
  }

  // A failed walk still arrives as a scan with an error and nothing measured;
  // that is an error state, not a result with zeroes in it.
  const measuredNothing = scan !== null && !scan.totalBytes
    && !(scan.entries ?? []).length && !(scan.largeFiles ?? []).length && !(scan.suggestions ?? []).length
  const failedDetail = failure ?? (scan && scan.error && measuredNothing ? scan.error : null)

  return <div className="page-stack">
    <Panel title={t('tools.analyzer.panelTitle')} subtitle={t('tools.analyzer.panelSubtitle')}>
      <form className="tool-scan-form" onSubmit={(event) => { event.preventDefault(); void analyze() }}>
        <label className="tool-field tool-field-wide">
          <span>{t('tools.analyzer.rootLabel')}</span>
          <input
            className="tool-input"
            value={root}
            onChange={(event) => setRoot(event.target.value)}
            aria-label={t('tools.analyzer.rootAria')}
            spellCheck={false}
            disabled={busy}
          />
        </label>
        <button className="primary-button tool-scan-button" type="submit" disabled={busy || !root.trim()}>
          {busy ? <><span className="loader" />{t('tools.analyzer.analyzing')}</> : <><PieChart size={14} />{t('tools.analyzer.analyze')}</>}
        </button>
      </form>

      <div className="tool-presets">
        <span className="tool-presets-label">{t('tools.analyzer.presets')}</span>
        {presets.map((path) => <button
          key={path}
          type="button"
          className={`tool-preset ${path === root ? 'tool-preset-active' : ''}`}
          onClick={() => setRoot(path)}
          disabled={busy}
          title={username && path === `C:\\Users\\${username}` ? t('tools.analyzer.homePreset', { user: username }) : path}
        >{path}</button>)}
      </div>

      {scan && !busy && <p className="tool-scan-note">{t('tools.analyzer.scannedIn', { duration: t('tools.analyzer.seconds', { n: (scan.durationMs / 1000).toFixed(2) }) })}</p>}
    </Panel>

    {openError && <div className="inline-notice tool-warning"><AlertTriangle size={16} /><span><strong>{t('tools.analyzer.openFailed')}</strong> {openError}</span></div>}

    {busy
      ? <Panel title={t('tools.analyzer.panelTitle')}><LoadingState label={t('tools.analyzer.scanning')} /></Panel>
      : failedDetail
        ? <Panel title={t('tools.analyzer.panelTitle')}><ErrorState title={t('tools.analyzer.failedTitle')} detail={failedDetail} onRetry={() => void analyze()} /></Panel>
        : scan
          ? <ScanResults scan={scan} onOpen={(path) => void open(path)} />
          : <Panel title={t('tools.analyzer.panelTitle')}><EmptyState title={t('tools.analyzer.emptyTitle')} detail={t('tools.analyzer.emptyDetail')} /></Panel>}
  </div>
}

// ─── B. Drivers ────────────────────────────────────────────────────────────

type DriverFilter = 'all' | 'problems' | 'unsigned'

// Windows ConfigManagerErrorCode values worth explaining. Anything else still
// renders as `code N` rather than an empty cell.
const driverCodeKeys: Record<number, string> = {
  0: 'tools.drivers.code.0',
  1: 'tools.drivers.code.1',
  3: 'tools.drivers.code.3',
  10: 'tools.drivers.code.10',
  12: 'tools.drivers.code.12',
  14: 'tools.drivers.code.14',
  18: 'tools.drivers.code.18',
  19: 'tools.drivers.code.19',
  21: 'tools.drivers.code.21',
  22: 'tools.drivers.code.22',
  24: 'tools.drivers.code.24',
  28: 'tools.drivers.code.28',
  31: 'tools.drivers.code.31',
}
const errorCodeText = (t: Translate, code: number) =>
  driverCodeKeys[code] ? t(driverCodeKeys[code]) : t('tools.drivers.code.other', { code: num(code) })

export function DriversPanel() {
  const { t } = useI18n()
  const { data, loading, error, reload } = usePolled<DriverReport>(() => backend.drivers(), 30000)
  const [filter, setFilter] = useState<DriverFilter>('all')

  if (!data) return <FirstLoad
    title={t('tools.drivers.panelTitle')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('tools.drivers.emptyTitle')}
    emptyDetail={t('tools.drivers.emptyDetail')}
  />

  const devices = data.devices ?? []
  const problems = devices.filter((device) => device.problem || device.errorCode !== 0)
  const shown = devices.filter((device) => filter === 'problems'
    ? device.problem || device.errorCode !== 0
    : filter === 'unsigned' ? !device.signed : true)

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><HardDrive size={20} /></span><div><span>{t('tools.drivers.devices')}</span><strong>{num(data.total)}</strong><em>{t('tools.drivers.devicesCaption')}</em></div></div>
      <div className="metric-card"><span className="metric-icon tool-tone-warn"><AlertTriangle size={20} /></span><div><span>{t('tools.drivers.problemDevices')}</span><strong>{num(data.problemCount)}</strong><em>{t('tools.drivers.problemDevicesCaption')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Info size={20} /></span><div><span>{t('tools.drivers.unknownDevices')}</span><strong>{num(data.unknownCount)}</strong><em>{t('tools.drivers.unknownDevicesCaption')}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><ShieldCheck size={20} /></span><div><span>{t('tools.drivers.unsignedDrivers')}</span><strong>{num(data.unsignedCount)}</strong><em>{t('tools.drivers.unsignedDriversCaption')}</em></div></div>
    </div>

    {data.error && <div className="inline-notice tool-warning"><AlertTriangle size={16} /><span><strong>{t('tools.drivers.reportedError')}</strong> {data.error}</span></div>}

    {devices.length === 0
      ? <Panel title={t('tools.drivers.table')}><EmptyState title={t('tools.drivers.noDevices')} detail={t('tools.drivers.noDevicesDetail')} /></Panel>
      : <>
        <Panel title={t('tools.drivers.problemPanel')} subtitle={t('tools.drivers.problemPanelSubtitle')}>
          {problems.length
            ? <div className="table-wrap"><table className="data-table"><thead><tr>
              <th>{t('tools.drivers.colDevice')}</th>
              <th>{t('tools.drivers.colClass')}</th>
              <th>{t('tools.drivers.colStatus')}</th>
              <th>{t('tools.drivers.colError')}</th>
            </tr></thead><tbody>
              {problems.map((device, index) => <tr key={`${device.deviceId}-${device.name}-${index}`}>
                <td><strong className="process-name" dir="auto">{device.name}</strong></td>
                <td dir="auto">{device.class || '—'}</td>
                <td dir="auto">{device.status || '—'}</td>
                <td><span className="tool-code">{num(device.errorCode)}</span><small className="tool-code-note" dir="auto">{errorCodeText(t, device.errorCode)}</small></td>
              </tr>)}
            </tbody></table></div>
            : <EmptyState title={t('tools.drivers.noProblem')} detail={t('tools.drivers.noProblemDetail')} />}
        </Panel>

        <Panel
          title={t('tools.drivers.table')}
          subtitle={t('tools.drivers.tableSubtitle', { shown: num(shown.length), total: num(devices.length) })}
          action={<select className="filter-select" value={filter} onChange={(event) => setFilter(event.target.value as DriverFilter)} aria-label={t('tools.drivers.filterAria')}>
            <option value="all">{t('tools.drivers.filterAll')}</option>
            <option value="problems">{t('tools.drivers.filterProblems')}</option>
            <option value="unsigned">{t('tools.drivers.filterUnsigned')}</option>
          </select>}
        >
          {shown.length
            ? <div className="table-wrap" style={{ maxHeight: 460, overflowY: 'auto' }}><table className="data-table"><thead><tr>
              <th>{t('tools.drivers.colDevice')}</th>
              <th>{t('tools.drivers.colClass')}</th>
              <th>{t('tools.drivers.colVersion')}</th>
              <th>{t('tools.drivers.colDate')}</th>
              <th>{t('tools.drivers.colSigned')}</th>
            </tr></thead><tbody>
              {shown.map((device, index) => <tr key={`${device.deviceId}-${index}`}>
                <td><strong className="process-name" dir="auto">{device.name}</strong></td>
                <td dir="auto">{device.class || '—'}</td>
                <td>{device.driverVersion || '—'}</td>
                <td>{dateOf(device.driverDate)}</td>
                <td>{device.signed
                  ? <StatePill state="ok">{t('tools.drivers.signed')}</StatePill>
                  : <StatePill state="warn">{t('tools.drivers.unsigned')}</StatePill>}</td>
              </tr>)}
            </tbody></table></div>
            : <EmptyState title={t('tools.drivers.noMatch')} detail={t('tools.drivers.noMatchDetail')} />}
        </Panel>
      </>}
  </div>
}

// ─── C. Automation ─────────────────────────────────────────────────────────

const AUTOMATION_METRICS = ['cpu', 'memory', 'temperature', 'diskBusy', 'diskFree']
const AUTOMATION_OPERATORS = ['gt', 'gte', 'lt', 'lte']
const SEVERITIES: string[] = ['critical', 'warning', 'notice', 'info']

const metricKeys: Record<string, string> = {
  cpu: 'tools.auto.metric.cpu',
  memory: 'tools.auto.metric.memory',
  temperature: 'tools.auto.metric.temperature',
  diskBusy: 'tools.auto.metric.diskBusy',
  diskFree: 'tools.auto.metric.diskFree',
}
const metricLabel = (t: Translate, value: string) => metricKeys[value] ? t(metricKeys[value]) : value

const operatorKeys: Record<string, string> = {
  gt: 'tools.auto.op.gt',
  gte: 'tools.auto.op.gte',
  lt: 'tools.auto.op.lt',
  lte: 'tools.auto.op.lte',
}
const operatorLabel = (t: Translate, value: string) => operatorKeys[value] ? t(operatorKeys[value]) : value

/** Percent metrics and temperature are the only two units this engine measures. */
const unitOf = (t: Translate, metric: string) => metric === 'temperature' ? ` ${t('tools.auto.unitCelsius')}` : '%'

const sentenceOf = (t: Translate, rule: AutomationRule) => t('tools.auto.sentence', {
  metric: metricLabel(t, rule.metric),
  operator: operatorLabel(t, rule.operator),
  threshold: num(rule.threshold),
  unit: unitOf(t, rule.metric),
  duration: t('tools.auto.duration', { n: rule.durationSec }),
})

const alertSentence = (t: Translate, alert: AutomationAlert) => t('tools.auto.alertSentence', {
  metric: metricLabel(t, alert.metric),
  value: alert.metric === 'temperature' ? temperatureValue(alert.value) : `${num(alert.value)}%`,
  operator: operatorLabel(t, alert.operator),
  threshold: alert.metric === 'temperature' ? temperatureValue(alert.threshold) : `${num(alert.threshold)}%`,
})

/** Backend severities are strings; an unexpected one is shown as "info" rather
 *  than breaking the badge. */
const severityOf = (value: string): Severity =>
  SEVERITIES.includes(value) ? value as Severity : 'info'

interface RuleFormState {
  id: string
  enabled: boolean
  metric: string
  operator: string
  threshold: string
  durationSec: string
  cooldownSec: string
  label: string
  createdAt: number
}

const emptyForm = (): RuleFormState => ({
  id: '', enabled: true, metric: 'memory', operator: 'gt', threshold: '90', durationSec: '10', cooldownSec: '60', label: '', createdAt: 0,
})

const formOf = (rule: AutomationRule): RuleFormState => ({
  id: rule.id,
  enabled: rule.enabled,
  metric: rule.metric,
  operator: rule.operator,
  threshold: String(rule.threshold),
  durationSec: String(rule.durationSec),
  cooldownSec: String(rule.cooldownSec),
  label: rule.label,
  createdAt: rule.createdAt,
})

export function AutomationPage() {
  const { t } = useI18n()
  const { data, loading, error, reload, set } = usePolled<AutomationState>(() => backend.automation(), 5000)
  const [form, setForm] = useState<RuleFormState | null>(null)
  const [formError, setFormError] = useState('')
  const [busy, setBusy] = useState('')
  const [message, setMessage] = useState('')

  if (!data) return <FirstLoad
    title={t('tools.auto.panelTitle')}
    loading={loading}
    error={error}
    onRetry={reload}
    emptyTitle={t('tools.auto.values')}
    emptyDetail={t('tools.auto.valuesSubtitle')}
  />

  const rules = data.rules ?? []
  const alerts = [...(data.alerts ?? [])].sort((a, b) => b.at - a.at)
  const values = data.values ?? {}
  const valueOf = (key: string) => {
    const raw = values[key]
    return typeof raw === 'number' && Number.isFinite(raw) ? raw : null
  }

  /** Edits one field of the open form without reading a possibly stale copy. */
  const patchForm = (patch: Partial<RuleFormState>) =>
    setForm((current) => current ? { ...current, ...patch } : current)

  const report = (next: AutomationState) => {
    set(next)
    if (next.storageError) setMessage(`${t('tools.auto.storageProblem')} ${next.storageError}`)
  }

  const toggleRule = async (rule: AutomationRule) => {
    setBusy(rule.id)
    setMessage('')
    try {
      report(await backend.saveAutomationRule({ ...rule, enabled: !rule.enabled }))
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : t('tools.auto.toggleFailed'))
    } finally {
      setBusy('')
    }
  }

  const removeRule = async (rule: AutomationRule) => {
    setBusy(rule.id)
    setMessage('')
    try {
      report(await backend.deleteAutomationRule(rule.id))
      if (form && form.id === rule.id) setForm(null)
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : t('tools.auto.deleteFailed'))
    } finally {
      setBusy('')
    }
  }

  const clearAlerts = async () => {
    setBusy('alerts')
    setMessage('')
    try {
      report(await backend.clearAutomationAlerts())
    } catch (cause) {
      setMessage(cause instanceof Error ? cause.message : t('tools.auto.clearFailed'))
    } finally {
      setBusy('')
    }
  }

  // An empty id asks the backend to create a rule; an existing id updates that
  // rule in place. Numbers are validated here so a typo never reaches the engine.
  const saveRule = async () => {
    if (!form) return
    const threshold = Number(form.threshold.trim())
    if (!form.threshold.trim() || !Number.isFinite(threshold)) { setFormError(t('tools.auto.invalidThreshold')); return }
    const duration = Number(form.durationSec.trim())
    if (!Number.isInteger(duration) || duration <= 0) { setFormError(t('tools.auto.invalidDuration')); return }
    const cooldown = Number(form.cooldownSec.trim())
    if (!Number.isInteger(cooldown) || cooldown < 0) { setFormError(t('tools.auto.invalidCooldown')); return }

    setFormError('')
    setMessage('')
    setBusy('form')
    try {
      const next = await backend.saveAutomationRule({
        id: form.id,
        enabled: form.enabled,
        metric: form.metric,
        operator: form.operator,
        threshold,
        durationSec: duration,
        cooldownSec: cooldown,
        label: form.label.trim(),
        createdAt: form.createdAt,
      })
      report(next)
      // A rejected rule comes back as a storage error and is not in the list,
      // so the form stays open with the input the user can correct.
      if (!next.storageError) setForm(null)
    } catch (cause) {
      setFormError(cause instanceof Error ? cause.message : t('tools.auto.saveFailed'))
    } finally {
      setBusy('')
    }
  }

  return <div className="page-stack">
    <Panel title={t('tools.auto.values')} subtitle={t('tools.auto.valuesSubtitle')}>
      <div className="timeline-summary" style={{ marginBottom: 0 }}>
        <div className="timeline-stat"><span>{t('tools.auto.cpu')}</span><strong>{percentValue(valueOf('cpu'))}</strong></div>
        <div className="timeline-stat"><span>{t('tools.auto.memory')}</span><strong>{percentValue(valueOf('memory'))}</strong></div>
        <div className="timeline-stat"><span>{t('tools.auto.temperature')}</span><strong>{temperatureValue(valueOf('temperature'))}</strong></div>
        <div className="timeline-stat"><span>{t('tools.auto.diskBusy')}</span><strong>{percentValue(valueOf('diskBusy'))}</strong></div>
        <div className="timeline-stat"><span>{t('tools.auto.diskFree')}</span><strong>{percentValue(valueOf('diskFree'))}</strong></div>
      </div>
    </Panel>

    {message && <div className="inline-notice tool-warning"><Info size={16} /><span>{message}</span></div>}

    <Panel
      title={t('tools.auto.rules')}
      subtitle={t('tools.auto.rulesSubtitle')}
      action={<button className="primary-button" style={{ marginTop: 0 }} onClick={() => { setForm(emptyForm()); setFormError('') }} disabled={Boolean(busy)}><Plus size={14} /> {t('tools.auto.addRule')}</button>}
    >
      {form && <form className="tool-form" onSubmit={(event) => { event.preventDefault(); void saveRule() }}>
        <div className="tool-form-head"><strong>{form.id ? t('tools.auto.editRule') : t('tools.auto.newRule')}</strong></div>
        <label className="tool-field">
          <span>{t('tools.auto.metric')}</span>
          <select className="tool-input" value={form.metric} onChange={(event) => patchForm({ metric: event.target.value })}>
            {AUTOMATION_METRICS.map((metric) => <option key={metric} value={metric}>{metricLabel(t, metric)}</option>)}
          </select>
        </label>
        <label className="tool-field">
          <span>{t('tools.auto.operator')}</span>
          <select className="tool-input" value={form.operator} onChange={(event) => patchForm({ operator: event.target.value })}>
            {AUTOMATION_OPERATORS.map((operator) => <option key={operator} value={operator}>{operatorLabel(t, operator)}</option>)}
          </select>
        </label>
        <label className="tool-field">
          <span>{t('tools.auto.threshold')}</span>
          <input className="tool-input" inputMode="decimal" value={form.threshold} onChange={(event) => patchForm({ threshold: event.target.value })} aria-label={t('tools.auto.threshold')} />
        </label>
        <label className="tool-field">
          <span>{t('tools.auto.durationSec')}</span>
          <input className="tool-input" inputMode="numeric" value={form.durationSec} onChange={(event) => patchForm({ durationSec: event.target.value })} aria-label={t('tools.auto.durationSec')} />
        </label>
        <label className="tool-field">
          <span>{t('tools.auto.cooldownSec')}</span>
          <input className="tool-input" inputMode="numeric" value={form.cooldownSec} onChange={(event) => patchForm({ cooldownSec: event.target.value })} aria-label={t('tools.auto.cooldownSec')} />
        </label>
        <label className="tool-field tool-field-wide">
          <span>{t('tools.auto.label')}</span>
          <input className="tool-input" value={form.label} maxLength={80} placeholder={t('tools.auto.labelPlaceholder')} onChange={(event) => patchForm({ label: event.target.value })} aria-label={t('tools.auto.label')} />
        </label>
        {formError && <p className="tool-form-error" dir="auto">{formError}</p>}
        <div className="tool-form-actions">
          <button className="primary-button" type="submit" disabled={busy === 'form'}>{busy === 'form' ? t('tools.auto.saving') : t('tools.auto.save')}</button>
          <button className="secondary-button" type="button" onClick={() => { setForm(null); setFormError('') }} disabled={busy === 'form'}>{t('tools.auto.cancel')}</button>
        </div>
      </form>}

      {rules.length
        ? <div className="tool-rules">{rules.map((rule) => <article className="tool-rule" key={rule.id}>
          <div className="tool-rule-body">
            <div className="tool-rule-head">
              <button
                role="switch"
                aria-checked={rule.enabled}
                aria-label={rule.enabled ? t('tools.auto.enabled') : t('tools.auto.disabled')}
                className={`switch ${rule.enabled ? 'switch-on' : ''}`}
                onClick={() => void toggleRule(rule)}
                disabled={busy === rule.id}
              ><i /></button>
              <strong dir="auto">{rule.label || sentenceOf(t, rule)}</strong>
              <StatePill state={rule.enabled ? 'ok' : 'off'}>{rule.enabled ? t('tools.auto.enabled') : t('tools.auto.disabled')}</StatePill>
            </div>
            {rule.label !== '' && <p className="tool-rule-sentence" dir="auto">{sentenceOf(t, rule)}</p>}
            <small className="tool-rule-meta">{t('tools.auto.ruleMeta', {
              cooldown: t('tools.auto.duration', { n: rule.cooldownSec }),
            })}</small>
          </div>
          <div className="tool-rule-actions">
            <button className="text-link" onClick={() => { setForm(formOf(rule)); setFormError('') }} disabled={Boolean(busy)}><Pencil size={13} /> {t('tools.auto.edit')}</button>
            <button className="row-action" onClick={() => void removeRule(rule)} disabled={busy === rule.id}><Trash2 size={12} /> {t('tools.auto.delete')}</button>
          </div>
        </article>)}</div>
        : <EmptyState title={t('tools.auto.noRules')} detail={t('tools.auto.noRulesDetail')} />}
    </Panel>

    <Panel
      title={t('tools.auto.alerts')}
      subtitle={t('tools.auto.alertsSubtitle')}
      action={alerts.length
        ? <button className="secondary-button" style={{ marginTop: 0 }} onClick={() => void clearAlerts()} disabled={busy === 'alerts'}><Trash2 size={13} /> {t('tools.auto.clearAlerts')}</button>
        : undefined}
    >
      {alerts.length
        ? <div className="tool-alerts">{alerts.map((alert) => {
          const rule = rules.find((entry) => entry.id === alert.ruleId)
          return <article className="tool-alert" key={alert.id}>
            <SeverityBadge severity={severityOf(alert.severity)} />
            <div className="tool-alert-body">
              <p dir="auto">{alertSentence(t, alert)}</p>
              <small>{dateTimeOf(alert.at)}{rule && rule.label ? ` · ${rule.label}` : ''}</small>
            </div>
          </article>
        })}</div>
        : <EmptyState title={t('tools.auto.noAlerts')} detail={t('tools.auto.noAlertsDetail')} />}
    </Panel>
  </div>
}

// ─── D. Global alert banner ────────────────────────────────────────────────

/** One alert, shown above every page until it is dismissed. It exists because a
 *  rule is only useful if it is noticed; nothing here leaves the app, so there
 *  are no OS notifications to configure. */
export function AlertBanner({ onOpen }: { onOpen: () => void }) {
  const { t } = useI18n()
  const { data } = usePolled<AutomationState>(() => backend.automation(), 10000)
  const [dismissed, setDismissed] = useState<string[]>([])

  const pending = (data?.alerts ?? []).filter((alert) => !dismissed.includes(alert.id))
  const newest = pending.length ? pending.reduce((latest, alert) => alert.at > latest.at ? alert : latest) : null
  if (!newest) return null

  return <div className="inline-notice tool-banner">
    <BellRing size={16} />
    <span className="tool-banner-copy" dir="auto">
      <strong>{alertSentence(t, newest)}</strong>
      {pending.length > 1 && <small>{t('tools.banner.more', { n: num(pending.length - 1) })}</small>}
    </span>
    <span className="tool-banner-actions">
      <button className="text-link" onClick={onOpen}>{t('tools.banner.open')}</button>
      <button
        className="tool-banner-dismiss"
        onClick={() => setDismissed((ids) => [...ids, newest.id])}
        aria-label={t('tools.banner.dismiss')}
        title={t('tools.banner.dismiss')}
      ><X size={13} /></button>
    </span>
  </div>
}
