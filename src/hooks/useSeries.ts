import { useEffect, useState } from 'react'
import type { MetricPoint, NetworkPoint, TimeRange } from '../types'
import { backend } from '../services/backend'

/** Charts re-read on this cadence so the newest sample appears without the user
 *  touching the range selector. */
const SERIES_INTERVAL = 3000

interface SeriesState {
  metrics: MetricPoint[]
  traffic: NetworkPoint[]
  loading: boolean
}

/**
 * Loads the history for one chart range. Pass core -1 for the whole CPU package
 * or a zero-based logical processor index for a single core.
 */
export function useSeries(range: TimeRange, core = -1): SeriesState {
  const [metrics, setMetrics] = useState<MetricPoint[]>([])
  const [traffic, setTraffic] = useState<NetworkPoint[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let cancelled = false
    let timer: number | undefined

    const load = async () => {
      try {
        const [points, rates] = await Promise.all([
          backend.metrics(range, core),
          backend.traffic(range),
        ])
        if (cancelled) return
        setMetrics(points ?? [])
        setTraffic(rates ?? [])
      } catch {
        // Leave the previous series in place; the page-level banner reports the
        // backend problem.
      } finally {
        if (!cancelled) {
          setLoading(false)
          timer = window.setTimeout(load, SERIES_INTERVAL)
        }
      }
    }

    setLoading(true)
    void load()
    return () => { cancelled = true; if (timer) window.clearTimeout(timer) }
  }, [range, core])

  return { metrics, traffic, loading }
}
