import { call } from "./wails"
import type {
  ArchivePreview,
  ArchiveTools,
  Bookmark,
  Bootstrap,
  Command,
  CommandCategory,
  CommandRun,
  EditorDocument,
  EnqueueOptions,
  EnqueueResult,
  FileEntry,
  Group,
  HistoryEntry,
  FileOpRequest,
  ItemResult,
  KnownHost,
  LaneInfo,
  Listing,
  LocalListing,
  MonitorSnapshot,
  NetSnapshot,
  Process,
  Properties,
  SaveResult,
  SearchHit,
  Server,
  ServerInput,
  Settings,
  TransferItem,
  TunnelProfile,
  TunnelStatus,
  Unit,
} from "./types"

export interface FileFilter {
  name: string
  pattern: string
}

const c = <T>(s: string, m: string) => (...a: unknown[]) => call<T>(s, m, ...a)

export const AppAPI = {
  bootstrap: () => call<Bootstrap>("App", "GetBootstrap"),
  saveSettings: (s: Settings) => call<Settings>("App", "SaveSettings", s),
  resetSettings: () => call<Settings>("App", "ResetSettings"),
  saveWorkspace: (doc: string) => call<void>("App", "SaveWorkspace", doc),
  resolvePrompt: (id: string, payload: string) => call<void>("App", "ResolvePrompt", id, payload),
  netStats: () => call<{ stats: NetSnapshot; weak: boolean }>("App", "NetStats"),
  setWeakMode: (on: boolean) => call<Settings>("App", "SetWeakMode", on),
  pickFiles: (title: string) => call<string[] | null>("App", "PickFiles", title),
  pickFile: (title: string, filters: FileFilter[] = []) => call<string>("App", "PickFile", title, filters),
  pickFolder: (title: string) => call<string>("App", "PickFolder", title),
  pickFolderFrom: (title: string, start: string) => call<string>("App", "PickFolderFrom", title, start),
  pickSaveFile: (title: string, defaultName: string, filters: FileFilter[] = []) => call<string>("App", "PickSaveFile", title, defaultName, filters),
  saveTextFile: (path: string, content: string) => call<void>("App", "SaveTextFile", path, content),
  hideToTray: () => call<boolean>("App", "HideToTray"),
  confirmQuit: () => call<void>("App", "ConfirmQuit"),
  activeTransfers: () => call<number>("App", "ActiveTransfers"),
  backupCreate: (path: string) => call<void>("App", "BackupCreate", path),
  backupRestore: (path: string) => call<void>("App", "BackupRestore", path),
  exportSettings: (path: string) => call<void>("App", "ExportSettings", path),
  importSettings: (path: string) => call<Settings>("App", "ImportSettings", path),
  logsTail: (lines: number) => call<string>("App", "LogsTail", lines),
  logsClear: () => call<void>("App", "LogsClear"),
  openFolder: (kind: "data" | "logs" | "backups") => call<void>("App", "OpenFolder", kind),
}

export const ServersAPI = {
  list: () => call<Server[]>("Servers", "List"),
  get: (id: number) => call<Server>("Servers", "Get", id),
  save: (input: ServerInput) => call<Server>("Servers", "Save", input),
  remove: (id: number) => call<void>("Servers", "Delete", id),
  duplicate: (id: number, suffix: string) => call<Server>("Servers", "Duplicate", id, suffix),
  setFavorite: (id: number, fav: boolean) => call<void>("Servers", "SetFavorite", id, fav),
  move: (id: number, groupId: number, sort: number) => call<void>("Servers", "Move", id, groupId, sort),
  groups: () => call<Group[]>("Servers", "Groups"),
  saveGroup: (g: Group) => call<Group>("Servers", "SaveGroup", g),
  deleteGroup: (id: number) => call<void>("Servers", "DeleteGroup", id),
  connect: (id: number) => call<{ latencyMs: number; rttMs: number }>("Servers", "Connect", id),
  disconnect: (id: number) => call<void>("Servers", "Disconnect", id),
  isConnected: (id: number) => call<boolean>("Servers", "IsConnected", id),
  lanes: () => call<LaneInfo[]>("Servers", "Lanes"),
  check: (ids: number[]) => call<{ id: number; online: boolean; ms: number; error?: string }[]>("Servers", "Check", ids),
  history: (limit: number) => call<HistoryEntry[]>("Servers", "History", limit),
  clearHistory: () => call<void>("Servers", "ClearHistory"),
  exportTo: (path: string, ids: number[], includeSecrets: boolean, passphrase: string) => call<number>("Servers", "Export", path, ids, includeSecrets, passphrase),
  importFrom: (path: string, passphrase: string) => call<number>("Servers", "Import", path, passphrase),
  importSSHConfig: (path: string) => call<number>("Servers", "ImportSSHConfig", path),
  knownHosts: () => call<KnownHost[]>("Servers", "KnownHosts"),
  deleteKnownHost: (id: number) => call<void>("Servers", "DeleteKnownHost", id),
  importKnownHosts: (path: string) => call<number>("Servers", "ImportKnownHosts", path),
  publicKey: (id: number) => call<string>("Servers", "PublicKey", id),
}

export interface OpenOptions {
  cols: number
  rows: number
  persist: string
  cwd: string
  termType: string
}

export const TermAPI = {
  open: (id: string, serverId: number, opts: OpenOptions) => call<void>("Terminal", "Open", id, serverId, opts),
  write: (id: string, seq: number, data: string) => call<void>("Terminal", "Write", id, seq, data),
  ack: (id: string, n: number) => call<void>("Terminal", "Ack", id, n),
  resize: (id: string, cols: number, rows: number) => call<void>("Terminal", "Resize", id, cols, rows),
  close: (id: string) => call<void>("Terminal", "Close", id),
  reconnect: (id: string) => call<void>("Terminal", "Reconnect", id),
  cancelReconnect: (id: string) => call<void>("Terminal", "CancelReconnect", id),
  resetInput: (id: string) => call<void>("Terminal", "ResetInput", id),
  startLog: (id: string, path: string) => call<void>("Terminal", "StartLog", id, path),
  stopLog: (id: string) => call<void>("Terminal", "StopLog", id),
}

export const FilesAPI = {
  home: (s: number) => call<string>("Files", "Home", s),
  list: (s: number, dir: string, hidden: boolean) => call<Listing>("Files", "List", s, dir, hidden),
  completeDirs: (s: number, dir: string, hidden: boolean) => call<string[]>("Files", "CompleteDirs", s, dir, hidden),
  stat: (s: number, p: string) => call<FileEntry>("Files", "Stat", s, p),
  exists: (s: number, paths: string[]) => call<Record<string, boolean>>("Files", "Exists", s, paths),
  mkdir: (s: number, parent: string, name: string) => call<string>("Files", "Mkdir", s, parent, name),
  createFile: (s: number, parent: string, name: string) => call<string>("Files", "CreateFile", s, parent, name),
  rename: (s: number, p: string, name: string) => call<string>("Files", "Rename", s, p, name),
  remove: (s: number, paths: string[], recursive: boolean) => call<ItemResult[]>("Files", "Delete", s, paths, recursive),
  copy: (s: number, paths: string[], dest: string, policy: string) => call<ItemResult[]>("Files", "Copy", s, paths, dest, policy),
  move: (s: number, paths: string[], dest: string, policy: string) => call<ItemResult[]>("Files", "Move", s, paths, dest, policy),
  chmod: (s: number, paths: string[], mode: string, recursive: boolean) => call<ItemResult[]>("Files", "Chmod", s, paths, mode, recursive),
  chown: (s: number, paths: string[], owner: string, recursive: boolean) => call<ItemResult[]>("Files", "Chown", s, paths, owner, recursive),
  /** Runs in the background; progress arrives as "fileop:progress". */
  startOp: (req: FileOpRequest) => call<string>("Files", "StartOp", req),
  cancelOp: (id: string) => call<void>("Files", "CancelOp", id),
  symlink: (s: number, target: string, link: string) => call<void>("Files", "Symlink", s, target, link),
  dirSize: (s: number, p: string) => call<number>("Files", "DirSize", s, p),
  search: (s: number, root: string, pattern: string, recursive: boolean) => call<SearchHit[]>("Files", "Search", s, root, pattern, recursive),
  properties: (s: number, p: string) => call<Properties>("Files", "Properties", s, p),
  bookmarks: (s: number) => call<Bookmark[]>("Files", "Bookmarks", s),
  addBookmark: (s: number, p: string, name: string) => call<void>("Files", "AddBookmark", s, p, name),
  removeBookmark: (id: number) => call<void>("Files", "RemoveBookmark", id),
  pathHistory: (s: number) => call<string[]>("Files", "PathHistory", s),
}

export const TransfersAPI = {
  list: () => call<TransferItem[]>("Transfers", "List"),
  upload: (s: number, local: string[], remoteDir: string, o: EnqueueOptions) => call<EnqueueResult>("Transfers", "Upload", s, local, remoteDir, o),
  download: (s: number, remote: string[], localDir: string, o: EnqueueOptions) => call<EnqueueResult>("Transfers", "Download", s, remote, localDir, o),
  relay: (src: number, remote: string[], dst: number, dstDir: string, o: EnqueueOptions) => call<EnqueueResult>("Transfers", "Relay", src, remote, dst, dstDir, o),
  defaultDownloadDir: () => call<string>("Transfers", "DefaultDownloadDir"),
  pause: c<void>("Transfers", "Pause"),
  resume: c<void>("Transfers", "Resume"),
  cancel: c<void>("Transfers", "Cancel"),
  retry: c<void>("Transfers", "Retry"),
  remove: c<void>("Transfers", "Remove"),
  restartFromZero: c<void>("Transfers", "RestartFromZero"),
  setPriority: (id: number, p: number) => call<void>("Transfers", "SetPriority", id, p),
  pauseAll: () => call<void>("Transfers", "PauseAll"),
  resumeAll: () => call<void>("Transfers", "ResumeAll"),
  clearFinished: () => call<void>("Transfers", "ClearFinished"),
  revealLocal: (p: string) => call<void>("Transfers", "RevealLocal", p),
}

export const ArchiveAPI = {
  tools: (s: number, refresh: boolean) => call<ArchiveTools>("Archive", "Tools", s, refresh),
  list: (s: number, p: string) => call<ArchivePreview>("Archive", "List", s, p),
  extract: (req: { serverId: number; archive: string; dest: string; mode: string; overwrite: boolean }) => call<string>("Archive", "Extract", req),
  compress: (req: { serverId: number; paths: string[]; output: string; format: string; level: number }) => call<string>("Archive", "Compress", req),
  cancel: (job: string) => call<void>("Archive", "Cancel", job),
}

export const EditorAPI = {
  open: (s: number, p: string, force: boolean) => call<EditorDocument>("Editor", "Open", s, p, force),
  save: (req: { serverId: number; path: string; content: string; baseHash: string; baseMtime: number; force: boolean; backup: boolean; bom: boolean }) =>
    call<SaveResult>("Editor", "Save", req),
  preview: (s: number, p: string) => call<string>("Editor", "Preview", s, p),
  stat: (s: number, p: string) => call<{ modTime: number; size: number }>("Editor", "Stat", s, p),
}

export const CommandsAPI = {
  list: () => call<Command[]>("Commands", "List"),
  save: (cmd: Partial<Command>) => call<Command>("Commands", "Save", cmd),
  remove: (id: number) => call<void>("Commands", "Delete", id),
  duplicate: (id: number, suffix: string) => call<Command>("Commands", "Duplicate", id, suffix),
  setFlags: (id: number, favorite: boolean, pinned: boolean) => call<void>("Commands", "SetFlags", id, favorite, pinned),
  categories: () => call<CommandCategory[]>("Commands", "Categories"),
  saveCategory: (c: Partial<CommandCategory>) => call<CommandCategory>("Commands", "SaveCategory", c),
  deleteCategory: (id: number) => call<void>("Commands", "DeleteCategory", id),
  render: (body: string, values: Record<string, string>) => call<{ text: string; dangerous: string[] | null }>("Commands", "Render", body, values),
  check: (text: string) => call<string[] | null>("Commands", "Check", text),
  recordRun: (id: number, serverId: number, serverName: string, rendered: string, executed: boolean) =>
    call<void>("Commands", "RecordRun", id, serverId, serverName, rendered, executed),
  runs: (limit: number) => call<CommandRun[]>("Commands", "Runs", limit),
  clearRuns: () => call<void>("Commands", "ClearRuns"),
  exportTo: (path: string) => call<number>("Commands", "Export", path),
  importFrom: (path: string) => call<number>("Commands", "Import", path),
}

export const MonitorAPI = {
  start: (s: number) => call<void>("Monitor", "Start", s),
  stop: (s: number) => call<void>("Monitor", "Stop", s),
  last: (s: number) => call<MonitorSnapshot | null>("Monitor", "Last", s),
  processes: (s: number) => call<Process[]>("Monitor", "Processes", s),
  kill: (s: number, pid: number, signal: string) => call<void>("Monitor", "Kill", s, pid, signal),
}

export const ServicesAPI = {
  available: (s: number) => call<boolean>("Services", "Available", s),
  list: (s: number) => call<Unit[]>("Services", "List", s),
  action: (s: number, unit: string, action: string, sudo: string) => call<string>("Services", "Action", s, unit, action, sudo),
  status: (s: number, unit: string) => call<string>("Services", "Status", s, unit),
  logs: (s: number, unit: string, lines: number) => call<string>("Services", "Logs", s, unit, lines),
  follow: (s: number, unit: string) => call<string>("Services", "Follow", s, unit),
  stopFollow: (id: string) => call<void>("Services", "StopFollow", id),
}

export const TunnelsAPI = {
  list: () => call<TunnelProfile[]>("Tunnels", "List"),
  save: (p: TunnelProfile) => call<TunnelProfile>("Tunnels", "Save", p),
  remove: (id: number) => call<void>("Tunnels", "Delete", id),
  start: (id: number) => call<void>("Tunnels", "Start", id),
  stop: (id: number) => call<void>("Tunnels", "Stop", id),
  statuses: () => call<TunnelStatus[]>("Tunnels", "Statuses"),
  checkPort: (host: string, port: number) => call<void>("Tunnels", "CheckPort", host, port),
}

export const LocalAPI = {
  home: () => call<string>("Local", "Home"),
  drives: () => call<string[]>("Local", "Drives"),
  list: (p: string, hidden: boolean) => call<LocalListing>("Local", "List", p, hidden),
  mkdir: (parent: string, name: string) => call<string>("Local", "Mkdir", parent, name),
  rename: (p: string, name: string) => call<string>("Local", "Rename", p, name),
  remove: (paths: string[]) => call<void>("Local", "Delete", paths),
  reveal: (p: string) => call<void>("Local", "Reveal", p),
  open: (p: string) => call<void>("Local", "Open", p),
}
