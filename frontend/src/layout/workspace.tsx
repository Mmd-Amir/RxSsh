import * as React from "react"
import { ActivityIcon, CableIcon, CogIcon, FileTextIcon, FolderTreeIcon, HardDriveIcon, ImageIcon, PlusIcon, SquareTerminalIcon, XIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { cn } from "@/lib/utils"
import { serverLed, useApp, type Tab } from "@/store/app"
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger } from "@/components/ui/menu"
import { Led, Tip } from "@/components/ui/misc"
import { confirmEx } from "@/components/confirm"
import { DotBoard } from "@/components/dot-board"
import { Button } from "@/components/ui/button"
import { SessionView } from "@/features/terminal/session-view"
import { FileManager } from "@/features/files/file-manager"
import { EditorTab, ImageTab, isTabDirty, saveTab } from "@/features/editor/editor-tab"
import { MonitorPanel } from "@/features/monitor/monitor-panel"
import { ServicesPanel } from "@/features/services/services-panel"
import { TunnelsPanel } from "@/features/tunnels/tunnels-panel"
import { LocalFiles } from "@/features/local/local-files"
import { openSession } from "@/features/servers/actions"

const ICONS = {
  session: SquareTerminalIcon,
  files: FolderTreeIcon,
  editor: FileTextIcon,
  image: ImageIcon,
  monitor: ActivityIcon,
  services: CogIcon,
  tunnels: CableIcon,
  local: HardDriveIcon,
  welcome: SquareTerminalIcon,
}

/** Closes a tab, asking about unsaved editor changes first. */
export async function closeTabSafely(id: string) {
  const st = useApp.getState()
  const tab = st.tabs.find((t) => t.id === id)
  if (!tab) return
  if (isTabDirty(id)) {
    const i18n = (await import("@/i18n")).default
    const r = await confirmEx({
      title: i18n.t("editor.closeUnsavedTitle"),
      description: i18n.t("editor.closeUnsavedBody", { name: tab.title }),
      choices: [
        { value: "discard", label: i18n.t("editor.discard"), variant: "danger" },
        { value: "save", label: i18n.t("common.save"), variant: "primary" },
      ],
    })
    if (!r.ok) return
    if (r.choice === "save" && !(await saveTab(id))) return
  }
  st.closeTab(id)
}

function TabButton({ tab, index, active }: { tab: Tab; index: number; active: boolean }) {
  const { t } = useTranslation()
  const activate = useApp((s) => s.activate)
  const moveTab = useApp((s) => s.moveTab)
  const tabs = useApp((s) => s.tabs)
  const conn = useApp((s) => s.conn[tab.serverId])
  const Icon = ICONS[tab.kind]
  const led = tab.serverId ? serverLed(conn) : "idle"
  const [over, setOver] = React.useState(false)
  const kindLabel = tab.kind === "session" ? "" : tab.kind === "editor" || tab.kind === "image" ? "" : ` · ${t(`nav.${tab.kind}`)}`
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          role="tab"
          aria-selected={active}
          draggable
          onDragStart={(e) => e.dataTransfer.setData("application/x-rx-tab", String(index))}
          onDragOver={(e) => {
            if (!e.dataTransfer.types.includes("application/x-rx-tab")) return
            e.preventDefault()
            setOver(true)
          }}
          onDragLeave={() => setOver(false)}
          onDrop={(e) => {
            setOver(false)
            const from = Number(e.dataTransfer.getData("application/x-rx-tab"))
            if (Number.isFinite(from) && from !== index) moveTab(from, index)
          }}
          onMouseDown={(e) => {
            if (e.button === 1) {
              e.preventDefault()
              void closeTabSafely(tab.id)
            } else if (e.button === 0) activate(tab.id)
          }}
          className={cn(
            "no-drag group relative flex h-full max-w-56 min-w-28 shrink-0 cursor-default items-center gap-2 border-e border-line px-3 text-[0.8125rem] transition-colors",
            active ? "bg-panel text-ink" : "text-ink-3 hover:bg-panel-2 hover:text-ink",
            over && "bg-panel-3",
          )}
          title={tab.path ?? tab.title}
        >
          {active && <span className="absolute inset-x-0 top-0 h-px bg-ink" />}
          <Icon className="size-3.5 shrink-0" />
          <span className="truncate">
            {tab.title}
            {kindLabel}
          </span>
          {tab.serverId > 0 && tab.kind === "session" && <Led state={led === "online" ? "online" : led === "connecting" ? "connecting" : led === "lost" ? "lost" : led === "error" ? "error" : "idle"} />}
          {tab.dirty && <span className="size-1.5 shrink-0 rounded-full bg-ink-2" aria-label={t("editor.unsaved")} />}
          <button
            type="button"
            aria-label={t("common.close")}
            onMouseDown={(e) => e.stopPropagation()}
            onClick={() => void closeTabSafely(tab.id)}
            className={cn("ms-auto inline-flex size-5 shrink-0 items-center justify-center rounded-full text-ink-4 hover:bg-panel-3 hover:text-ink", !active && "opacity-0 group-hover:opacity-100")}
          >
            <XIcon className="size-3" />
          </button>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        {tab.kind === "session" && (
          <ContextMenuItem onSelect={() => openSession(tab.serverId, { newTab: true })}>
            <PlusIcon /> {t("tabs.duplicate")}
          </ContextMenuItem>
        )}
        <ContextMenuItem onSelect={() => void closeTabSafely(tab.id)}>{t("tabs.close")}</ContextMenuItem>
        <ContextMenuItem onSelect={() => tabs.filter((x) => x.id !== tab.id).forEach((x) => void closeTabSafely(x.id))}>{t("tabs.closeOthers")}</ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem onSelect={() => tabs.forEach((x) => void closeTabSafely(x.id))}>{t("tabs.closeAll")}</ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  )
}

export function TabStrip() {
  const { t } = useTranslation()
  const tabs = useApp((s) => s.tabs)
  const active = useApp((s) => s.activeTab)
  const focus = useApp((s) => s.layout.focusMode)
  const ref = React.useRef<HTMLDivElement>(null)
  if (focus || tabs.length === 0) return null
  return (
    <div className="flex h-9 shrink-0 items-stretch border-b border-line bg-ground">
      <div
        ref={ref}
        role="tablist"
        className="flex min-w-0 flex-1 items-stretch overflow-x-auto [scrollbar-width:none]"
        onWheel={(e) => {
          if (ref.current) ref.current.scrollLeft += e.deltaY
        }}
      >
        {tabs.map((tab, i) => (
          <TabButton key={tab.id} tab={tab} index={i} active={tab.id === active} />
        ))}
      </div>
      <Tip content={t("tabs.new")}>
        <Button size="icon-sm" variant="ghost" className="m-1 shrink-0" onClick={() => useApp.getState().setLayout({ sidebarOpen: true })}>
          <PlusIcon />
        </Button>
      </Tip>
    </div>
  )
}

export function TabContent() {
  const tabs = useApp((s) => s.tabs)
  const active = useApp((s) => s.activeTab)
  if (tabs.length === 0) return <Welcome />
  return (
    <div className="relative min-h-0 flex-1">
      {tabs.map((tab) => {
        const visible = tab.id === active
        let el: React.ReactNode = null
        switch (tab.kind) {
          case "session":
            el = <SessionView tab={tab} visible={visible} />
            break
          case "files":
            el = <FileManager serverId={tab.serverId} />
            break
          case "editor":
            el = <EditorTab tab={tab} visible={visible} />
            break
          case "image":
            el = <ImageTab tab={tab} />
            break
          case "monitor":
            el = <MonitorPanel tab={tab} />
            break
          case "services":
            el = <ServicesPanel tab={tab} />
            break
          case "tunnels":
            el = <TunnelsPanel />
            break
          case "local":
            el = <LocalFiles />
            break
        }
        // Inactive tabs stay mounted (terminals keep running) but hidden.
        return (
          <div key={tab.id} className="absolute inset-0 flex flex-col" style={{ visibility: visible ? "visible" : "hidden", zIndex: visible ? 1 : 0 }} aria-hidden={!visible}>
            {el}
          </div>
        )
      })}
    </div>
  )
}

function Welcome() {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const recent = [...servers].filter((s) => s.lastConnectedAt).sort((a, b) => b.lastConnectedAt - a.lastConnectedAt).slice(0, 6)
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-auto bg-ground px-[clamp(16px,4vw,48px)] py-6">
      <figure className="m-0 overflow-hidden rounded-[14px] border border-line bg-panel">
        <DotBoard text="RX SSH" className="block h-[clamp(150px,22vh,240px)] w-full cursor-crosshair" />
        <figcaption className="flex items-center justify-between gap-4 border-t border-line bg-panel-2 px-6 py-3 text-[0.8125rem] text-ink-2">
          <span className="inline-flex items-center gap-2">
            <Led state={servers.length ? "online" : "idle"} />
            {servers.length ? t("welcome.ready", { n: servers.length }) : t("welcome.noServers")}
          </span>
          <span className="hidden text-ink-3 md:inline">{t("welcome.hint")}</span>
        </figcaption>
      </figure>
      <div className="mt-8 grid gap-8 lg:grid-cols-[2fr_1fr]">
        <div>
          <h1 className="m-0 text-2xl leading-snug font-semibold">{t("welcome.title")}</h1>
          <p className="mt-2 max-w-[60ch] text-[0.95rem] leading-relaxed text-ink-2">{t("welcome.lead")}</p>
        </div>
        <div className="grid content-start gap-2">
          <p className="text-xs text-ink-3">{t("welcome.recent")}</p>
          {recent.length === 0 ? (
            <p className="text-[0.8125rem] text-ink-3">{t("welcome.noRecent")}</p>
          ) : (
            <ul className="divide-y divide-line overflow-hidden rounded-[14px] border border-line bg-panel">
              {recent.map((s) => (
                <li key={s.id}>
                  <button type="button" onClick={() => openSession(s.id)} className="flex w-full items-center gap-3 px-4 py-2.5 text-start text-[0.8125rem] hover:bg-panel-2">
                    <SquareTerminalIcon className="size-4 text-ink-3" />
                    <span className="flex-1 truncate">{s.name}</span>
                    <bdi dir="ltr" className="font-mono text-[11px] text-ink-3">
                      {s.host}
                    </bdi>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  )
}
