import { Area, AreaChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { HealthPoint, MetricPoint, NetworkPoint, TimelinePoint } from '../types'

const colors = { cpu: '#32b6ff', memory: '#ae69ff', disk: '#39dda2', download: '#31b8ff', upload: '#a56cff', health: '#3bdba5' }

export function PerformanceChart({ data, compact = false, keys = ['cpu', 'memory', 'disk'] }: { data: MetricPoint[]; compact?: boolean; keys?: Array<'cpu' | 'memory' | 'disk'> }) {
  const id = compact ? 'small' : 'large'
  return <div className={`chart-wrap ${compact ? 'chart-compact' : ''}`}><ResponsiveContainer width="100%" height="100%"><AreaChart data={data} margin={{ top: 8, right: 6, bottom: 0, left: -18 }}>
    <defs>{keys.map((key) => <linearGradient key={key} id={`${id}-${key}`} x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={colors[key]} stopOpacity={0.24} /><stop offset="95%" stopColor={colors[key]} stopOpacity={0.01} /></linearGradient>)}</defs>
    {!compact && <CartesianGrid stroke="var(--grid)" vertical horizontal />}
    <XAxis dataKey="time" tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={{ stroke: 'var(--line)' }} tickLine={false} minTickGap={24} />
    <YAxis domain={[0, 100]} ticks={[0, 25, 50, 75, 100]} tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} hide={compact} />
    <Tooltip contentStyle={{ background: 'var(--tooltip)', border: '1px solid var(--line)', borderRadius: 10, color: 'var(--text)', fontSize: 12 }} labelStyle={{ color: 'var(--muted)' }} formatter={(value: number, name: string) => [`${value.toFixed(1)}%`, name]} />
    {keys.map((key) => <Area isAnimationActive={false} key={key} type="monotone" dataKey={key} name={key.toUpperCase()} stroke={colors[key]} strokeWidth={2} fill={`url(#${id}-${key})`} dot={false} activeDot={{ r: 4, strokeWidth: 0 }} />)}
  </AreaChart></ResponsiveContainer></div>
}

/** Transfer rates are in MB/s. A quiet link measures a few KB/s, so the axis
 *  and tooltip switch unit rather than showing 0.002 for everything. */
function rateLabel(megabytesPerSecond: number) {
  if (megabytesPerSecond >= 1) return `${megabytesPerSecond.toFixed(1)} MB/s`
  const kilobytes = megabytesPerSecond * 1024
  if (kilobytes >= 1) return `${kilobytes.toFixed(0)} KB/s`
  return `${(kilobytes * 1024).toFixed(0)} B/s`
}

function axisLabel(megabytesPerSecond: number) {
  if (megabytesPerSecond >= 1) return `${megabytesPerSecond.toFixed(1)}M`
  const kilobytes = megabytesPerSecond * 1024
  if (kilobytes >= 1) return `${kilobytes.toFixed(0)}K`
  return `${(kilobytes * 1024).toFixed(0)}B`
}

export function NetworkChart({ data }: { data: NetworkPoint[] }) {
  return <div className="chart-wrap network-chart"><ResponsiveContainer width="100%" height="100%"><AreaChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: -18 }}><defs><linearGradient id="download-fill" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={colors.download} stopOpacity={0.2} /><stop offset="100%" stopColor={colors.download} stopOpacity={0.01} /></linearGradient><linearGradient id="upload-fill" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={colors.upload} stopOpacity={0.18} /><stop offset="100%" stopColor={colors.upload} stopOpacity={0.01} /></linearGradient></defs><CartesianGrid stroke="var(--grid)" vertical={false} /><XAxis dataKey="time" tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={{ stroke: 'var(--line)' }} tickLine={false} minTickGap={32} /><YAxis tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} tickFormatter={axisLabel} width={48} /><Tooltip contentStyle={{ background: 'var(--tooltip)', border: '1px solid var(--line)', borderRadius: 10, color: 'var(--text)', fontSize: 12 }} formatter={(value: number, name: string) => [rateLabel(value), name]} /><Area isAnimationActive={false} type="monotone" dataKey="download" name="Download" stroke={colors.download} fill="url(#download-fill)" strokeWidth={2} dot={false} /><Area isAnimationActive={false} type="monotone" dataKey="upload" name="Upload" stroke={colors.upload} fill="url(#upload-fill)" strokeWidth={2} dot={false} /></AreaChart></ResponsiveContainer></div>
}

/** History read back from the database. Unlike the live charts this data can
 *  contain gaps, so it is drawn as its own component rather than reusing the
 *  in-memory series. */
export function StoredHistoryChart({ data }: { data: TimelinePoint[] }) {
  return <div className="chart-wrap large-chart"><ResponsiveContainer width="100%" height="100%">
    <AreaChart data={data} margin={{ top: 10, right: 8, bottom: 0, left: -16 }}>
      <defs>
        <linearGradient id="stored-cpu" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={colors.cpu} stopOpacity={0.22} /><stop offset="95%" stopColor={colors.cpu} stopOpacity={0.01} /></linearGradient>
        <linearGradient id="stored-memory" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={colors.memory} stopOpacity={0.18} /><stop offset="95%" stopColor={colors.memory} stopOpacity={0.01} /></linearGradient>
        <linearGradient id="stored-disk" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor={colors.disk} stopOpacity={0.18} /><stop offset="95%" stopColor={colors.disk} stopOpacity={0.01} /></linearGradient>
      </defs>
      <CartesianGrid stroke="var(--grid)" vertical={false} />
      <XAxis dataKey="label" tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={{ stroke: 'var(--line)' }} tickLine={false} minTickGap={40} />
      <YAxis domain={[0, 100]} ticks={[0, 25, 50, 75, 100]} tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} width={44} />
      <Tooltip
        contentStyle={{ background: 'var(--tooltip)', border: '1px solid var(--line)', borderRadius: 10, color: 'var(--text)', fontSize: 12 }}
        labelStyle={{ color: 'var(--muted)' }}
        formatter={(value: number, name: string) => [`${value.toFixed(1)}%`, name]}
      />
      <Area isAnimationActive={false} type="monotone" dataKey="memory" name="Memory" stroke={colors.memory} strokeWidth={2} fill="url(#stored-memory)" dot={false} activeDot={{ r: 4, strokeWidth: 0 }} />
      <Area isAnimationActive={false} type="monotone" dataKey="disk" name="Disk" stroke={colors.disk} strokeWidth={2} fill="url(#stored-disk)" dot={false} activeDot={{ r: 4, strokeWidth: 0 }} />
      <Area isAnimationActive={false} type="monotone" dataKey="cpu" name="CPU" stroke={colors.cpu} strokeWidth={2} fill="url(#stored-cpu)" dot={false} activeDot={{ r: 4, strokeWidth: 0 }} />
    </AreaChart>
  </ResponsiveContainer></div>
}

/** The health score over time. One point per evaluation, so a short series is
 *  normal and is drawn as a line rather than an area. */
export function ScoreHistoryChart({ data }: { data: HealthPoint[] }) {
  return <div className="chart-wrap" style={{ height: 200 }}><ResponsiveContainer width="100%" height="100%">
    <LineChart data={data} margin={{ top: 10, right: 8, bottom: 0, left: -16 }}>
      <CartesianGrid stroke="var(--grid)" vertical={false} />
      <XAxis dataKey="at" tickFormatter={(value: number) => new Date(value * 1000).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' })} tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={{ stroke: 'var(--line)' }} tickLine={false} minTickGap={36} />
      <YAxis domain={[0, 100]} ticks={[0, 25, 50, 75, 100]} tick={{ fill: 'var(--muted)', fontSize: 11 }} axisLine={false} tickLine={false} width={44} />
      <Tooltip
        contentStyle={{ background: 'var(--tooltip)', border: '1px solid var(--line)', borderRadius: 10, color: 'var(--text)', fontSize: 12 }}
        labelStyle={{ color: 'var(--muted)' }}
        labelFormatter={(value: number) => new Date(value * 1000).toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}
        formatter={(value: number) => [`${value} / 100`, 'Health score']}
      />
      <Line isAnimationActive={false} type="monotone" dataKey="score" name="Health score" stroke={colors.health} strokeWidth={2} dot={{ r: 3, strokeWidth: 0, fill: colors.health }} activeDot={{ r: 4, strokeWidth: 0 }} />
    </LineChart>
  </ResponsiveContainer></div>
}