import { useCallback, useEffect, useRef, useState } from 'react'

/**
 * Polls one backend method and exposes the last good value.
 *
 * The engines behind these views refresh on their own cadence in Go (10s for
 * diagnosis, 30s for leak analysis, 5m for health), so the interval here only
 * needs to be fast enough to pick up a new result. A failed call keeps the
 * previous value on screen and reports the error separately, because a single
 * missed poll must not blank a page.
 */
export interface PolledState<T> {
  data: T | null
  loading: boolean
  error: string | null
  /** Re-reads immediately, for after an action that changes the result. */
  reload: () => void
  /** Replaces the value without a round trip, when a call already returned it. */
  set: (value: T) => void
}

export function usePolled<T>(
  fetcher: () => Promise<T>,
  intervalMs: number,
  enabled = true,
): PolledState<T> {
  const [data, setData] = useState<T | null>(null)
  const [loading, setLoading] = useState(enabled)
  const [error, setError] = useState<string | null>(null)
  const [nonce, setNonce] = useState(0)

  // The fetcher is usually an inline arrow, so keeping it in a ref stops the
  // poll loop from restarting on every render.
  const latest = useRef(fetcher)
  latest.current = fetcher

  const busy = useRef(false)

  const reload = useCallback(() => setNonce((value) => value + 1), [])
  const set = useCallback((value: T) => setData(value), [])

  useEffect(() => {
    if (!enabled) {
      setLoading(false)
      return
    }

    let cancelled = false
    let timer: number | undefined

    const poll = async () => {
      if (cancelled || busy.current) return
      busy.current = true
      try {
        const value = await latest.current()
        if (cancelled) return
        setData(value)
        setError(null)
      } catch (cause) {
        if (cancelled) return
        setError(cause instanceof Error ? cause.message : 'The request failed.')
      } finally {
        busy.current = false
        if (!cancelled) {
          setLoading(false)
          timer = window.setTimeout(poll, intervalMs)
        }
      }
    }

    void poll()
    return () => {
      cancelled = true
      if (timer) window.clearTimeout(timer)
    }
  }, [intervalMs, enabled, nonce])

  return { data, loading, error, reload, set }
}
