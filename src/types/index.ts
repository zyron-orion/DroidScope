// Types mirroring the Go structs in internal/types. The JSON field names are the
// contract between the backend and this app; keeping both sides in one file
// means a rename shows up as a TypeScript error instead of an empty panel.

/** The eight capability pages, plus the two utility pages.
 *
 *  Each page may hold several views as tabs. The tabs are not decoration: they
 *  are where the detailed monitor screens live, so removing them from the
 *  sidebar did not remove the screens themselves. */
export type PageId =
  | 'overview'
  | 'detective'
  | 'history'
  | 'apps'
  | 'thermal'
  | 'network'
  | 'profiles'
  | 'diagnostics'
  | 'analyzer'
  | 'automation'
  | 'settings'
  | 'about'

/** Which view a page is showing. Kept in the URL hash so a view can be linked
 *  to and survives a reload. */
export type TabId = string

export interface Route {
  page: PageId
  tab: TabId
}

export type Theme = 'dark' | 'light'
export type TimeRange = '1m' | '5m' | '15m' | '1h' | '6h' | '24h'

export interface MetricPoint {
  time: string
  cpu: number
  memory: number
  disk: number
  /** Combined download + upload rate in MB/s. */
  network: number
}

export interface ProcessInfo {
  pid: number
  name: string
  icon: string
  /** Share of total CPU capacity, 0-100. */
  cpu: number
  /** Resident memory in MB. */
  memory: number
  status: string
  threads: number
  handles: number
}

export interface DriveInfo {
  name: string
  mount: string
  /** Gigabytes. */
  used: number
  /** Gigabytes. */
  total: number
  type: string
  fileSystem: string
  health: string
  isSystem: boolean
}

export interface NetworkPoint {
  time: string
  /** MB/s. */
  download: number
  /** MB/s. */
  upload: number
}

export interface HardwareItem {
  label: string
  value: string
  detail?: string
}

export interface CoreLoad {
  index: number
  load: number
}

export interface CPUStats {
  usage: number
  model: string
  vendor: string
  cores: number
  threads: number
  baseMhz: number
  currentMhz: number
  l2Kb: number
  l3Kb: number
  socket: string
  temperature: number | null
  tempSource: string
  coreLoads: CoreLoad[] | null
  processCount: number
  threadCount: number
  queueLength: number
}

export interface MemoryModule {
  slot: string
  capacityGb: number
  speedMts: number
  manufacturer: string
  partNumber: string
}

export interface MemoryStats {
  total: number
  used: number
  available: number
  usedPercent: number
  cached: number
  committed: number
  commitLimit: number
  hardwareReserved: number
  speedMts: number
  slotsUsed: number
  slotsTotal: number
  formFactor: string
  memoryType: string
  modules: MemoryModule[] | null
}

export interface StorageStats {
  totalBytes: number
  usedBytes: number
  freeBytes: number
  usedPercent: number
  volumeCount: number
  busyPercent: number
  readBps: number
  writeBps: number
  systemDrive: string
  drives: DriveInfo[] | null
}

export interface AdapterInfo {
  name: string
  description: string
  mac: string
  ipv4: string
  gateway: string
  dns: string[] | null
  linkMbps: number
  type: string
  active: boolean
  recvBps: number
  sendBps: number
}

export interface NetStats {
  downloadBps: number
  uploadBps: number
  totalRecv: number
  totalSent: number
  connections: number
  latencyMs: number | null
  latencySource: string
  activeAdapter: string
  adapters: AdapterInfo[] | null
}

export interface SystemInfo {
  hostname: string
  osName: string
  osVersion: string
  osBuild: string
  architecture: string
  manufacturer: string
  model: string
  motherboard: string
  bios: string
  biosDate: string
  gpu: string[] | null
  uptimeSec: number
  bootTime: string
  username: string
}

export interface HardwareInfo {
  items: HardwareItem[] | null
  systemType: string
  platform: string
  firmware: string
  secureBoot: string
  hypervisor: string
  dataSource: string
  collectedAt: string
}

export interface Overview {
  /** Unix milliseconds of the sample behind this snapshot. Zero means the
   *  sampler has not finished its first pass yet. */
  timestamp: number
  cpu: CPUStats
  memory: MemoryStats
  storage: StorageStats
  network: NetStats
  system: SystemInfo
  topProcesses: ProcessInfo[] | null
  point: MetricPoint
  /** Collectors that reported a problem; the rest of the snapshot is still valid. */
  errors: string[] | null
}

export interface AppInfo {
  version: string
  build: string
  runtime: string
  elevated: boolean
  startedAt: string
}

// ─── Shared by the analysis engines ────────────────────────────────────────

export type Severity = 'critical' | 'warning' | 'notice' | 'info'

/** One diagnosis, with the measured values the rule looked at. */
export interface Finding {
  at: number
  source: string
  /** Identifies the condition independently of its wording, so a title that
   *  changes with the numbers does not look like a new problem. */
  key: string
  severity: Severity
  title: string
  detail: string
  evidence: string[] | null
  advice: string
}

export interface HealthPoint {
  at: number
  score: number
  grade: string
  cpu: number
  memory: number
  storage: number
  thermal: number
  stability: number
}

// ─── 1. System Detective ───────────────────────────────────────────────────

export interface Diagnosis {
  at: number
  headline: string
  summary: string
  findings: Finding[] | null
  healthy: boolean
  rulesRun: number
  rulesFired: number
}

// ─── 2. Performance Timeline ───────────────────────────────────────────────

export interface TimelinePoint {
  at: number
  label: string
  cpu: number
  memory: number
  disk: number
  network: number
  cpuTemp: number | null
  /** How many raw samples this bucket averaged. */
  samples: number
}

export interface TimelineStats {
  path: string
  sizeBytes: number
  sampleCount: number
  hourlyCount: number
  oldestAt: number
  newestAt: number
  coverage: string
  lastError: string
  retention: string
}

// ─── 3. App Behavior Fingerprint ───────────────────────────────────────────

export interface AppSample {
  at: number
  cpu: number
  memory: number
  threads: number
  handles: number
}

export type AppTrend = 'rising' | 'falling' | 'steady' | 'new'

export interface AppProfile {
  name: string
  firstSeen: number
  lastSeen: number
  cpuAvg: number
  cpuPeak: number
  memAvg: number
  memPeak: number
  memFirst: number
  memLast: number
  diskRead: number
  diskWrite: number
  samples: number
  runs: number
  lastPid: number
  running: boolean
  trend: AppTrend
  history: AppSample[] | null
  category: string
}

export interface AppFingerprintPayload {
  apps: AppProfile[] | null
  tracked: number
  windowHours: number
  note: string
}

// ─── 4. Thermal Intelligence ───────────────────────────────────────────────

export interface SensorReading {
  label: string
  kind: 'cpu' | 'gpu' | 'storage' | 'motherboard' | 'fan' | string
  value: number
  unit: string
  source: string
  max: number | null
  critical: number | null
}

export interface ThermalPoint {
  at: number
  cpu: number
  peak: number
}

/** Records that a sensor source was probed and what happened. Showing this is
 *  how the app proves it did not invent a missing reading. */
export interface SourceAttempt {
  name: string
  ok: boolean
  count: number
  message: string
}

export type ThermalPressure = 'cool' | 'warm' | 'hot' | 'critical' | 'unknown'

export interface ThermalState {
  at: number
  sensors: SensorReading[] | null
  available: boolean
  availability: string
  cpuTemp: number | null
  peakTemp: number | null
  throttling: boolean
  throttleNote: string
  pressure: ThermalPressure
  pressureScore: number
  history: ThermalPoint[] | null
  findings: Finding[] | null
  sourcesTried: SourceAttempt[] | null
}

// ─── 5. Network Detective ──────────────────────────────────────────────────

export interface ConnectionEntry {
  protocol: string
  localAddr: string
  localPort: number
  remoteAddr: string
  remotePort: number
  state: string
  pid: number
  processName: string
}

export interface NetworkAppUsage {
  name: string
  pid: number
  recvBps: number
  sendBps: number
  recv: number
  send: number
  conns: number
  /** Estimated share of current traffic, 0-100. */
  share: number
}

export interface NetworkDetectivePayload {
  at: number
  downloadBps: number
  uploadBps: number
  totalRecv: number
  totalSent: number
  latencyMs: number | null
  latencySource: string
  activeAdapter: string
  apps: NetworkAppUsage[] | null
  connections: ConnectionEntry[] | null
  connectionCount: number
  established: number
  listening: number
  perProcessNote: string
  connectionsNote: string
  findings: Finding[] | null
  history: NetworkPoint[] | null
  adapterUsage: AdapterInfo[] | null
}

// ─── 6. Bottleneck Detector ────────────────────────────────────────────────

export interface BottleneckSignal {
  name: string
  value: number
  unit: string
  /** 0-100, how saturated this subsystem looks. */
  pressure: number
  detail: string
  available: boolean
  evidence: string[] | null
}

export type BottleneckConfidence = 'high' | 'medium' | 'low' | 'none'

export interface BottleneckVerdict {
  at: number
  primary: string
  primaryNote: string
  confidence: BottleneckConfidence
  signals: BottleneckSignal[] | null
  combination: boolean
  explanation: string
  advice: string[] | null
  windowSec: number
  samplesUsed: number
}

// ─── 7. Resource Leak Watcher ──────────────────────────────────────────────

export interface LeakSuspect {
  name: string
  pid: number
  firstMb: number
  currentMb: number
  growthMb: number
  growthPct: number
  slopeMbPerMin: number
  durationMin: number
  samples: number
  /** Always a possibility, never a certainty: the UI must phrase it that way. */
  confidence: 'high' | 'medium' | 'low'
  evidence: string[] | null
  history: AppSample[] | null
  advice: string
}

export interface LeakReport {
  at: number
  suspects: LeakSuspect[] | null
  tracked: number
  windowMinutes: number
  thresholdMb: number
  note: string
  enabled: boolean
  totalGrowthMb: number
}

// ─── 8. Smart Performance Profiles ─────────────────────────────────────────

export interface ProfileOption {
  key: string
  label: string
  current: string
  target: string
  changes: boolean
  requiresAdmin: boolean
  supported: boolean
  note: string
}

export interface PerformanceProfile {
  id: string
  name: string
  description: string
  options: ProfileOption[] | null
  applies: boolean
  active: boolean
  warnings: string[] | null
}

export interface ProfilePayload {
  at: number
  activeScheme: string
  activeSchemeId: string
  elevated: boolean
  profiles: PerformanceProfile[] | null
  baselineSet: boolean
  baselineScheme: string
  canApply: boolean
  applyNote: string
  lastResult: string
}

// ─── 9. System Health Score ────────────────────────────────────────────────

export interface HealthCategory {
  key: string
  label: string
  score: number
  weight: number
  /** False when the category had no usable data; its weight is redistributed. */
  available: boolean
  detail: string
  factors: string[] | null
}

export interface HealthReport {
  at: number
  score: number
  grade: string
  gradeNote: string
  categories: HealthCategory[] | null
  topIssues: string[] | null
  advice: string[] | null
  history: HealthPoint[] | null
  available: number
  total: number
  confidence: 'high' | 'medium' | 'low'
}

// ─── 10. One-Click Diagnostic Report ───────────────────────────────────────

export interface ReportOptions {
  includeTimeline: boolean
  includeApps: boolean
  includeThermal: boolean
  includeNetwork: boolean
  includeHealth: boolean
  includeProcs: boolean
}

export interface ReportResult {
  ok: boolean
  path: string
  bytes: number
  pages: number
  sections: number
  error: string
  generated: number
}

// ─── DroidScope's own footprint ────────────────────────────────────────────

export interface SelfUsage {
  cpuPercent: number
  memoryMb: number
  handles: number
  uptimeSec: number
  goroutines: number
  storeQueued: number
}

export interface StorageStatsPayload {
  path: string
  sizeBytes: number
  sampleCount: number
  hourlyCount: number
  appCount: number
  appSamples: number
  findingCount: number
  healthCount: number
  oldestSample: number
  lastError: string
}

// ─── Smart disk analyser ───────────────────────────────────────────────────

export interface DiskEntry {
  path: string
  name: string
  size: number
  isDir: boolean
  modTime: number
  /** Percentage of the scanned total. */
  share: number
}

export interface DiskFile {
  path: string
  name: string
  size: number
  modTime: number
}

export interface DiskSuggestion {
  /** temp, windows-temp, update-cache, recycle-bin, installers, logs, cache */
  kind: string
  path: string
  size: number
}

export interface DiskScan {
  root: string
  at: number
  totalBytes: number
  files: number
  dirs: number
  entries: DiskEntry[] | null
  largeFiles: DiskFile[] | null
  suggestions: DiskSuggestion[] | null
  truncated: boolean
  skipped: number
  durationMs: number
  error: string
}

// ─── Driver and device intelligence ────────────────────────────────────────

export interface DriverDevice {
  name: string
  class: string
  manufacturer: string
  deviceId: string
  status: string
  errorCode: number
  problem: boolean
  unknown: boolean
  signed: boolean
  driverVersion: string
  driverDate: number
  infName: string
}

export interface DriverReport {
  at: number
  total: number
  problemCount: number
  unknownCount: number
  unsignedCount: number
  devices: DriverDevice[] | null
  error: string
}

// ─── Smart automation rules ────────────────────────────────────────────────

export interface AutomationRule {
  id: string
  enabled: boolean
  /** cpu, memory, temperature, diskBusy, diskFree */
  metric: string
  /** gt, gte, lt, lte */
  operator: string
  threshold: number
  durationSec: number
  cooldownSec: number
  label: string
  createdAt: number
}

export interface AutomationAlert {
  id: string
  ruleId: string
  at: number
  metric: string
  operator: string
  value: number
  threshold: number
  severity: string
}

export interface AutomationState {
  at: number
  rules: AutomationRule[] | null
  alerts: AutomationAlert[] | null
  values: Record<string, number>
  storageError: string
}