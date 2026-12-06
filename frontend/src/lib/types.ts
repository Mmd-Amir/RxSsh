// Mirrors of the Go structs exchanged with the backend.

export type Lang = "fa" | "en"
export type Theme = "dark" | "light" | "system"

export interface TerminalSettings {
  fontFamily: string
  fontSize: number
  lineHeight: number
  cursorStyle: "block" | "bar" | "underline"
  cursorBlink: boolean
  scrollback: number
  colorScheme: string
  copyOnSelect: boolean
  rightClickPaste: boolean
  bracketedPaste: boolean
  multilinePasteWarn: boolean
  termType: string
  persistSession: "" | "tmux" | "screen"
  webgl: boolean
  bell: boolean
}

export interface Settings {
  language: Lang
  theme: Theme
  uiFont: string
  uiFontSize: number
  terminal: TerminalSettings
  editor: { fontFamily: string; fontSize: number; wordWrap: boolean; backupOnSave: boolean; maxFileMB: number; minimap: boolean }
  network: {
    connectTimeoutSec: number
    authTimeoutSec: number
    keepAliveSec: number
    keepAliveMax: number
    tcpKeepAliveSec: number
    sftpTimeoutSec: number
    autoReconnect: boolean
    reconnectMaxAttempts: number
    reconnectBaseSec: number
    reconnectMaxSec: number
    weakMode: boolean
    adaptiveWeak: boolean
    maxConnsPerServer: number
    idleCloseSec: number
  }
  transfer: {
    uploadMode: "unlimited" | "fixed" | "smart"
    uploadLimitKB: number
    downloadMode: "unlimited" | "fixed" | "smart"
    downloadLimitKB: number
    maxConcurrent: number
    chunkKB: number
    pipelineDepth: number
    stallTimeoutSec: number
    verifySha256: boolean
    autoResumeOnStart: boolean
    reservePercent: number
    terminalPriority: boolean
    defaultDownloadDir: string
    conflictPolicy: "ask" | "overwrite" | "rename" | "skip"
    maxRetries: number
    resumeVerifyKB: number
  }
  monitor: { intervalSec: number; weakIntervalSec: number; pauseInWeak: boolean }
  notifications: { transferComplete: boolean; transferFailed: boolean; disconnect: boolean; reconnect: boolean }
  security: { confirmDestructive: boolean; confirmDelete: boolean; confirmMultiline: boolean }
  logs: { level: string; keepDays: number }
  app: {
    minimizeToTray: boolean
    closeToTray: boolean
    restoreWorkspace: boolean
    confirmOnExit: boolean
    showHidden: boolean
    syncTerminalPath: boolean
  }
  shortcuts: Record<string, string>
}

export interface Paths {
  root: string
  db: string
  logs: string
  temp: string
  backups: string
  webview: string
  portable: boolean
}

export interface Bootstrap {
  version: string
  settings: Settings
  paths: Paths
  portable: boolean
  platform: string
  weak: boolean
  schema: number
  restored: boolean
  workspace: string
}

export type AuthMethod = "auto" | "password" | "key" | "agent" | "keyboard"

export interface Server {
  id: number
  name: string
  host: string
  port: number
  username: string
  authMethod: AuthMethod
  hasPassword: boolean
  keyPath: string
  hasPrivateKey: boolean
  hasPassphrase: boolean
  groupId: number
  jumpServerId: number
  favorite: boolean
  color: string
  icon: string
  notes: string
  keepAliveSec: number
  persistSession: "" | "tmux" | "screen"
  startupDir: string
  termType: string
  sort: number
  connectCount: number
  lastConnectedAt: number
  createdAt: number
  updatedAt: number
}

export interface SecretInput {
  action: "keep" | "set" | "clear"
  value: string
}

export interface ServerInput extends Server {
  password: SecretInput
  privateKey: SecretInput
  passphrase: SecretInput
}

export interface Group {
  id: number
  name: string
  color: string
  sort: number
  collapsed: boolean
}

export interface HistoryEntry {
  id: number
  serverId: number
  serverName: string
  startedAt: number
  endedAt: number
  status: string
  error: string
  latencyMs: number
}

export interface KnownHost {
  id: number
  host: string
  port: number
  keyType: string
  fingerprint: string
  publicKey: string
  addedAt: number
  lastSeenAt: number
}

export type Lane = "terminal" | "browse" | "transfer" | "monitor" | "ops" | "tunnel"

export interface ConnStatus {
  serverId: number
  lane: Lane
  state: "connecting" | "connected" | "lost" | "closed" | "failed"
  error?: string
  latencyMs: number
  rttMs: number
}

export interface NetSnapshot {
  uploadRate: number
  downloadRate: number
  uploadSpeed: number
  downloadSpeed: number
  capacityUp: number
  rttMs: number
  baseRttMs: number
  jitterMs: number
  congested: boolean
  interactive: boolean
  weakSuggested: boolean
  lossScore: number
  uploadMode: string
  downloadMode: string
}

export interface TermState {
  state: "connecting" | "connected" | "reconnecting" | "disconnected" | "exited" | "failed" | "closed"
  attempt?: number
  maxAttempts?: number
  nextInMs?: number
  error?: string
  exitCode?: number
  reconnected?: boolean
}

export interface FileEntry {
  name: string
  path: string
  size: number
  mode: number
  perm: string
  modeString: string
  isDir: boolean
  isLink: boolean
  linkTarget?: string
  linkBroken?: boolean
  modTime: number
  uid: number
  gid: number
  owner: string
  group: string
  hidden: boolean
}

export interface Listing {
  path: string
  parent: string
  entries: FileEntry[]
  truncated: boolean
}

export interface ItemResult {
  path: string
  ok: boolean
  error?: string
  dest?: string
}

/** A background delete/copy/move/permission change (Files.StartOp). */
export interface FileOpRequest {
  serverId: number
  op: "delete" | "copy" | "move" | "perm"
  paths: string[]
  destDir?: string
  policy?: string
  mode?: string
  owner?: string
  recursive?: boolean
}

/** "fileop:progress": done items out of total; the last event has finished. */
export interface FileOpProgress {
  id: string
  op: FileOpRequest["op"]
  serverId: number
  total: number
  done: number
  failed: number
  current?: string
  finished?: boolean
  cancelled?: boolean
  /** Final event only: up to 50 failed items. */
  errors?: ItemResult[]
}

export interface SearchHit {
  path: string
  name: string
  isDir: boolean
  size: number
  modTime: number
}

export interface Properties extends FileEntry {
  realPath: string
  description: string
  mime: string
}

export interface Bookmark {
  id: number
  serverId: number
  path: string
  name: string
}

export type TransferStatus = "queued" | "running" | "paused" | "waiting" | "completed" | "failed" | "cancelled" | "skipped"

export interface TransferItem {
  id: number
  batchId: string
  batchLabel: string
  serverId: number
  destServerId: number
  direction: "upload" | "download" | "relay"
  isDir: boolean
  src: string
  dst: string
  size: number
  confirmed: number
  status: TransferStatus
  priority: number
  attempts: number
  errorCode: string
  errorDetail: string
  srcMtime: number
  srcSize: number
  verify: boolean
  sha256: string
  conflict: string
  note: string
  avgSpeed: number
  createdAt: number
  startedAt: number
  updatedAt: number
  finishedAt: number
  transferred: number
  speed: number
  eta: number
  phase: string
  nextRetryAt: number
}

export interface TransferProgress {
  id: number
  transferred: number
  size: number
  speed: number
  avgSpeed: number
  eta: number
  phase: string
}

export interface EnqueueOptions {
  conflict: "overwrite" | "rename" | "skip"
  verify: boolean
  priority: number
}

export interface EnqueueResult {
  batchId: string
  files: number
  folders: number
  bytes: number
  skipped: number
}

export interface ArchiveTools {
  tar: boolean
  gzip: boolean
  bzip2: boolean
  xz: boolean
  zip: boolean
  unzip: boolean
  sevenZ: string
  unrar: boolean
  rar: boolean
  bsdtar: boolean
  extract: string[] | null
  create: string[] | null
}

export interface ArchiveEntry {
  name: string
  size: number
  isDir: boolean
  link?: string
}

/** First entries of an archive (the listing stops early for huge archives). */
export interface ArchivePreview {
  entries: ArchiveEntry[]
  count: number
  size: number
  sizeKnown: boolean
  truncated: boolean
}

export interface ArchiveProgress {
  jobId: string
  percent: number
  /** checking: validating members · running · finishing: moving into place · reconnecting: connection lost, the job keeps running on the server · retrying: second extractor */
  phase?: "checking" | "running" | "finishing" | "reconnecting" | "retrying"
  checked?: number
  /** Member being written now and how far it has got (-1 = unknown). */
  current?: string
  currentPct?: number
  line?: string
  done?: boolean
  error?: string
  output?: string
  cancelled?: boolean
  /** After a cancel or failure, everything the job wrote was removed. */
  cleaned?: boolean
}

export interface EditorDocument {
  path: string
  realPath: string
  content: string
  size: number
  modTime: number
  mode: number
  hash: string
  eol: "lf" | "crlf"
  language: string
  readOnly: boolean
  bom: boolean
}

export interface SaveResult {
  hash: string
  modTime: number
  size: number
  backup?: string
}

export interface Command {
  id: number
  name: string
  description: string
  body: string
  categoryId: number
  favorite: boolean
  pinned: boolean
  confirm: boolean
  runCount: number
  lastRunAt: number
  variables: { name: string; default: string }[]
  dangerous: string[]
}

export interface CommandCategory {
  id: number
  name: string
  color: string
  sort: number
}

export interface CommandRun {
  id: number
  commandId: number
  name: string
  serverId: number
  serverName: string
  rendered: string
  executed: boolean
  at: number
}

export interface SystemInfo {
  hostname: string
  os: string
  kernel: string
  arch: string
  cpuModel: string
  cores: number
}

export interface Disk {
  mount: string
  fs: string
  total: number
  used: number
  free: number
}

export interface MonitorSnapshot {
  at: number
  info: SystemInfo
  cpu: number
  memTotal: number
  memUsed: number
  memAvail: number
  swapTotal: number
  swapUsed: number
  load: [number, number, number]
  uptime: number
  netRx: number
  netTx: number
  disks: Disk[] | null
  paused: boolean
  error?: string
}

export interface Process {
  pid: number
  user: string
  cpu: number
  mem: number
  rss: number
  elapsed: string
  command: string
  args: string
}

export interface Unit {
  name: string
  load: string
  active: string
  sub: string
  description: string
  enabled: string
}

export interface TunnelProfile {
  id: number
  serverId: number
  name: string
  kind: "local" | "remote" | "dynamic"
  bindHost: string
  bindPort: number
  targetHost: string
  targetPort: number
  autoStart: boolean
  autoReconnect: boolean
}

export interface TunnelStatus {
  id: number
  state: "stopped" | "starting" | "running" | "reconnecting" | "error"
  error?: string
  connections: number
  bytesIn: number
  bytesOut: number
}

export interface LocalEntry {
  name: string
  path: string
  size: number
  isDir: boolean
  modTime: number
  hidden: boolean
}

export interface LocalListing {
  path: string
  parent: string
  entries: LocalEntry[]
}

export interface HostKeyPrompt {
  id: string
  serverId: number
  host: string
  port: number
  keyType: string
  fingerprint: string
  md5: string
  otherKnown: boolean
}

export interface SecretPrompt {
  id: string
  serverId: number
  kind: "password" | "passphrase" | "keyboard"
  host: string
  user: string
  name: string
  instruction: string
  questions: string[] | null
  echo: boolean[] | null
}

export interface LaneInfo {
  serverId: number
  lane: Lane
  connected: boolean
  refs: number
  rttMs: number
  latencyMs: number
}
