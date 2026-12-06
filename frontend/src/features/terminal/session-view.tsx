import * as React from "react"
import {
  ActivityIcon,
  CogIcon,
  FolderTreeIcon,
  Maximize2Icon,
  Minimize2Icon,
  PanelBottomIcon,
  PanelLeftIcon,
  PanelRightIcon,
  PlugZapIcon,
  SplitIcon,
  SquareSplitVerticalIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { ServersAPI } from "@/lib/api"
import { ms } from "@/lib/format"
import { cn } from "@/lib/utils"
import { newTermPane, serverLed, useApp, type PaneNode, type Tab } from "@/store/app"
import { Button } from "@/components/ui/button"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/menu"
import { Led, Ltr, Tip } from "@/components/ui/misc"
import { confirm } from "@/components/confirm"
import { FileManager } from "@/features/files/file-manager"
import { PaneGrid } from "./pane-grid"
import { TerminalView } from "./terminal-view"

const MAX_PANES = 8

function countPanes(n: PaneNode): number {
  return n.kind === "term" ? 1 : countPanes(n.a) + countPanes(n.b)
}

function firstPane(n: PaneNode): string {
  return n.kind === "term" ? n.id : firstPane(n.a)
}

function replaceNode(n: PaneNode, id: string, f: (n: PaneNode) => PaneNode | null): PaneNode | null {
  if (n.id === id) return f(n)
  if (n.kind === "split") {
    const a = replaceNode(n.a, id, f)
    const b = replaceNode(n.b, id, f)
    if (!a) return b
    if (!b) return a
    return { ...n, a, b }
  }
  return n
}

export function SessionView({ tab, visible }: { tab: Tab; visible: boolean }) {
  const { t } = useTranslation()
  const updateTab = useApp((s) => s.updateTab)
  const closeTab = useApp((s) => s.closeTab)
  const openTab = useApp((s) => s.openTab)
  const setLayout = useApp((s) => s.setLayout)
  const focusMode = useApp((s) => s.layout.focusMode)
  const server = useApp((s) => s.servers.find((x) => x.id === tab.serverId))
  const conn = useApp((s) => s.conn[tab.serverId])
  const persist = server?.persistSession || useApp.getState().settings?.terminal.persistSession || ""
  const fallback = React.useRef<PaneNode | null>(null)
  if (!tab.layout && !fallback.current) fallback.current = newTermPane()
  const layout = tab.layout ?? (fallback.current as PaneNode)
  const active = tab.activePane ?? firstPane(layout)
  const dock = tab.filesDock ?? "none"

  const setTree = (tree: PaneNode | null, activePane?: string) => {
    if (!tree) {
      closeTab(tab.id)
      return
    }
    updateTab(tab.id, { layout: tree, activePane: activePane ?? active })
  }

  const split = (paneId: string, dir: "row" | "col", cwd?: string) => {
    if (countPanes(layout) >= MAX_PANES) return
    const fresh = newTermPane(cwd)
    setTree(
      replaceNode(layout, paneId, (n) => ({ kind: "split", id: `s${fresh.id}`, dir, ratio: 0.5, a: n, b: fresh })),
      fresh.id,
    )
  }

  const closePane = (paneId: string) => {
    const next = replaceNode(layout, paneId, () => null)
    setTree(next, next ? firstPane(next) : undefined)
  }

  const setRatio = (splitId: string, ratio: number) => {
    setTree(replaceNode(layout, splitId, (n) => (n.kind === "split" ? { ...n, ratio } : n)))
  }

  const openInTerminal = (path: string) => split(active, "row", path)

  const renderPane = (n: Extract<PaneNode, { kind: "term" }>) => (
    <div className={cn("relative h-full w-full", countPanes(layout) > 1 && n.id === active && "outline outline-1 -outline-offset-1 outline-line-2")}>
      <TerminalView
        termId={n.termId}
        serverId={tab.serverId}
        cwd={n.cwd || server?.startupDir || undefined}
        persist={persist}
        visible={visible}
        focused={n.id === active}
        canClose={countPanes(layout) > 1}
        onFocus={() => n.id !== active && updateTab(tab.id, { activePane: n.id })}
        onSplit={(dir) => split(n.id, dir)}
        onClose={() => closePane(n.id)}
        onOpenFiles={() => updateTab(tab.id, { filesDock: dock === "none" ? "end" : dock })}
      />
    </div>
  )

  const files = dock !== "none" && (
    <FileManager serverId={tab.serverId} embedded onOpenInTerminal={openInTerminal} onClose={() => updateTab(tab.id, { filesDock: "none" })} />
  )

  const led = serverLed(conn)
  const disconnect = async () => {
    const ok = await confirm({ title: t("session.disconnectTitle"), description: t("session.disconnectBody", { name: server?.name ?? "" }), confirmLabel: t("session.disconnect"), danger: true })
    if (!ok) return
    await ServersAPI.disconnect(tab.serverId)
    closeTab(tab.id)
  }

  // The terminal area keeps the same position in the React tree whether or
  // not the file manager is docked (CSS order places the dock), so docking
  // never remounts a live terminal.
  const ratio = tab.filesSize ?? 0.62
  const bodyRef = React.useRef<HTMLDivElement>(null)
  const startDockDrag = (e: React.PointerEvent) => {
    e.preventDefault()
    const el = bodyRef.current
    if (!el) return
    const rtl = getComputedStyle(el).direction === "rtl"
    const move = (ev: PointerEvent) => {
      const r = el.getBoundingClientRect()
      let termShare: number
      if (dock === "bottom") termShare = (ev.clientY - r.top) / r.height
      else {
        const fromStart = rtl ? r.right - ev.clientX : ev.clientX - r.left
        termShare = dock === "start" ? 1 - fromStart / r.width : fromStart / r.width
      }
      updateTab(tab.id, { filesSize: Math.max(0.2, Math.min(0.85, termShare)) })
    }
    const up = () => {
      window.removeEventListener("pointermove", move)
      window.removeEventListener("pointerup", up)
    }
    window.addEventListener("pointermove", move)
    window.addEventListener("pointerup", up)
  }
  const body = (
    <div ref={bodyRef} className={cn("flex min-h-0 min-w-0 flex-1", dock === "bottom" ? "flex-col" : "flex-row")}>
      <div className="relative min-h-0 min-w-0 bg-[#0b0b0b]" style={{ flex: files ? `0 0 ${(ratio * 100).toFixed(3)}%` : "1 1 auto", order: dock === "start" ? 2 : 0 }}>
        <PaneGrid tree={layout} renderPane={renderPane} onRatio={setRatio} />
      </div>
      {files && (
        <div
          role="separator"
          onPointerDown={startDockDrag}
          style={{ order: 1 }}
          className={cn("relative z-10 shrink-0 bg-line transition-colors hover:bg-ink-4", dock === "bottom" ? "h-px cursor-row-resize" : "w-px cursor-col-resize")}
        >
          <span className={cn("absolute", dock === "bottom" ? "inset-x-0 -inset-y-1.5" : "inset-y-0 -inset-x-1.5")} />
        </div>
      )}
      {files && (
        <div className="relative min-h-0 min-w-0 flex-1" style={{ order: dock === "start" ? 0 : 2 }}>
          {files}
        </div>
      )}
    </div>
  )

  return (
    <div className="flex h-full min-h-0 flex-col">
      {!focusMode && (
        <div className="flex h-9 shrink-0 items-center gap-2 border-b border-line bg-panel px-3">
          <Led state={led === "online" ? "online" : led === "connecting" ? "connecting" : led === "lost" ? "lost" : led === "error" ? "error" : "idle"} />
          <span className="truncate text-[0.8125rem] font-medium">{server?.name}</span>
          {server && (
            <Ltr mono className="truncate text-xs text-ink-3">
              {server.username ? `${server.username}@` : ""}
              {server.host}:{server.port}
            </Ltr>
          )}
          {conn?.rttMs ? <span className="text-xs text-ink-3 num">{ms(conn.rttMs)}</span> : null}
          <div className="ms-auto flex items-center gap-0.5">
            <Tip content={t("terminal.splitVertical")}>
              <Button size="icon-sm" variant="ghost" onClick={() => split(active, "row")} disabled={countPanes(layout) >= MAX_PANES}>
                <SplitIcon />
              </Button>
            </Tip>
            <Tip content={t("terminal.splitHorizontal")}>
              <Button size="icon-sm" variant="ghost" onClick={() => split(active, "col")} disabled={countPanes(layout) >= MAX_PANES}>
                <SquareSplitVerticalIcon />
              </Button>
            </Tip>
            <DropdownMenu>
              <Tip content={t("session.filesPanel")}>
                <DropdownMenuTrigger asChild>
                  <Button size="icon-sm" variant={dock === "none" ? "ghost" : "default"}>
                    <FolderTreeIcon />
                  </Button>
                </DropdownMenuTrigger>
              </Tip>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => updateTab(tab.id, { filesDock: "end" })}>
                  <PanelLeftIcon className="mirror-rtl" /> {t("session.dockEnd")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => updateTab(tab.id, { filesDock: "start" })}>
                  <PanelRightIcon className="mirror-rtl" /> {t("session.dockStart")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => updateTab(tab.id, { filesDock: "bottom" })}>
                  <PanelBottomIcon /> {t("session.dockBottom")}
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => openTab({ kind: "files", serverId: tab.serverId, title: server?.name ?? "" })}>
                  <FolderTreeIcon /> {t("session.filesTab")}
                </DropdownMenuItem>
                {dock !== "none" && (
                  <DropdownMenuItem onSelect={() => updateTab(tab.id, { filesDock: "none" })}>{t("session.hideFiles")}</DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
            <Tip content={t("nav.monitor")}>
              <Button size="icon-sm" variant="ghost" onClick={() => openTab({ kind: "monitor", serverId: tab.serverId, title: server?.name ?? "" })}>
                <ActivityIcon />
              </Button>
            </Tip>
            <Tip content={t("nav.services")}>
              <Button size="icon-sm" variant="ghost" onClick={() => openTab({ kind: "services", serverId: tab.serverId, title: server?.name ?? "" })}>
                <CogIcon />
              </Button>
            </Tip>
            <Tip content={t("session.focusMode")}>
              <Button size="icon-sm" variant="ghost" onClick={() => setLayout({ focusMode: true })}>
                <Maximize2Icon />
              </Button>
            </Tip>
            <Tip content={t("session.disconnect")}>
              <Button size="icon-sm" variant="ghost" onClick={() => void disconnect()}>
                <PlugZapIcon />
              </Button>
            </Tip>
          </div>
        </div>
      )}
      <div className="relative flex min-h-0 flex-1">{body}</div>
      {focusMode && (
        <Button size="icon-sm" className="absolute end-4 bottom-4 z-30 opacity-60 hover:opacity-100" onClick={() => setLayout({ focusMode: false })} aria-label={t("session.exitFocus")}>
          <Minimize2Icon />
        </Button>
      )}
    </div>
  )
}
