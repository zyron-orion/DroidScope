// The bridge to the Go backend. Wails injects window.go.main.App at runtime;
// in a plain `vite dev` browser there is no backend, so every call reports that
// instead of throwing an unhandled rejection. The UI then shows its
// "backend unavailable" state rather than inventing numbers.

import type {
  AppFingerprintPayload,
  AppInfo,
  AutomationRule,
  AutomationState,
  BottleneckVerdict,
  Diagnosis,
  DiskScan,
  DriverReport,
  HardwareInfo,
  HealthReport,
  LeakReport,
  MetricPoint,
  NetworkDetectivePayload,
  NetworkPoint,
  Overview,
  ProcessInfo,
  ProfilePayload,
  ReportOptions,
  ReportResult,
  SelfUsage,
  StorageStatsPayload,
  ThermalState,
  TimelinePoint,
  TimelineStats,
} from '../types'

interface BackendBridge {
  GetOverview(): Promise<Overview>
  GetProcesses(): Promise<ProcessInfo[]>
  GetMetrics(rangeID: string, core: number): Promise<MetricPoint[]>
  GetTraffic(rangeID: string): Promise<NetworkPoint[]>
  GetHardware(): Promise<HardwareInfo>
  /** Resolves to an empty string on success, or a display-ready message. */
  KillProcess(pid: number): Promise<string>
  GetAppInfo(): Promise<AppInfo>

  /** Selects the language the engines render their prose in. */
  SetLanguage(lang: string): Promise<void>
  GetDiagnosis(): Promise<Diagnosis>
  GetTimeline(rangeID: string): Promise<TimelinePoint[]>
  GetTimelineStats(): Promise<TimelineStats>
  /** Resolves to an empty string on success, or a display-ready message. */
  ClearHistory(): Promise<string>
  GetAppFingerprints(): Promise<AppFingerprintPayload>
  GetThermal(): Promise<ThermalState>
  GetNetworkDetail(): Promise<NetworkDetectivePayload>
  GetBottleneck(): Promise<BottleneckVerdict>
  GetLeaks(): Promise<LeakReport>
  SetLeakTracking(enabled: boolean): Promise<LeakReport>
  SetLeakThreshold(mb: number): Promise<LeakReport>
  GetProfiles(): Promise<ProfilePayload>
  ApplyProfile(id: string): Promise<ProfilePayload>
  RestoreProfile(): Promise<ProfilePayload>
  GetHealth(): Promise<HealthReport>
  GenerateReport(options: ReportOptions, path: string): Promise<ReportResult>
  DefaultReportPath(): Promise<string>
  /** Resolves to an empty string on success, or a display-ready message. */
  OpenReportFolder(): Promise<string>
  GetSelfUsage(): Promise<SelfUsage>
  GetStorageStats(): Promise<StorageStatsPayload>

  /** Walks a folder tree and reports sizes. Read-only: nothing is changed. */
  ScanDisk(root: string): Promise<DiskScan>
  GetDrivers(): Promise<DriverReport>
  GetAutomation(): Promise<AutomationState>
  SaveAutomationRule(rule: AutomationRule): Promise<AutomationState>
  DeleteAutomationRule(id: string): Promise<AutomationState>
  ClearAutomationAlerts(): Promise<AutomationState>
  /** Opens a folder in Explorer. Resolves to an empty string on success, or a
   *  display-ready message on failure. */
  OpenPath(path: string): Promise<string>
}

declare global {
  interface Window {
    go?: { main?: { App?: BackendBridge } }
  }
}

export class BackendUnavailableError extends Error {
  constructor() {
    super('The DroidScope background service is not running.')
    this.name = 'BackendUnavailableError'
  }
}

function bridge(): BackendBridge {
  const app = window.go?.main?.App
  if (!app) throw new BackendUnavailableError()
  return app
}

export const isDesktop = () => Boolean(window.go?.main?.App)

export const backend = {
  overview: () => bridge().GetOverview(),
  processes: () => bridge().GetProcesses(),
  metrics: (rangeID: string, core = -1) => bridge().GetMetrics(rangeID, core),
  traffic: (rangeID: string) => bridge().GetTraffic(rangeID),
  hardware: () => bridge().GetHardware(),
  kill: (pid: number) => bridge().KillProcess(pid),
  appInfo: () => bridge().GetAppInfo(),

  setLanguage: (lang: string) => bridge().SetLanguage(lang),
  diagnosis: () => bridge().GetDiagnosis(),
  timeline: (rangeID: string) => bridge().GetTimeline(rangeID),
  timelineStats: () => bridge().GetTimelineStats(),
  clearHistory: () => bridge().ClearHistory(),
  fingerprints: () => bridge().GetAppFingerprints(),
  thermal: () => bridge().GetThermal(),
  networkDetail: () => bridge().GetNetworkDetail(),
  bottleneck: () => bridge().GetBottleneck(),
  leaks: () => bridge().GetLeaks(),
  setLeakTracking: (enabled: boolean) => bridge().SetLeakTracking(enabled),
  setLeakThreshold: (mb: number) => bridge().SetLeakThreshold(mb),
  profiles: () => bridge().GetProfiles(),
  applyProfile: (id: string) => bridge().ApplyProfile(id),
  restoreProfile: () => bridge().RestoreProfile(),
  health: () => bridge().GetHealth(),
  generateReport: (options: ReportOptions, path: string) => bridge().GenerateReport(options, path),
  defaultReportPath: () => bridge().DefaultReportPath(),
  openReportFolder: () => bridge().OpenReportFolder(),
  selfUsage: () => bridge().GetSelfUsage(),
  storageStats: () => bridge().GetStorageStats(),

  scanDisk: (root: string) => bridge().ScanDisk(root),
  drivers: () => bridge().GetDrivers(),
  automation: () => bridge().GetAutomation(),
  saveAutomationRule: (rule: AutomationRule) => bridge().SaveAutomationRule(rule),
  deleteAutomationRule: (id: string) => bridge().DeleteAutomationRule(id),
  clearAutomationAlerts: () => bridge().ClearAutomationAlerts(),
  openPath: (path: string) => bridge().OpenPath(path),
}
