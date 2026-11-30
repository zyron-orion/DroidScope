import { useCallback, useEffect, useRef, useState } from 'react'
import type { AppInfo, HardwareInfo, Overview, ProcessInfo } from '../types'
import { backend, BackendUnavailableError } from '../services/backend'

/** Poll cadence for live readings. The sampler ticks once a second in Go, so a
 *  matching interval shows every sample without generating extra work. */
const POLL_INTERVAL = 1000
/** The process table is large and only one page uses it, so it refreshes less
 *  often than the overview. */
const PROCESS_INTERVAL = 2000

export interface MonitorState {
  overview: Overview | null
  processes: ProcessInfo[]
  hardware: HardwareInfo | null
  appInfo: AppInfo | null
  /** True until the first snapshot arrives. */
  loading: boolean
  /** Set when the Go bridge is missing or the first call fails. */
  error: string | null
  /** Non-fatal collector problems reported by the backend. */
  warnings: string[]
  refresh: () => void
  killProcess: (pid: number) => Promise<string>
}

export function useMonitorData(withProcesses = true, lang: string = 'en'): MonitorState {
  const [overview, setOverview] = useState<Overview | null>(null)
  const [processes, setProcesses] = useState<ProcessInfo[]>([])
  const [hardware, setHardware] = useState<HardwareInfo | null>(null)
  const [appInfo, setAppInfo] = useState<AppInfo | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [nonce, setNonce] = useState(0)

  // The poll loop reads this ref instead of a captured state value, so a slow
  // backend call cannot stack up overlapping timers.
  const busy = useRef(false)

  const refresh = useCallback(() => {
    setLoading(true)
    setError(null)
    setNonce((value) => value + 1)
  }, [])

  useEffect(() => {
    let cancelled = false
    let timer: number | undefined

    const poll = async () => {
      if (busy.current || cancelled) return
      busy.current = true
      try {
        const snapshot = await backend.overview()
        if (cancelled) return

        // timestamp 0 means the sampler has not completed its first pass.
        if (snapshot.timestamp > 0) {
          setOverview(snapshot)
          setLoading(false)
        }
        setError(null)
      } catch (cause) {
        if (cancelled) return
        setLoading(false)
        setError(cause instanceof BackendUnavailableError
          ? 'The DroidScope background service is not responding. Run the desktop app rather than the browser preview.'
          : 'Live system data could not be read. Retrying…')
      } finally {
        busy.current = false
        if (!cancelled) timer = window.setTimeout(poll, POLL_INTERVAL)
      }
    }

    void poll()
    return () => { cancelled = true; if (timer) window.clearTimeout(timer) }
  }, [nonce])

  useEffect(() => {
    // The full process table is a few hundred entries and only the process and
    // memory pages render it, so it is not polled while another page is open.
    if (!withProcesses) return

    let cancelled = false
    let timer: number | undefined

    const poll = async () => {
      if (cancelled) return
      try {
        const list = await backend.processes()
        if (!cancelled) setProcesses(list ?? [])
      } catch {
        // The overview poll owns the error banner; a failed process read just
        // leaves the previous list on screen.
      }
      if (!cancelled) timer = window.setTimeout(poll, PROCESS_INTERVAL)
    }

    void poll()
    return () => { cancelled = true; if (timer) window.clearTimeout(timer) }
  }, [nonce, withProcesses])

  // Static data: read once, then again when the language changes because the
  // backend renders its labels and sentences in the selected language.
  useEffect(() => {
    let cancelled = false
    const load = async () => {
      try {
        const [specs, info] = await Promise.all([backend.hardware(), backend.appInfo()])
        if (cancelled) return
        setHardware(specs)
        setAppInfo(info)
      } catch {
        // Reported through the overview poll.
      }
    }
    void load()
    return () => { cancelled = true }
  }, [nonce, lang])

  const killProcess = useCallback(async (pid: number) => {
    const message = await backend.kill(pid)
    if (!message) {
      // Pull the list straight away so the row disappears without waiting for
      // the next poll.
      try { setProcesses((await backend.processes()) ?? []) } catch { /* next poll covers it */ }
    }
    return message
  }, [])

  return {
    overview,
    processes,
    hardware,
    appInfo,
    loading,
    error,
    warnings: overview?.errors ?? [],
    refresh,
    killProcess,
  }
}
