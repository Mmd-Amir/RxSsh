import * as React from "react"
import {
  ActivityIcon,
  ChevronDownIcon,
  ClockIcon,
  CopyIcon,
  EditIcon,
  FolderIcon,
  FolderPlusIcon,
  FolderTreeIcon,
  HistoryIcon,
  KeyRoundIcon,
  MoreHorizontalIcon,
  PlugZapIcon,
  PlusIcon,
  RadarIcon,
  ArrowRightLeftIcon,
  SearchIcon,
  CogIcon,
  SquareTerminalIcon,
  StarIcon,
  Trash2Icon,
  ZapIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { ServersAPI } from "@/lib/api"
import { ms } from "@/lib/format"
import type { Group, Server } from "@/lib/types"
import { cn } from "@/lib/utils"
import { rt } from "@/lib/wails"
import { serverLed, useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/field"
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/menu"
import { EmptyState, Led, Ltr, Tip } from "@/components/ui/misc"
import { confirm, promptText } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { openFiles, openSession, openTool, parseQuick, reloadServers } from "@/features/servers/actions"
import { quickInput } from "@/features/servers/quick"
import { ServerForm } from "@/features/servers/server-form"
import { ServerGlyph } from "@/features/servers/server-icons"
import { HistoryDialog, ImportExportDialog, KnownHostsDialog } from "@/features/servers/manage"

type View = "all" | "favorites" | "recent"

export function Sidebar() {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const groups = useApp((s) => s.groups)
  const conn = useApp((s) => s.conn)
  const setProbe = useApp((s) => s.setProbe)
  const [q, setQ] = React.useState("")
  const [view, setView] = React.useState<View>("all")
  const [form, setForm] = React.useState<Server | null | "new">(null)
  const [dialog, setDialog] = React.useState<null | "known" | "io" | "history">(null)
  const [collapsed, setCollapsed] = React.useState<Set<number>>(() => new Set(groups.filter((g) => g.collapsed).map((g) => g.id)))
  const [checking, setChecking] = React.useState(false)

  const filtered = React.useMemo(() => {
    const s = q.trim().toLowerCase()
    let list = servers.filter((x) => !s || x.name.toLowerCase().includes(s) || x.host.toLowerCase().includes(s) || x.username.toLowerCase().includes(s) || x.notes.toLowerCase().includes(s))
    if (view === "favorites") list = list.filter((x) => x.favorite)
    if (view === "recent") list = [...list].filter((x) => x.lastConnectedAt > 0).sort((a, b) => b.lastConnectedAt - a.lastConnectedAt).slice(0, 20)
    return list
  }, [servers, q, view])

  const checkAll = async () => {
    setChecking(true)
    try {
      const res = await ServersAPI.check(servers.map((s) => s.id))
      res.forEach((r) => setProbe(r.id, { online: r.online, ms: r.ms }))
    } catch (e) {
      toastError(e)
    } finally {
      setChecking(false)
    }
  }

  const quickConnect = async () => {
    const value = q.trim()
    const p = parseQuick(value)
    if (!p) return
    const existing = servers.find((s) => s.host === p.host && s.port === p.port && s.username === p.user)
    if (existing) return openSession(existing.id)
    try {
      const saved = await ServersAPI.save(quickInput(p))
      useApp.getState().upsertServer(saved)
      setQ("")
      openSession(saved.id)
    } catch (e) {
      toastError(e)
    }
  }

  const newGroup = async () => {
    const name = await promptText({ title: t("sidebar.newGroup"), label: t("sidebar.groupName") })
    if (!name) return
    try {
      await ServersAPI.saveGroup({ id: 0, name, color: "", sort: groups.length, collapsed: false })
      await reloadServers()
    } catch (e) {
      toastError(e)
    }
  }

  const toggleGroup = (g: Group) => {
    const next = new Set(collapsed)
    if (next.has(g.id)) next.delete(g.id)
    else next.add(g.id)
    setCollapsed(next)
    void ServersAPI.saveGroup({ ...g, collapsed: next.has(g.id) }).catch(() => {})
  }

  const grouped = view === "all" && !q
  const ungrouped = filtered.filter((s) => !s.groupId || !groups.some((g) => g.id === s.groupId))

  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <div className="grid gap-2 border-b border-line p-2.5">
        <div className="flex items-center gap-1.5">
          <div className="relative flex-1">
            <SearchIcon className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink-4" />
            <Input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  if (filtered.length === 1) openSession(filtered[0].id)
                  else if (parseQuick(q) && /[@.:]/.test(q)) void quickConnect()
                }
                if (e.key === "Escape") setQ("")
              }}
              placeholder={t("sidebar.searchOrQuick")}
              className="h-8 ps-8 text-[0.8125rem]"
            />
          </div>
          <Tip content={t("sidebar.newServer")}>
            <Button size="icon" variant="primary" onClick={() => setForm("new")}>
              <PlusIcon />
            </Button>
          </Tip>
        </div>
        {q && parseQuick(q) && /[@.:]/.test(q) && (
          <button type="button" onClick={() => void quickConnect()} className="flex items-center gap-2 rounded-[10px] border border-line-2 px-2.5 py-1.5 text-start text-xs text-ink-2 hover:bg-panel-2">
            <ZapIcon className="size-3.5" />
            {t("sidebar.quickConnect")} <Ltr mono className="text-ink">{q}</Ltr>
          </button>
        )}
        <div className="flex items-center gap-1">
          {(["all", "favorites", "recent"] as const).map((v) => (
            <button key={v} type="button" onClick={() => setView(v)} className={cn("inline-flex h-6 items-center gap-1 rounded-full px-2.5 text-xs", view === v ? "bg-accent-fill text-accent-ink" : "text-ink-3 hover:bg-panel-2 hover:text-ink")}>
              {v === "favorites" && <StarIcon className="size-3" />}
              {v === "recent" && <ClockIcon className="size-3" />}
              {t(`sidebar.view.${v}`)}
            </button>
          ))}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button size="icon-xs" variant="ghost" className="ms-auto" aria-label={t("common.more")}>
                <MoreHorizontalIcon />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => void newGroup()}>
                <FolderPlusIcon /> {t("sidebar.newGroup")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => void checkAll()} disabled={checking}>
                <RadarIcon /> {t("sidebar.checkAll")}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={() => setDialog("io")}>
                <ArrowRightLeftIcon /> {t("sidebar.importExport")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setDialog("known")}>
                <KeyRoundIcon /> {t("sidebar.knownHosts")}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setDialog("history")}>
                <HistoryIcon /> {t("sidebar.history")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-1.5">
        {servers.length === 0 ? (
          <EmptyState
            title={t("sidebar.emptyTitle")}
            description={t("sidebar.emptyBody")}
            action={
              <Button variant="primary" onClick={() => setForm("new")}>
                <PlusIcon /> {t("sidebar.newServer")}
              </Button>
            }
          />
        ) : filtered.length === 0 ? (
          <p className="px-3 py-6 text-center text-xs text-ink-3">{t("sidebar.noMatch")}</p>
        ) : grouped ? (
          <>
            {groups.map((g) => {
              const members = filtered.filter((s) => s.groupId === g.id)
              const open = !collapsed.has(g.id)
              return (
                <div key={g.id} className="mb-1">
                  <GroupHeader g={g} count={members.length} open={open} onToggle={() => toggleGroup(g)} />
                  {open && members.map((s) => <ServerRow key={s.id} s={s} state={conn[s.id]} onEdit={() => setForm(s)} />)}
                </div>
              )
            })}
            {ungrouped.map((s) => (
              <ServerRow key={s.id} s={s} state={conn[s.id]} onEdit={() => setForm(s)} />
            ))}
          </>
        ) : (
          filtered.map((s) => <ServerRow key={s.id} s={s} state={conn[s.id]} onEdit={() => setForm(s)} />)
        )}
      </div>

      {form && (
        <ServerForm
          server={form === "new" ? null : form}
          onClose={(saved) => {
            setForm(null)
            if (saved && form === "new") toast({ kind: "success", title: t("sidebar.saved", { name: saved.name }) })
          }}
        />
      )}
      {dialog === "known" && <KnownHostsDialog onClose={() => setDialog(null)} />}
      {dialog === "io" && <ImportExportDialog onClose={() => setDialog(null)} />}
      {dialog === "history" && <HistoryDialog onClose={() => setDialog(null)} />}
    </div>
  )
}

function GroupHeader({ g, count, open, onToggle }: { g: Group; count: number; open: boolean; onToggle(): void }) {
  const { t } = useTranslation()
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <button type="button" onClick={onToggle} className="flex h-7 w-full items-center gap-1.5 rounded-[8px] px-2 text-xs text-ink-3 hover:bg-panel-2 hover:text-ink">
          <ChevronDownIcon className={cn("size-3.5 transition-transform", !open && "-rotate-90 rtl:rotate-90")} />
          <FolderIcon className="size-3.5" />
          <span className="truncate font-medium">{g.name}</span>
          <span className="ms-auto num">{count}</span>
        </button>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem
          onSelect={async () => {
            const name = await promptText({ title: t("sidebar.renameGroup"), initial: g.name })
            if (!name) return
            await ServersAPI.saveGroup({ ...g, name }).catch(toastError)
            void reloadServers()
          }}
        >
          <EditIcon /> {t("common.rename")}
        </ContextMenuItem>
        <ContextMenuItem
          variant="danger"
          onSelect={async () => {
            if (await confirm({ title: t("sidebar.deleteGroup"), description: t("sidebar.deleteGroupBody", { name: g.name }), danger: true, confirmLabel: t("common.delete") })) {
              await ServersAPI.deleteGroup(g.id).catch(toastError)
              void reloadServers()
            }
          }}
        >
          <Trash2Icon /> {t("common.delete")}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  )
}

function ServerRow({ s, state, onEdit }: { s: Server; state: ReturnType<typeof useApp.getState>["conn"][number] | undefined; onEdit(): void }) {
  const { t } = useTranslation()
  const groups = useApp((x) => x.groups)
  const led = serverLed(state)
  const probe = state?.probe
  const ledState = led !== "idle" ? led : probe ? (probe.online ? "warn" : "error") : "idle"
  const remove = async () => {
    if (!(await confirm({ title: t("sidebar.deleteServer"), description: t("sidebar.deleteServerBody", { name: s.name }), danger: true, confirmLabel: t("common.delete") }))) return
    try {
      await ServersAPI.remove(s.id)
      useApp.getState().removeServer(s.id)
      const tabs = useApp.getState().tabs.filter((x) => x.serverId === s.id)
      tabs.forEach((x) => useApp.getState().closeTab(x.id))
    } catch (e) {
      toastError(e)
    }
  }
  return (
    <ContextMenu>
      <ContextMenuTrigger asChild>
        <div
          role="button"
          tabIndex={0}
          onDoubleClick={() => openSession(s.id)}
          onKeyDown={(e) => e.key === "Enter" && openSession(s.id)}
          className="group flex h-10 cursor-default items-center gap-2.5 rounded-[10px] px-2 hover:bg-panel-2 focus-visible:bg-panel-2"
          title={s.notes || undefined}
        >
          <span className="relative">
            <ServerGlyph icon={s.icon} className="size-4 text-ink-3" color={s.color || undefined} />
          </span>
          <div className="grid min-w-0 flex-1 leading-tight">
            <span className="flex items-center gap-1.5 truncate text-[0.8125rem]">
              <span className="truncate">{s.name}</span>
              {s.favorite && <StarIcon className="size-3 shrink-0 fill-current text-ink-3" />}
            </span>
            <Ltr mono className="truncate text-[11px] text-ink-4">
              {s.username ? `${s.username}@` : ""}
              {s.host}
              {s.port !== 22 ? `:${s.port}` : ""}
            </Ltr>
          </div>
          <span className="flex shrink-0 items-center gap-1.5">
            {(state?.rttMs || probe?.ms) ? <span className="text-[10px] text-ink-4 num">{ms(state?.rttMs || probe?.ms || 0)}</span> : null}
            <Led state={ledState} label={t(`led.${ledState}`)} />
          </span>
          <Button size="icon-xs" variant="ghost" className="hidden group-hover:inline-flex" onClick={() => openSession(s.id)} aria-label={t("sidebar.connect")}>
            <SquareTerminalIcon />
          </Button>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem onSelect={() => openSession(s.id)}>
          <SquareTerminalIcon /> {t("sidebar.connect")}
        </ContextMenuItem>
        <ContextMenuItem onSelect={() => openSession(s.id, { newTab: true })}>
          <PlusIcon /> {t("sidebar.newTerminalTab")}
        </ContextMenuItem>
        <ContextMenuItem onSelect={() => openFiles(s.id)}>
          <FolderTreeIcon /> {t("sidebar.openFiles")}
        </ContextMenuItem>
        <ContextMenuItem onSelect={() => openTool("monitor", s.id)}>
          <ActivityIcon /> {t("nav.monitor")}
        </ContextMenuItem>
        <ContextMenuItem onSelect={() => openTool("services", s.id)}>
          <CogIcon /> {t("nav.services")}
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem onSelect={onEdit}>
          <EditIcon /> {t("common.edit")}
        </ContextMenuItem>
        <ContextMenuItem
          onSelect={() =>
            void ServersAPI.duplicate(s.id, ` (${t("common.copySuffix")})`)
              .then((d) => useApp.getState().upsertServer(d))
              .catch(toastError)
          }
        >
          <CopyIcon /> {t("common.duplicate")}
        </ContextMenuItem>
        <ContextMenuItem
          onSelect={() =>
            void ServersAPI.setFavorite(s.id, !s.favorite)
              .then(() => useApp.getState().upsertServer({ ...s, favorite: !s.favorite }))
              .catch(toastError)
          }
        >
          <StarIcon /> {s.favorite ? t("sidebar.unfavorite") : t("sidebar.favorite")}
        </ContextMenuItem>
        {groups.length > 0 && (
          <ContextMenuSub>
            <ContextMenuSubTrigger>
              <FolderIcon /> {t("sidebar.moveToGroup")}
            </ContextMenuSubTrigger>
            <ContextMenuSubContent>
              <ContextMenuItem onSelect={() => void ServersAPI.move(s.id, 0, s.sort).then(reloadServers)}>{t("server.noGroup")}</ContextMenuItem>
              {groups.map((g) => (
                <ContextMenuItem key={g.id} onSelect={() => void ServersAPI.move(s.id, g.id, s.sort).then(reloadServers)}>
                  {g.name}
                </ContextMenuItem>
              ))}
            </ContextMenuSubContent>
          </ContextMenuSub>
        )}
        <ContextMenuItem onSelect={() => void rt.clipboardSet(`${s.username ? s.username + "@" : ""}${s.host}${s.port !== 22 ? ":" + s.port : ""}`)}>
          <CopyIcon /> {t("sidebar.copyAddress")}
        </ContextMenuItem>
        <ContextMenuItem onSelect={() => void ServersAPI.disconnect(s.id)}>
          <PlugZapIcon /> {t("session.disconnect")}
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem variant="danger" onSelect={() => void remove()}>
          <Trash2Icon /> {t("common.delete")}
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenu>
  )
}
