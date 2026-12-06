import { ServersAPI } from "@/lib/api"
import { newTermPane, useApp } from "@/store/app"
import { toastError } from "@/components/toast"

/** Opens (or focuses) a terminal session tab for a server. */
export function openSession(serverId: number, opts: { newTab?: boolean; cwd?: string } = {}) {
  const st = useApp.getState()
  const server = st.servers.find((s) => s.id === serverId)
  if (!server) return
  if (!opts.newTab && !opts.cwd) {
    const existing = st.tabs.find((t) => t.kind === "session" && t.serverId === serverId)
    if (existing) return st.activate(existing.id)
  }
  const pane = newTermPane(opts.cwd)
  st.openTab({ kind: "session", serverId, title: server.name, layout: pane, activePane: pane.id, filesDock: "none", filesSize: 0.62 })
}

export function openFiles(serverId: number) {
  const st = useApp.getState()
  const server = st.servers.find((s) => s.id === serverId)
  if (!server) return
  const existing = st.tabs.find((t) => t.kind === "files" && t.serverId === serverId)
  if (existing) return st.activate(existing.id)
  st.openTab({ kind: "files", serverId, title: server.name })
}

export function openTool(kind: "monitor" | "services", serverId: number) {
  const st = useApp.getState()
  const server = st.servers.find((s) => s.id === serverId)
  if (!server) return
  const existing = st.tabs.find((t) => t.kind === kind && t.serverId === serverId)
  if (existing) return st.activate(existing.id)
  st.openTab({ kind, serverId, title: server.name })
}

export async function reloadServers() {
  try {
    const [servers, groups] = await Promise.all([ServersAPI.list(), ServersAPI.groups()])
    useApp.getState().setServers(servers)
    useApp.getState().setGroups(groups)
  } catch (e) {
    toastError(e)
  }
}

/** Parses "user@host:port" for quick connect. */
export function parseQuick(s: string): { user: string; host: string; port: number } | null {
  const m = s.trim().match(/^(?:([^@\s]+)@)?(\[[^\]]+\]|[^:\s]+)(?::(\d{1,5}))?$/)
  if (!m) return null
  return { user: m[1] ?? "root", host: m[2].replace(/^\[|\]$/g, ""), port: m[3] ? Number(m[3]) : 22 }
}
