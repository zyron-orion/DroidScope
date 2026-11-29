// Presentation helpers. Every value the UI shows comes from the backend, so
// these only convert units and handle the "not available" cases — they never
// substitute a plausible-looking number.

import type { MetricPoint } from '../types'

const GB = 1024 * 1024 * 1024
const MB = 1024 * 1024

/** Bytes to gigabytes, e.g. 238.6. */
export const toGB = (bytes: number) => bytes / GB

/** Bytes to megabytes, e.g. 1834.2. */
export const toMB = (bytes: number) => bytes / MB

/** A byte count sized to whatever unit keeps it readable. */
export function formatBytes(bytes: number, digits = 1) {
  if (!bytes || bytes <= 0) return '0 B'
  if (bytes >= 1024 ** 4) return `${(bytes / 1024 ** 4).toFixed(digits)} TB`
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(digits)} GB`
  if (bytes >= 1024 ** 2) return `${(bytes / 1024 ** 2).toFixed(digits)} MB`
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${bytes.toFixed(0)} B`
}

export function formatGB(bytes: number, digits = 1) {
  if (!bytes || bytes <= 0) return '0 GB'
  const value = toGB(bytes)
  if (value >= 1024) return `${(value / 1024).toFixed(digits)} TB`
  return `${value.toFixed(digits)} GB`
}

export function formatMB(bytes: number, digits = 0) {
  if (!bytes || bytes <= 0) return '0 MB'
  return `${toMB(bytes).toFixed(digits)} MB`
}

/** A gigabyte figure split into a value and unit, switching to TB at 1024 GB. */
export function formatCapacity(gigabytes: number, digits = 1) {
  if (!Number.isFinite(gigabytes) || gigabytes <= 0) return { value: '0', unit: 'GB' }
  if (gigabytes >= 1024) return { value: (gigabytes / 1024).toFixed(digits), unit: 'TB' }
  return { value: gigabytes.toFixed(digits), unit: 'GB' }
}

/** A byte count split into a value and unit for the big metric tiles. */
export function capacityParts(bytes: number, digits = 1) {
  if (!Number.isFinite(bytes) || bytes <= 0) return { value: '0', unit: 'B' }
  if (bytes >= 1024 ** 4) return { value: (bytes / 1024 ** 4).toFixed(digits), unit: 'TB' }
  if (bytes >= 1024 ** 3) return { value: (bytes / 1024 ** 3).toFixed(digits), unit: 'GB' }
  if (bytes >= 1024 ** 2) return { value: (bytes / 1024 ** 2).toFixed(0), unit: 'MB' }
  return { value: (bytes / 1024).toFixed(0), unit: 'KB' }
}

/** Transfer rates arrive as bytes per second; the UI shows MB/s. */
export function formatRate(bytesPerSecond: number) {
  const megabytes = bytesPerSecond / MB
  if (megabytes >= 1) return { value: megabytes.toFixed(1), unit: 'MB/s' }
  const kilobytes = bytesPerSecond / 1024
  if (kilobytes >= 1) return { value: kilobytes.toFixed(0), unit: 'KB/s' }
  return { value: bytesPerSecond.toFixed(0), unit: 'B/s' }
}

export function formatMHz(mhz: number) {
  if (!mhz || mhz <= 0) return { value: '—', unit: '' }
  return { value: (mhz / 1000).toFixed(2), unit: 'GHz' }
}

/** Uptime in the "02d 14h 37m" shape the sidebar shows. */
export function formatUptime(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0) return '—'
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h ${minutes}m`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}

/** Percent with one decimal, or an em dash when the source is unavailable. */
export function formatPercent(value: number | null | undefined, digits = 1) {
  if (value === null || value === undefined || !Number.isFinite(value)) return '—'
  return `${value.toFixed(digits)}%`
}

/** Used percentage of a drive, guarded against a zero total. */
export const driveUsage = (used: number, total: number) => (total > 0 ? Math.round((used / total) * 100) : 0)

/** Change between the last two samples of a percentage series, in points.
 *  The first sample has nothing to compare against. */
export function trendPoints(points: MetricPoint[], key: 'cpu' | 'memory' | 'disk') {
  if (points.length < 2) return '0.0 pts'
  const delta = (points[points.length - 1][key] || 0) - (points[points.length - 2][key] || 0)
  const sign = delta > 0 ? '+' : ''
  return `${sign}${delta.toFixed(1)} pts`
}

/** Change between the last two samples of a transfer-rate series. A percentage
 *  of a near-zero rate is noise, so this reports the absolute difference. */
export function trendRate(points: MetricPoint[], noChange = 'No change') {
  if (points.length < 2) return '—'
  const delta = (points[points.length - 1].network || 0) - (points[points.length - 2].network || 0)
  const magnitude = Math.abs(delta)
  const sign = delta > 0 ? '+' : delta < 0 ? '−' : ''
  if (magnitude >= 1) return `${sign}${magnitude.toFixed(1)} MB/s`
  if (magnitude >= 0.01) return `${sign}${(magnitude * 1024).toFixed(0)} KB/s`
  return noChange
}
