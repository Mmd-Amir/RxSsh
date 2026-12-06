import { create } from "zustand"
import type { Bootstrap, ConnStatus, Group, Lane, NetSnapshot, Server, Settings } from "@/lib/types"
import { uid } from "@/lib/utils"

// ---------------------------------------------------------------- Tabs & layout

export type PaneNode =
  | { kind: "term"; id: string; termId: string; cwd?: string }
  | { kind: "split"; id: string; dir: "row" | "col"; ratio: number; a: PaneNode; b: PaneNode }

export type TabKind = "session" | "files" | "editor" | "image" | "monitor" | "services" | "tunnels" | "local" | "welcome"

export interface Tab {
  id: string
  kind: TabKind
  serverId: number
  title: string
  /** session tabs */
  layout?: PaneNode
  activePane?: string
  filesDock?: "none" | "end" | "start" | "bottom"
  filesSize?: number
  /** editor/image tabs */
  path?: string
  dirty?: boolean
  /** editor tabs: open an HTML file in browser preview */
  preview?: boolean
}

export type DockTab = "transfers" | "commands" | "history"

export interface Layout {
  sidebarOpen: boolean
  sidebarWidth: number
  dockOpen: boolean
  dockHeight: number
  dockTab: DockTab
  focusMode: boolean
}

export interface ServerState {
  lanes: Partial<Record<Lane, ConnStatus>>
  rttMs: number
  latencyMs: number
  probe?: { online: boolean; ms: number }
}

interface AppState {
  boot: Bootstrap | null
  settings: Settings | null
  servers: Server[]
  groups: Group[]
  conn: Record<number, ServerState>
  net: NetSnapshot | null
  weak: boolean
  tabs: Tab[]
  activeTab: string
  layout: Layout
  /** id of the terminal that receives snippet commands */
  focusedTerm: { termId: string; serverId: number } | null
  editorDialog: null | { serverId: number; path: string }

  setBoot(b: Bootstrap): void
  setSettings(s: Settings): void
  setServers(s: Server[]): void
  setGroups(g: Group[]): void
  upsertServer(s: Server): void
  removeServer(id: number): void
  applyConn(st: ConnStatus): void
  setProbe(id: number, p: { online: boolean; ms: number }): void
  setNet(n: NetSnapshot, weak: boolean): void
  setWeak(w: boolean): void

  openTab(t: Omit<Tab, "id"> & { id?: string }, focus?: boolean): string
  closeTab(id: string): void
  activate(id: string): void
  updateTab(id: string, patch: Partial<Tab>): void
  moveTab(from: number, to: number): void
  nextTab(dir: 1 | -1): void
  setLayout(patch: Partial<Layout>): void
  setFocusedTerm(f: { termId: string; serverId: number } | null): void
  restoreTabs(tabs: Tab[], active: string, layout: Partial<Layout>): void
}

export const DEFAULT_LAYOUT: Layout = {
  sidebarOpen: true,
  sidebarWidth: 280,
  dockOpen: false,
  dockHeight: 260,
  dockTab: "transfers",
  focusMode: false,
}

export function newTermPane(cwd?: string): PaneNode {
  return { kind: "term", id: uid(10), termId: uid(20), cwd }
}

export const useApp = create<AppState>((set, get) => ({
  boot: null,
  settings: null,
  servers: [],
  groups: [],
  conn: {},
  net: null,
  weak: false,
  tabs: [],
  activeTab: "",
  layout: DEFAULT_LAYOUT,
  focusedTerm: null,
  editorDialog: null,

  setBoot: (b) => set({ boot: b, settings: b.settings, weak: b.weak }),
  setSettings: (s) => set({ settings: s }),
  setServers: (servers) => set({ servers }),
  setGroups: (groups) => set({ groups }),
  upsertServer: (s) =>
    set((st) => {
      const i = st.servers.findIndex((x) => x.id === s.id)
      const servers = [...st.servers]
      if (i >= 0) servers[i] = s
      else servers.push(s)
      return { servers, tabs: st.tabs.map((t) => (t.serverId === s.id && t.kind !== "editor" && t.kind !== "image" ? { ...t, title: s.name } : t)) }
    }),
  removeServer: (id) => set((st) => ({ servers: st.servers.filter((s) => s.id !== id) })),
  applyConn: (c) =>
    set((st) => {
      const prev = st.conn[c.serverId] ?? { lanes: {}, rttMs: 0, latencyMs: 0 }
      const next: ServerState = { ...prev, lanes: { ...prev.lanes, [c.lane]: c } }
      if (c.rttMs) next.rttMs = c.rttMs
      if (c.latencyMs) next.latencyMs = c.latencyMs
      return { conn: { ...st.conn, [c.serverId]: next } }
    }),
  setProbe: (id, p) =>
    set((st) => {
      const prev = st.conn[id] ?? { lanes: {}, rttMs: 0, latencyMs: 0 }
      return { conn: { ...st.conn, [id]: { ...prev, probe: p } } }
    }),
  setNet: (net, weak) => set({ net, weak }),
  setWeak: (weak) => set({ weak }),

  openTab: (t, focus = true) => {
    const id = t.id ?? uid(10)
    set((st) => ({ tabs: [...st.tabs, { ...t, id }], activeTab: focus ? id : st.activeTab }))
    return id
  },
  closeTab: (id) =>
    set((st) => {
      const i = st.tabs.findIndex((t) => t.id === id)
      if (i < 0) return {}
      const tabs = st.tabs.filter((t) => t.id !== id)
      let activeTab = st.activeTab
      if (activeTab === id) activeTab = tabs[Math.min(i, tabs.length - 1)]?.id ?? ""
      return { tabs, activeTab }
    }),
  activate: (id) => set({ activeTab: id }),
  updateTab: (id, patch) => set((st) => ({ tabs: st.tabs.map((t) => (t.id === id ? { ...t, ...patch } : t)) })),
  moveTab: (from, to) =>
    set((st) => {
      const tabs = [...st.tabs]
      const [m] = tabs.splice(from, 1)
      tabs.splice(to, 0, m)
      return { tabs }
    }),
  nextTab: (dir) => {
    const { tabs, activeTab } = get()
    if (!tabs.length) return
    const i = tabs.findIndex((t) => t.id === activeTab)
    const n = (i + dir + tabs.length) % tabs.length
    set({ activeTab: tabs[n].id })
  },
  setLayout: (patch) => set((st) => ({ layout: { ...st.layout, ...patch } })),
  setFocusedTerm: (f) => set({ focusedTerm: f }),
  restoreTabs: (tabs, active, layout) => set((st) => ({ tabs, activeTab: active, layout: { ...st.layout, ...layout } })),
}))

export function serverById(id: number): Server | undefined {
  return useApp.getState().servers.find((s) => s.id === id)
}

/** Aggregated connection state for the sidebar LED. */
export function serverLed(st: ServerState | undefined): "online" | "connecting" | "lost" | "idle" | "error" {
  if (!st) return "idle"
  const lanes = Object.values(st.lanes)
  if (lanes.some((l) => l?.state === "connected")) return "online"
  if (lanes.some((l) => l?.state === "connecting")) return "connecting"
  if (lanes.some((l) => l?.state === "lost")) return "lost"
  if (lanes.some((l) => l?.state === "failed")) return "error"
  return "idle"
}

/** Replaces terminal ids in a restored layout (sessions start fresh). */
export function freshLayout(n: PaneNode): PaneNode {
  if (n.kind === "term") return { ...n, termId: uid(20) }
  return { ...n, a: freshLayout(n.a), b: freshLayout(n.b) }
}
