import { useEffect, useMemo, useState } from 'react'
import { Activity, ArrowDown, ArrowRight, ArrowUp, ArrowUpDown, Check, ChevronRight, CircleGauge, Cpu, Database, Download, Gauge, HardDrive, MemoryStick, Monitor, Network, Pause, Play, RefreshCw, Search, Settings2, ShieldCheck, SlidersHorizontal, Square, X, Zap } from 'lucide-react'
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from 'recharts'
import type { AdapterInfo, AppInfo, DriveInfo, HardwareInfo, Overview, PageId, ProcessInfo, TabId, Theme, TimeRange } from '../types'
import { NetworkChart, PerformanceChart } from '../components/Charts'
import { EmptyState, Panel, StatCard } from '../components/ui'
import { useSeries } from '../hooks/useSeries'
import { useI18n } from '../i18n'
import logo from '../assets/logo.png'
import { capacityParts, driveUsage, formatBytes, formatGB, formatMHz, formatPercent, formatRate, trendPoints, trendRate } from '../services/format'

const ranges: TimeRange[] = ['1m', '5m', '15m', '1h', '6h', '24h']
const goLink = (label: string, onClick: () => void) => <button className="text-link" onClick={onClick}>{label}<ArrowRight size={14} /></button>

/** Navigate to a page, optionally opening one of its tabs. */
type Navigate = (page: PageId, tab?: TabId) => void

/** Everything the pages read. Assembled in one place so a page cannot quietly
 *  fall back to a literal. */
export interface PageData {
  overview: Overview
  processes: ProcessInfo[]
  hardware: HardwareInfo | null
  appInfo: AppInfo | null
}

export function StorageDonut({ drive }: { drive: DriveInfo }) {
  const { t } = useI18n()
  const percent = driveUsage(drive.used, drive.total)
  const data = [{ name: t('pages.common.used'), value: drive.used, color: '#328cff' }, { name: t('pages.common.free'), value: Math.max(0, drive.total - drive.used), color: 'var(--donut-track)' }]
  return <div className="donut-wrap"><ResponsiveContainer width="100%" height="100%"><PieChart><Pie data={data} dataKey="value" nameKey="name" innerRadius="70%" outerRadius="94%" paddingAngle={2} stroke="none" startAngle={90} endAngle={-270}>{data.map((entry) => <Cell key={entry.name} fill={entry.color} />)}</Pie><Tooltip contentStyle={{ background: 'var(--tooltip)', border: '1px solid var(--line)', borderRadius: 9, color: 'var(--text)', fontSize: 12 }} /></PieChart></ResponsiveContainer><div className="donut-center"><strong>{percent}%</strong><span>{t('pages.common.used')}</span></div></div>
}

export function ProcessTable({ data, compact = false, onKill }: { data: ProcessInfo[]; compact?: boolean; onKill?: (process: ProcessInfo) => Promise<string> }) {
  const { t } = useI18n()
  const [sort, setSort] = useState<'cpu' | 'memory'>('cpu')
  const [direction, setDirection] = useState<'asc' | 'desc'>('desc')
  const [pending, setPending] = useState<number | null>(null)
  const [failure, setFailure] = useState<{ pid: number; message: string } | null>(null)

  const visible = [...data].sort((a, b) => direction === 'desc' ? b[sort] - a[sort] : a[sort] - b[sort]).slice(0, compact ? 5 : undefined)
  const changeSort = (column: 'cpu' | 'memory') => { if (sort === column) setDirection(direction === 'desc' ? 'asc' : 'desc'); else { setSort(column); setDirection('desc') } }

  const end = async (process: ProcessInfo) => {
    if (!onKill) return
    setPending(process.pid)
    setFailure(null)
    const message = await onKill(process)
    setPending(null)
    if (message) setFailure({ pid: process.pid, message })
  }

  return <>
    <div className="table-wrap"><table className="data-table"><thead><tr><th>{t('pages.process.table.process')} <span className="subtle-sort">⌄</span></th><th><button onClick={() => changeSort('cpu')}>{t('pages.process.table.cpu')} {sort === 'cpu' ? (direction === 'desc' ? '↓' : '↑') : <ArrowUpDown size={12} />}</button></th><th><button onClick={() => changeSort('memory')}>{t('pages.process.table.memory')} {sort === 'memory' ? (direction === 'desc' ? '↓' : '↑') : <ArrowUpDown size={12} />}</button></th><th>{t('pages.process.table.status')}</th>{!compact && <th>{t('pages.process.table.action')}</th>}</tr></thead><tbody>{visible.map((process) => <tr key={process.pid}><td><span className={`process-app-icon app-${process.name.split('.')[0]}`}>{process.icon}</span><strong className="process-name">{process.name}</strong></td><td>{process.cpu.toFixed(1)}%</td><td>{process.memory.toFixed(1)} MB</td><td><span className={`status-label ${process.status === 'Suspended' ? 'status-paused' : ''}`}><i />{process.status}</span></td>{!compact && <td><button className="row-action" onClick={() => void end(process)} disabled={pending === process.pid} aria-label={t('pages.process.table.endAria', { name: process.name })} title={t('pages.process.table.endTitle', { pid: process.pid })}>{pending === process.pid ? <RefreshCw size={14} className="spin-once" /> : <X size={14} />} {t('pages.process.table.end')}</button></td>}</tr>)}</tbody></table>{!visible.length && <EmptyState title={t('pages.process.table.emptyTitle')} detail={t('pages.process.table.emptyDetail')} />}</div>
    {failure && <div className="inline-notice"><ShieldCheck size={16} /><span><strong>{t('pages.process.table.failed', { pid: failure.pid })}</strong> {failure.message}</span></div>}
  </>
}

export function Dashboard({ data, onNavigate }: { data: PageData; onNavigate: Navigate }) {
  const { t } = useI18n()
  const [range, setRange] = useState<TimeRange>('15m')
  const { metrics } = useSeries(range)
  const { cpu, memory, storage, network, system, topProcesses } = data.overview
  const drives = storage.drives ?? []
  const systemDrive = drives.find((drive) => drive.isSystem) ?? drives[0]
  const rate = formatRate(network.downloadBps + network.uploadBps)

  return <>
    <div className="stats-grid">
      <StatCard kind="cpu" label={t('pages.dashboard.cpuUsage')} value={formatPercent(cpu.usage)} change={trendPoints(metrics, 'cpu')} points={metrics} color="#31b8ff" />
      <StatCard kind="memory" label={t('pages.dashboard.ramUsage')} value={formatPercent(memory.usedPercent)} change={trendPoints(metrics, 'memory')} points={metrics} color="#ad65ff" />
      <StatCard kind="disk" label={t('pages.dashboard.diskUsage')} value={formatPercent(storage.usedPercent)} change={trendPoints(metrics, 'disk')} points={metrics} color="#27d5df" />
      <StatCard kind="network" label={t('pages.dashboard.networkIo')} value={`${rate.value} ${rate.unit}`} change={trendRate(metrics, t('format.noChange'))} points={metrics} color="#39dda2" />
    </div>
    <div className="dashboard-grid">
      <Panel className="performance-panel" title={t('pages.dashboard.performanceOverview')} action={<div className="range-switch">{ranges.map((item) => <button key={item} onClick={() => setRange(item)} className={range === item ? 'selected' : ''}>{item}</button>)}</div>}><div className="chart-legend"><span><i className="legend-cpu" />{t('pages.dashboard.legendCpu')}</span><span><i className="legend-memory" />{t('pages.dashboard.legendRam')}</span><span><i className="legend-disk" />{t('pages.dashboard.legendDisk')}</span></div><PerformanceChart data={metrics} /></Panel>
      <Panel className="system-panel" title={t('pages.dashboard.systemInformation')} action={<span className="panel-icon"><Monitor size={17} /></span>}><div className="system-overview"><div className="windows-mark"><span /><span /><span /><span /></div><div className="system-list"><div><span>{t('pages.dashboard.os')}</span><strong>{system.osName || '—'}</strong></div><div><span>{t('pages.common.version')}</span><strong>{[system.osVersion, system.osBuild && t('pages.dashboard.build', { build: system.osBuild })].filter(Boolean).join(' · ') || '—'}</strong></div><div><span>{t('pages.dashboard.architecture')}</span><strong>{system.architecture || '—'}</strong></div><div><span>{t('pages.dashboard.processor')}</span><strong>{cpu.model || '—'}</strong></div><div><span>{t('pages.dashboard.memory')}</span><strong>{formatGB(memory.total)}{memory.memoryType ? ` ${memory.memoryType}` : ''}</strong></div></div></div><div className="panel-bottom-link">{goLink(t('pages.dashboard.viewHardware'), () => onNavigate('thermal', 'hardware'))}</div></Panel>
      <Panel className="process-panel" title={t('pages.dashboard.topProcesses')} action={goLink(t('pages.dashboard.seeAll'), () => onNavigate('overview', 'processes'))}><ProcessTable data={topProcesses ?? []} compact /></Panel>
      {systemDrive && <Panel className="storage-panel" title={t('pages.dashboard.storageOverview')} action={goLink(t('pages.dashboard.exploreDrives'), () => onNavigate('overview', 'storage'))}><div className="storage-visual"><StorageDonut drive={systemDrive} /><div className="storage-key"><div><i className="key-used" /><span>{t('pages.common.used')}</span><strong>{systemDrive.used.toFixed(1)} GB</strong></div><div><i className="key-free" /><span>{t('pages.common.free')}</span><strong>{(systemDrive.total - systemDrive.used).toFixed(1)} GB</strong></div><div><i className="key-total" /><span>{t('pages.common.total')}</span><strong>{systemDrive.total.toFixed(1)} GB</strong></div></div></div><div className="drive-line"><HardDrive size={15} /><span>{systemDrive.name} ({systemDrive.mount})</span><div className="mini-progress"><i style={{ width: `${driveUsage(systemDrive.used, systemDrive.total)}%` }} /></div></div></Panel>}
    </div>
  </>
}

export function CpuPage({ data }: { data: PageData }) {
  const { t } = useI18n()
  const [range, setRange] = useState<TimeRange>('15m')
  const [core, setCore] = useState(-1)
  const { metrics } = useSeries(range, core)
  const cpu = data.overview.cpu
  const frequency = formatMHz(cpu.currentMhz || cpu.baseMhz)
  const selected = cpu.coreLoads ?? []

  return <div className="page-stack">
    <div className="stats-grid">
      <StatCard kind="cpu" label={t('pages.cpu.totalUtilization')} value={formatPercent(cpu.usage)} change={trendPoints(metrics, 'cpu')} points={metrics} color="#31b8ff" />
      <div className="metric-card"><span className="metric-icon purple"><Cpu size={20} /></span><div><span>{t('pages.cpu.currentFrequency')}</span><strong>{frequency.value} <small>{frequency.unit}</small></strong><em>{t('pages.cpu.base', { value: formatMHz(cpu.baseMhz).value })}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Gauge size={20} /></span><div><span>{t('pages.cpu.packageTemperature')}</span><strong>{cpu.temperature === null ? '—' : Math.round(cpu.temperature)}<small>{cpu.temperature === null ? '' : '°C'}</small></strong><em className={cpu.temperature === null ? undefined : 'good-text'}>{cpu.temperature === null ? cpu.tempSource || t('pages.cpu.notExposed') : cpu.tempSource}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><Zap size={20} /></span><div><span>{t('pages.cpu.processorQueue')}</span><strong>{cpu.queueLength.toFixed(1)} <small>{t('pages.cpu.threads')}</small></strong><em>{t('pages.cpu.threadProcessSummary', { threads: cpu.threadCount, processes: cpu.processCount })}</em></div></div>
    </div>
    <Panel title={t('pages.cpu.processorPerformance')} subtitle={`${core < 0 ? t('pages.cpu.totalUtilization') : t('pages.cpu.coreUtilization', { n: core + 1 })} · ${t('pages.cpu.measuredEverySecond')}`} action={<div className="select-wrap"><SlidersHorizontal size={14} /><select value={core} onChange={(event) => setCore(Number(event.target.value))} aria-label={t('pages.cpu.selectCore')}><option value={-1}>{t('pages.cpu.allCores')}</option>{selected.map((entry) => <option key={entry.index} value={entry.index}>{t('pages.cpu.core', { n: entry.index + 1 })}</option>)}</select></div>}>
      <div className="range-switch standalone">{ranges.map((item) => <button key={item} className={range === item ? 'selected' : ''} onClick={() => setRange(item)}>{item}</button>)}</div>
      <div className="large-chart"><PerformanceChart data={metrics} keys={['cpu']} /></div>
    </Panel>
    <div className="two-col-grid">
      <Panel title={t('pages.cpu.coreActivity')} subtitle={t('pages.cpu.coresSummary', { cores: cpu.cores, threads: cpu.threads })}><div className="core-grid">{selected.map((entry) => <div className="core-tile" key={entry.index}><span>{t('pages.cpu.core', { n: entry.index + 1 })}</span><strong>{entry.load.toFixed(0)}%</strong><div><i style={{ width: `${Math.min(100, entry.load)}%` }} /></div></div>)}</div></Panel>
      <Panel title={t('pages.cpu.processorDetails')} subtitle={t('pages.cpu.readFromFirmware')}><InfoList rows={[[t('pages.cpu.model'), cpu.model || '—'], [t('pages.cpu.vendor'), cpu.vendor || '—'], [t('pages.cpu.coresThreads'), `${cpu.cores} / ${cpu.threads}`], [t('pages.cpu.baseFrequency'), `${formatMHz(cpu.baseMhz).value} GHz`], [t('pages.cpu.cache'), `${(cpu.l2Kb / 1024).toFixed(0)} MB / ${(cpu.l3Kb / 1024).toFixed(0)} MB`], [t('pages.cpu.socket'), cpu.socket || '—']]} /></Panel>
    </div>
  </div>
}

/** `dir="auto"` lets the browser pick the direction from the value itself. In a
 *  right-to-left interface that keeps "5.8 GB DDR4" in order while still letting
 *  a Persian value read correctly. */
export function InfoList({ rows }: { rows: string[][] }) { return <div className="info-list">{rows.map(([label, value]) => <div key={label}><span>{label}</span><strong dir="auto">{value}</strong></div>)}</div> }

export function MemoryPage({ data }: { data: PageData }) {
  const { t } = useI18n()
  const [unit, setUnit] = useState<'GB' | 'MB'>('GB')
  const memory = data.overview.memory
  const { metrics } = useSeries('15m')
  const show = (bytes: number) => unit === 'GB' ? formatGB(bytes) : `${Math.round(bytes / (1024 * 1024))} MB`
  const total = memory.total || 1
  const share = (bytes: number) => `${Math.min(100, (bytes / total) * 100).toFixed(1)}%`

  return <div className="page-stack">
    <div className="stats-grid">
      <StatCard kind="memory" label={t('pages.common.memoryInUse')} value={formatGB(memory.used)} change={trendPoints(metrics, 'memory')} points={metrics} color="#ad65ff" />
      <div className="metric-card"><span className="metric-icon teal"><MemoryStick size={20} /></span><div><span>{t('pages.memory.available')}</span><strong>{capacityParts(memory.available).value} <small>{capacityParts(memory.available).unit}</small></strong><em>{t('pages.memory.ofTotal', { total: formatGB(memory.total) })}</em></div></div>
      <div className="metric-card"><span className="metric-icon blue"><Database size={20} /></span><div><span>{t('pages.memory.committed')}</span><strong>{capacityParts(memory.committed).value} <small>{capacityParts(memory.committed).unit}</small></strong><em>{memory.commitLimit > 0 ? t('pages.memory.limit', { limit: formatGB(memory.commitLimit) }) : t('pages.memory.commitLimitUnavailable')}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><Gauge size={20} /></span><div><span>{t('pages.memory.speed')}</span><strong>{memory.speedMts > 0 ? memory.speedMts : '—'} <small>MT/s</small></strong><em>{[memory.memoryType, memory.formFactor !== 'Unknown' ? memory.formFactor : ''].filter(Boolean).join(' · ') || t('pages.common.notReportedByFirmware')}</em></div></div>
    </div>
    <Panel title={t('pages.memory.composition')} subtitle={t('pages.memory.compositionSubtitle')} action={<button className="unit-button" onClick={() => setUnit(unit === 'GB' ? 'MB' : 'GB')}>{unit} <ChevronRight size={13} /></button>}>
      <div className="memory-bar"><i style={{ width: share(memory.used) }} /><i style={{ width: share(memory.cached) }} /><i style={{ width: share(memory.hardwareReserved) }} /><i style={{ width: share(memory.available) }} /></div>
      <div className="memory-legend"><span><i className="legend-cpu" />{t('pages.memory.legendInUse')} <strong>{show(memory.used)}</strong></span><span><i className="legend-memory" />{t('pages.memory.legendCached')} <strong>{show(memory.cached)}</strong></span><span><i className="legend-disk" />{t('pages.memory.legendReserved')} <strong>{show(memory.hardwareReserved)}</strong></span><span><i className="legend-free" />{t('pages.memory.legendAvailable')} <strong>{show(memory.available)}</strong></span></div>
      <div className="memory-summary"><div><span>{t('pages.memory.slotsUsed')}</span><strong>{memory.slotsTotal > 0 ? t('pages.memory.slotsValue', { used: memory.slotsUsed, total: memory.slotsTotal }) : '—'}</strong></div><div><span>{t('pages.memory.formFactor')}</span><strong>{memory.formFactor || '—'}</strong></div><div><span>{t('pages.memory.hardwareReserved')}</span><strong>{formatGB(memory.hardwareReserved)}</strong></div><div><span>{t('pages.memory.memoryType')}</span><strong>{memory.memoryType || '—'}</strong></div></div>
    </Panel>
    <div className="two-col-grid">
      <Panel title={t('pages.memory.history')} subtitle={t('pages.memory.historySubtitle')}><div className="large-chart"><PerformanceChart data={metrics} keys={['memory']} /></div></Panel>
      <Panel title={t('pages.memory.topConsumers')} subtitle={t('pages.memory.topConsumersSubtitle')}><ProcessTable data={data.processes} compact /></Panel>
    </div>
  </div>
}

export function StoragePage({ data }: { data: PageData }) {
  const { t } = useI18n()
  const drives = data.overview.storage.drives ?? []
  const storage = data.overview.storage
  const [selected, setSelected] = useState(() => (drives.find((drive) => drive.isSystem) ?? drives[0])?.mount ?? '')
  const [filter, setFilter] = useState('All drives')
  const visible = drives.filter((drive) => filter === 'All drives' || drive.type.includes(filter))
  const current = drives.find((drive) => drive.mount === selected) ?? drives[0]
  const total = capacityParts(storage.totalBytes)
  const used = capacityParts(storage.usedBytes)
  const { metrics } = useSeries('15m')

  if (!drives.length) return <div className="page-stack"><Panel title={t('pages.storage.driveOverview')}><EmptyState title={t('pages.storage.noVolumes')} detail={t('pages.storage.noVolumesDetail')} /></Panel></div>

  const health = drives.every((drive) => drive.health === 'Healthy') ? 'pages.storage.healthGood' : drives.some((drive) => drive.health === 'Warning' || drive.health === 'Unhealthy') ? 'pages.storage.healthAttention' : 'pages.storage.healthUnknown'

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><HardDrive size={20} /></span><div><span>{t('pages.storage.totalCapacity')}</span><strong>{total.value} <small>{total.unit}</small></strong><em>{storage.volumeCount === 1 ? t('pages.storage.acrossOneVolume', { n: storage.volumeCount }) : t('pages.storage.acrossVolumes', { n: storage.volumeCount })}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><Database size={20} /></span><div><span>{t('pages.storage.spaceUsed')}</span><strong>{used.value} <small>{used.unit}</small></strong><em>{t('pages.storage.ofTotalCapacity', { percent: formatPercent(storage.usedPercent) })}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><Check size={20} /></span><div><span>{t('pages.storage.driveHealth')}</span><strong className="health-value">{t(health)}</strong><em>{drives[0].health === 'Unknown' ? t('pages.common.notReportedByFirmware') : t('pages.storage.reportedByDriver')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Zap size={20} /></span><div><span>{t('pages.storage.systemDrive')}</span><strong>{drives.find((drive) => drive.isSystem)?.type ?? '—'}</strong><em>{drives.find((drive) => drive.isSystem)?.mount ?? '—'}</em></div></div>
    </div>
    <Panel title={t('pages.storage.driveOverview')} subtitle={t('pages.storage.selectVolume')} action={<select className="filter-select" value={filter} onChange={(event) => setFilter(event.target.value)}><option value="All drives">{t('pages.storage.allDrives')}</option><option value="SSD">SSD</option><option value="HDD">HDD</option></select>}>
      <div className="drive-grid">{visible.map((drive) => <button key={drive.mount} onClick={() => setSelected(drive.mount)} className={`drive-card ${selected === drive.mount ? 'drive-selected' : ''}`}><div className="drive-card-top"><span className="drive-symbol"><HardDrive size={19} /></span><span className="drive-type">{drive.type}</span></div><strong>{drive.name} <small>({drive.mount})</small></strong><span className="drive-capacity">{t('pages.storage.usedOfTotal', { used: drive.used.toFixed(1), total: drive.total.toFixed(1) })}</span><div className="drive-progress"><i style={{ width: `${driveUsage(drive.used, drive.total)}%` }} /></div><span className="drive-percent">{t('pages.storage.percentUsed', { percent: driveUsage(drive.used, drive.total) })} <span>{t('pages.storage.gbFree', { amount: (drive.total - drive.used).toFixed(1) })}</span></span></button>)}</div>
      <div className="selected-drive-detail"><StorageDonut drive={current} /><div><span className="eyebrow">{t('pages.storage.selectedVolume')} · {current.mount}</span><h3>{current.name}</h3><p>{current.type} · {t('pages.storage.capacity', { amount: current.total.toFixed(1) })} · {current.fileSystem || t('pages.storage.unknownFilesystem')}</p><div className="detail-stats"><span><i className="key-used" />{t('pages.common.used')} <strong>{current.used.toFixed(1)} GB</strong></span><span><i className="key-free" />{t('pages.common.free')} <strong>{(current.total - current.used).toFixed(1)} GB</strong></span></div></div><div className="health-chip"><ShieldCheck size={16} />{current.health === 'Unknown' ? t('pages.storage.healthNotReported') : t('pages.storage.status', { status: current.health })}</div></div>
    </Panel>
    <Panel title={t('pages.storage.activity')} subtitle={t('pages.storage.activitySubtitle')}><div className="large-chart"><PerformanceChart data={metrics} keys={['disk']} /></div></Panel>
  </div>
}

export function NetworkPage({ data }: { data: PageData }) {
  const { t } = useI18n()
  const network = data.overview.network
  const adapters = network.adapters ?? []
  const [selectedName, setSelectedName] = useState(() => network.activeAdapter || adapters[0]?.name || '')
  const [paused, setPaused] = useState(false)
  const { traffic } = useSeries('15m')

  const adapter: AdapterInfo | undefined = adapters.find((entry) => entry.name === selectedName) ?? adapters[0]
  const download = formatRate(network.downloadBps)
  const upload = formatRate(network.uploadBps)
  const latency = network.latencyMs === null ? '—' : network.latencyMs.toFixed(0)

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><Download size={20} /></span><div><span>{t('pages.network.downloadRate')}</span><strong>{download.value} <small>{download.unit}</small></strong><em className="good-text"><ArrowDown size={12} /> {network.activeAdapter || t('pages.network.noActiveAdapter')}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><ArrowUp size={20} /></span><div><span>{t('pages.network.uploadRate')}</span><strong>{upload.value} <small>{upload.unit}</small></strong><em>{t('pages.network.receivedSinceBoot', { amount: formatBytes(network.totalRecv) })}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><Network size={20} /></span><div><span>{t('pages.network.activeConnections')}</span><strong>{network.connections}</strong><em>{t('pages.network.establishedSockets')}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><CircleGauge size={20} /></span><div><span>{t('pages.network.latency')}</span><strong>{latency} <small>ms</small></strong><em className={network.latencyMs === null ? undefined : 'good-text'}>{network.latencySource || t('pages.network.notMeasured')}</em></div></div>
    </div>
    <Panel title={t('pages.network.traffic')} subtitle={t('pages.network.trafficSubtitle')} action={<div className="panel-action-buttons"><select className="filter-select" value={adapter?.name ?? ''} onChange={(event) => setSelectedName(event.target.value)} aria-label={t('pages.network.selectAdapter')}>{adapters.map((entry) => <option key={entry.name} value={entry.name}>{entry.name}</option>)}</select><button className="icon-button compact-icon" onClick={() => setPaused(!paused)} aria-label={paused ? t('pages.network.resumeUpdates') : t('pages.network.pauseUpdates')}>{paused ? <Play size={15} /> : <Pause size={15} />}</button></div>}>
      <div className="network-legend"><span><i className="legend-cpu" />{t('pages.network.download')} <strong>{download.value} {download.unit}</strong></span><span><i className="legend-memory" />{t('pages.network.upload')} <strong>{upload.value} {upload.unit}</strong></span><span className="adapter-active"><i />{paused ? t('pages.network.paused') : t('pages.network.live')}</span></div>
      <div className="large-chart"><NetworkChart data={paused ? traffic.slice(-1) : traffic} /></div>
    </Panel>
    <div className="two-col-grid">
      <Panel title={t('pages.network.connectionDetails')} subtitle={t('pages.network.selectedAdapter')}><InfoList rows={[[t('pages.network.adapter'), adapter?.name ?? '—'], [t('pages.network.description'), adapter?.description ?? '—'], [t('pages.network.ipv4'), adapter?.ipv4 || t('pages.network.notAssigned')], [t('pages.network.gateway'), adapter?.gateway || '—'], [t('pages.network.dnsServer'), adapter?.dns?.length ? adapter.dns.join(' · ') : '—'], [t('pages.network.linkSpeed'), adapter && adapter.linkMbps > 0 ? `${adapter.linkMbps.toFixed(0)} Mbps` : '—'], [t('pages.network.mac'), adapter?.mac || '—']]} /></Panel>
      <Panel title={t('pages.network.trafficSummary')} subtitle={t('pages.network.trafficSummarySubtitle')}><div className="traffic-summary"><div><span>⇩</span><small>{t('pages.network.received')}</small><strong>{formatBytes(network.totalRecv)}</strong></div><div><span>⇧</span><small>{t('pages.network.sent')}</small><strong>{formatBytes(network.totalSent)}</strong></div><div><span>◉</span><small>{t('pages.network.interface')}</small><strong>{adapter?.type ?? '—'}</strong></div></div></Panel>
    </div>
  </div>
}

export function ProcessPage({ data, query, onKill, onRefresh }: { data: PageData; query: string; onKill: (process: ProcessInfo) => Promise<string>; onRefresh: () => void }) {
  const { t } = useI18n()
  const [search, setSearch] = useState(query)
  const [filter, setFilter] = useState('All processes')

  useEffect(() => { setSearch(query) }, [query])

  const filtered = useMemo(() => data.processes.filter((process) => process.name.toLowerCase().includes(search.toLowerCase()) && (filter === 'All processes' || (filter === 'Running' ? process.status === 'Running' : process.status === 'Suspended'))), [data.processes, search, filter])

  const combinedCPU = data.processes.reduce((sum, process) => sum + process.cpu, 0)
  const combinedMemory = data.processes.reduce((sum, process) => sum + process.memory, 0) * 1024 * 1024
  const suspended = data.processes.filter((process) => process.status === 'Suspended').length

  return <div className="page-stack">
    <div className="stats-grid">
      <div className="metric-card"><span className="metric-icon blue"><Monitor size={20} /></span><div><span>{t('pages.process.visible')}</span><strong>{filtered.length} <small>/ {data.processes.length}</small></strong><em>{t('pages.process.readFromTable')}</em></div></div>
      <div className="metric-card"><span className="metric-icon purple"><Cpu size={20} /></span><div><span>{t('pages.process.combinedCpu')}</span><strong>{combinedCPU.toFixed(1)} <small>%</small></strong><em>{t('pages.process.sumAcross')}</em></div></div>
      <div className="metric-card"><span className="metric-icon teal"><MemoryStick size={20} /></span><div><span>{t('pages.common.memoryInUse')}</span><strong>{formatGB(combinedMemory)}</strong><em>{t('pages.process.workingSet')}</em></div></div>
      <div className="metric-card"><span className="metric-icon green"><ActivityIcon /></span><div><span>{t('pages.process.status')}</span><strong className="health-value">{suspended > 0 ? t('pages.process.suspendedCount', { n: suspended }) : t('pages.process.allRunning')}</strong><em>{t('pages.process.sampledEvery', { seconds: 2 })}</em></div></div>
    </div>
    <Panel title={t('pages.process.manager')} subtitle={t('pages.process.managerSubtitle')} action={<button className="icon-button compact-icon" aria-label={t('pages.process.refreshList')} onClick={onRefresh}><RefreshCw size={15} /></button>}>
      <div className="table-toolbar"><label className="table-search"><Search size={15} /><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('pages.process.searchPlaceholder')} /></label><select className="filter-select" value={filter} onChange={(event) => setFilter(event.target.value)}><option value="All processes">{t('pages.process.allProcesses')}</option><option value="Running">{t('pages.process.running')}</option><option value="Suspended">{t('pages.process.suspended')}</option></select><span className="result-count">{t('pages.process.results', { n: filtered.length })}</span></div>
      <ProcessTable data={filtered} onKill={onKill} />
    </Panel>
    <div className="inline-notice"><ShieldCheck size={16} /><span><strong>{t('pages.process.endPermanent')}</strong> {t('pages.process.endPermanentDetail')}</span></div>
  </div>
}

function ActivityIcon() { return <Activity size={20} /> }

export function HardwarePage({ data }: { data: PageData }) {
  const { t } = useI18n()
  const hardware = data.hardware
  const items = hardware?.items ?? []
  const system = data.overview.system

  return <div className="page-stack">
    <div className="hardware-banner"><div className="hardware-chip"><Monitor size={25} /></div><div><span className="eyebrow">{t('pages.hardware.profile')}</span><h2>{[system.manufacturer, system.model].filter(Boolean).join(' ') || system.hostname || t('pages.hardware.thisDevice')}</h2><p>{t('pages.hardware.readFrom')}{hardware?.collectedAt ? t('pages.hardware.collected', { when: hardware.collectedAt }) : ''}.</p></div><span className="demo-badge"><span />{t('pages.hardware.localDevice')}</span></div>
    <div className="hardware-grid">{items.map((item, index) => { const icons = [Monitor, Cpu, Square, MemoryStick, Settings2, Network]; const Icon = icons[index] ?? Monitor; return <article className="hardware-card" key={`${item.label}-${index}`}><span className={`hardware-icon hardware-icon-${index % 4}`}><Icon size={19} /></span><div><span className="eyebrow">{item.label}</span><strong>{item.value || '—'}</strong>{item.detail && <p>{item.detail}</p>}</div><ChevronRight size={15} className="hardware-chevron" /></article> })}</div>
    <Panel title={t('pages.hardware.systemSummary')} subtitle={t('pages.hardware.summarySubtitle')}><div className="hardware-summary"><div className="summary-art"><div className="summary-orbit orbit-one" /><div className="summary-orbit orbit-two" /><Cpu size={40} /></div><InfoList rows={[[t('pages.hardware.hostname'), system.hostname || '—'], [t('pages.hardware.systemType'), hardware?.systemType || '—'], [t('pages.hardware.platform'), [hardware?.platform, system.architecture].filter(Boolean).join(' · ') || '—'], [t('pages.hardware.firmware'), hardware?.firmware || '—'], [t('pages.hardware.secureBoot'), hardware?.secureBoot || '—'], [t('pages.hardware.virtualization'), hardware?.hypervisor || '—'], [t('pages.common.dataSource'), hardware?.dataSource || '—']]} /></div></Panel>
  </div>
}

type SettingsPreferences = { compact: boolean; motion: boolean; updates: boolean }
export function SettingsPage({ theme, setTheme, onReload, appInfo, dataSource }: { theme: Theme; setTheme: (theme: Theme) => void; onReload: () => void; appInfo: AppInfo | null; dataSource: string }) {
  const { t } = useI18n()
  const [toggles, setToggles] = useState<SettingsPreferences>(() => {
    const saved = localStorage.getItem('droidscope-preferences')
    try { return saved ? { compact: false, motion: true, updates: true, ...JSON.parse(saved) as Partial<SettingsPreferences> } : { compact: false, motion: true, updates: true } }
    catch { return { compact: false, motion: true, updates: true } }
  })
  const [saved, setSaved] = useState(false)

  const toggle = (key: keyof typeof toggles) => {
    const next = { ...toggles, [key]: !toggles[key] }
    setToggles(next); localStorage.setItem('droidscope-preferences', JSON.stringify(next)); setSaved(false)
  }
  useEffect(() => {
    document.documentElement.dataset.compact = String(toggles.compact)
    document.documentElement.dataset.reduceMotion = String(!toggles.motion)
    document.documentElement.dataset.notifications = String(toggles.updates)
  }, [toggles])

  const row = (key: keyof typeof toggles, title: string, detail: string) => <div className="setting-row" key={key}><div><strong>{title}</strong><p>{detail}</p></div><button role="switch" aria-checked={toggles[key]} className={`switch ${toggles[key] ? 'switch-on' : ''}`} onClick={() => toggle(key)}><i /></button></div>

  return <div className="page-stack settings-layout">
    <Panel title={t('pages.settings.appearance')} subtitle={t('pages.settings.appearanceSubtitle')}><div className="theme-options"><button onClick={() => setTheme('dark')} className={`theme-option ${theme === 'dark' ? 'theme-option-selected' : ''}`}><span className="theme-preview theme-preview-dark"><i /><i /><i /></span><strong>{t('pages.settings.dark')}</strong><small>{t('pages.settings.darkDetail')}</small>{theme === 'dark' && <Check size={15} />}</button><button onClick={() => setTheme('light')} className={`theme-option ${theme === 'light' ? 'theme-option-selected' : ''}`}><span className="theme-preview theme-preview-light"><i /><i /><i /></span><strong>{t('pages.settings.light')}</strong><small>{t('pages.settings.lightDetail')}</small>{theme === 'light' && <Check size={15} />}</button></div><div className="setting-row"><div><strong>{t('pages.settings.reduceMotion')}</strong><p>{t('pages.settings.reduceMotionDetail')}</p></div><button role="switch" aria-checked={!toggles.motion} className={`switch ${!toggles.motion ? 'switch-on' : ''}`} onClick={() => toggle('motion')}><i /></button></div></Panel>
    <Panel title={t('pages.settings.general')} subtitle={t('pages.settings.generalSubtitle')}>{row('compact', t('pages.settings.compact'), t('pages.settings.compactDetail'))}{row('updates', t('pages.settings.notifications'), t('pages.settings.notificationsDetail'))}</Panel>
    <Panel title={t('pages.settings.dataPrivacy')} subtitle={t('pages.settings.dataPrivacySubtitle')}><div className="privacy-callout"><ShieldCheck size={20} /><div><strong>{t('pages.settings.noTelemetry')}</strong><p>{t('pages.settings.noTelemetryDetail')}</p></div></div><button className="secondary-button" onClick={onReload}><RefreshCw size={15} /> {t('pages.settings.reload')}</button><InfoList rows={[[t('pages.common.dataSource'), dataSource], [t('pages.common.runtime'), appInfo?.runtime ?? '—'], [t('pages.settings.started'), appInfo?.startedAt ?? '—'], [t('pages.common.elevation'), appInfo ? (appInfo.elevated ? t('pages.common.runningAsAdministrator') : t('pages.common.standardUser')) : '—']]} /></Panel>
    <div className="settings-save"><span>{saved ? <><Check size={14} /> {t('pages.settings.saved')}</> : t('pages.settings.applyImmediately')}</span><button className="primary-button" onClick={() => { localStorage.setItem('droidscope-preferences', JSON.stringify(toggles)); setSaved(true) }}><Check size={15} /> {t('pages.settings.save')}</button></div>
  </div>
}

export function AboutPage({ onNavigate, appInfo, dataSource }: { onNavigate: Navigate; appInfo: AppInfo | null; dataSource: string }) {
  const { t } = useI18n()
  const version = appInfo?.version ?? '0.2.0'
  return <div className="page-stack about-layout">
    <section className="about-hero"><div className="about-logo"><img src={logo} alt="DroidScope" /></div><span className="eyebrow">{t('pages.about.tagline')}</span><h2>{t('pages.about.heroLine1')}<br /><em>{t('pages.about.heroLine2')}</em></h2><p>{t('pages.about.heroDetail')}</p><span className="version-pill">{t('pages.about.desktop')} <i /> v{version}</span><div className="hero-glow" /></section>
    <div className="about-side">
      <Panel title={t('pages.about.builtForClarity')} subtitle={t('pages.about.builtForClaritySubtitle')}><div className="feature-list"><div><span className="feature-icon blue"><CircleGauge size={17} /></span><div><strong>{t('pages.about.featureMonitoring')}</strong><p>{t('pages.about.featureMonitoringDetail')}</p></div></div><div><span className="feature-icon purple"><Network size={17} /></span><div><strong>{t('pages.about.featureWorkspace')}</strong><p>{t('pages.about.featureWorkspaceDetail')}</p></div></div><div><span className="feature-icon green"><ShieldCheck size={17} /></span><div><strong>{t('pages.about.featureTransparent')}</strong><p>{t('pages.about.featureTransparentDetail')}</p></div></div></div></Panel>
      <Panel title={t('pages.about.build')} subtitle={t('pages.about.buildSubtitle')}><InfoList rows={[[t('pages.common.version'), `${version}${appInfo?.build ? ` · ${appInfo.build}` : ''}`], [t('pages.about.interface'), "React · TypeScript"], [t('pages.common.runtime'), appInfo?.runtime ?? 'Go + Wails'], [t('pages.common.dataSource'), dataSource], [t('pages.common.elevation'), appInfo ? (appInfo.elevated ? t('pages.common.administrator') : t('pages.common.standardUser')) : '—']]} /><button className="about-link" onClick={() => onNavigate('settings')}>{t('pages.about.explorePreferences')} <ArrowRight size={14} /></button></Panel>
    </div>
  </div>
}
