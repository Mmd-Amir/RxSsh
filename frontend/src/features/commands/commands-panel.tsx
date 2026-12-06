import * as React from "react"
import {
  CopyIcon,
  CornerDownLeftIcon,
  DownloadIcon,
  EditIcon,
  MoreHorizontalIcon,
  PinIcon,
  PlayIcon,
  PlusIcon,
  SearchIcon,
  StarIcon,
  TagIcon,
  TerminalSquareIcon,
  Trash2Icon,
  UploadIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI, CommandsAPI } from "@/lib/api"
import { relative } from "@/lib/format"
import type { Command, CommandCategory } from "@/lib/types"
import { cn } from "@/lib/utils"
import { rt } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Field, Input, Select, SwitchRow, Textarea } from "@/components/ui/field"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/menu"
import { Badge, EmptyState, Ltr, Tip } from "@/components/ui/misc"
import { confirm, confirmEx, promptText } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { getTerminal } from "@/features/terminal/terminal-view"
import i18n from "@/i18n"

export function useCommands() {
  const [list, setList] = React.useState<Command[]>([])
  const [cats, setCats] = React.useState<CommandCategory[]>([])
  const reload = React.useCallback(async () => {
    try {
      const [l, c] = await Promise.all([CommandsAPI.list(), CommandsAPI.categories()])
      setList(l)
      setCats(c)
    } catch (e) {
      toastError(e)
    }
  }, [])
  React.useEffect(() => {
    void reload()
  }, [reload])
  return { list, cats, reload }
}

/** Renders variables, confirms destructive commands, then sends to the focused terminal. */
export async function sendCommand(cmd: Command, execute: boolean) {
  const t = i18n.t.bind(i18n)
  const ft = useApp.getState().focusedTerm
  const term = ft ? getTerminal(ft.termId) : undefined
  if (!term || !ft) {
    toast({ kind: "warning", title: t("commands.noTerminal") })
    return
  }
  let values: Record<string, string> = {}
  if (cmd.variables?.length) {
    const v = await askVariables(cmd)
    if (!v) return
    values = v
  }
  const r = await CommandsAPI.render(cmd.body, values)
  const dangerous = r.dangerous ?? []
  const settings = useApp.getState().settings
  const server = useApp.getState().servers.find((s) => s.id === ft.serverId)
  if (execute && ((dangerous.length && (settings?.security.confirmDestructive ?? true)) || cmd.confirm)) {
    const ok = await confirm({
      title: dangerous.length ? t("commands.dangerTitle") : t("commands.confirmTitle"),
      description: (
        <>
          <p>{t("commands.confirmBody", { server: server?.name ?? "" })}</p>
          {dangerous.length > 0 && <p className="text-danger">{dangerous.map((d) => t(`danger.${d}`)).join("، ")}</p>}
        </>
      ),
      detail: r.text,
      danger: dangerous.length > 0,
      confirmLabel: t("commands.run"),
    })
    if (!ok) return
  }
  term.sendText(r.text, execute)
  void CommandsAPI.recordRun(cmd.id, ft.serverId, server?.name ?? "", r.text, execute)
}

function askVariables(cmd: Command): Promise<Record<string, string> | null> {
  return new Promise((resolve) => {
    varRequest = { cmd, resolve }
    varSubs.forEach((s) => s())
  })
}
let varRequest: { cmd: Command; resolve: (v: Record<string, string> | null) => void } | null = null
const varSubs = new Set<() => void>()

export function VariablesHost() {
  const [, force] = React.useReducer((x: number) => x + 1, 0)
  React.useEffect(() => {
    varSubs.add(force)
    return () => {
      varSubs.delete(force)
    }
  }, [])
  const req = varRequest
  const { t } = useTranslation()
  const [vals, setVals] = React.useState<Record<string, string>>({})
  React.useEffect(() => {
    if (req) setVals(Object.fromEntries(req.cmd.variables.map((v) => [v.name, v.default])))
  }, [req])
  if (!req) return null
  const done = (v: Record<string, string> | null) => {
    varRequest = null
    req.resolve(v)
    force()
  }
  return (
    <Dialog open onOpenChange={(o) => !o && done(null)}>
      <DialogContent size="sm">
        <DialogHeader title={t("commands.variablesTitle")} description={req.cmd.name} />
        <DialogBody>
          <form
            className="grid gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              done(vals)
            }}
          >
            {req.cmd.variables.map((v, i) => (
              <Field key={v.name} label={<Ltr mono>{v.name}</Ltr>}>
                <Input ltr autoFocus={i === 0} value={vals[v.name] ?? ""} onChange={(e) => setVals((s) => ({ ...s, [v.name]: e.target.value }))} />
              </Field>
            ))}
            <button type="submit" className="hidden" />
          </form>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => done(null)}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={() => done(vals)}>
            {t("common.continue")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function CommandsPanel() {
  const { t } = useTranslation()
  const { list, cats, reload } = useCommands()
  const [q, setQ] = React.useState("")
  const [cat, setCat] = React.useState<number | "fav" | "all">("all")
  const [edit, setEdit] = React.useState<Partial<Command> | null>(null)
  const focused = useApp((s) => s.focusedTerm)
  const server = useApp((s) => s.servers.find((x) => x.id === focused?.serverId))

  const filtered = list.filter((c) => {
    if (cat === "fav" && !c.favorite) return false
    if (typeof cat === "number" && c.categoryId !== cat) return false
    const s = q.trim().toLowerCase()
    return !s || c.name.toLowerCase().includes(s) || c.body.toLowerCase().includes(s) || c.description.toLowerCase().includes(s)
  })

  const exportAll = async () => {
    const path = await AppAPI.pickSaveFile(t("commands.export"), "rxssh-commands.json", [{ name: "JSON", pattern: "*.json" }])
    if (!path) return
    try {
      const n = await CommandsAPI.exportTo(path)
      toast({ kind: "success", title: t("commands.exported", { n }) })
    } catch (e) {
      toastError(e)
    }
  }
  const importAll = async () => {
    const path = await AppAPI.pickFile(t("commands.import"), [{ name: "JSON", pattern: "*.json" }])
    if (!path) return
    try {
      const n = await CommandsAPI.importFrom(path)
      toast({ kind: "success", title: t("commands.imported", { n }) })
      void reload()
    } catch (e) {
      toastError(e)
    }
  }
  const newCategory = async () => {
    const name = await promptText({ title: t("commands.newCategory"), label: t("commands.categoryName") })
    if (!name) return
    try {
      await CommandsAPI.saveCategory({ name })
      void reload()
    } catch (e) {
      toastError(e)
    }
  }

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-44 shrink-0 flex-col border-e border-line">
        <div className="min-h-0 flex-1 overflow-auto p-1.5">
          {[
            { id: "all" as const, name: t("commands.all") },
            { id: "fav" as const, name: t("commands.favorites") },
          ].map((c) => (
            <button key={c.id} type="button" onClick={() => setCat(c.id)} className={cn("flex h-7 w-full items-center gap-2 rounded-[8px] px-2 text-[0.8125rem] text-ink-2 hover:bg-panel-2", cat === c.id && "bg-panel-3 text-ink")}>
              {c.id === "fav" ? <StarIcon className="size-3.5" /> : <TerminalSquareIcon className="size-3.5" />}
              {c.name}
            </button>
          ))}
          {cats.map((c) => (
            <div key={c.id} className="group flex items-center">
              <button type="button" onClick={() => setCat(c.id)} className={cn("flex h-7 min-w-0 flex-1 items-center gap-2 rounded-[8px] px-2 text-[0.8125rem] text-ink-2 hover:bg-panel-2", cat === c.id && "bg-panel-3 text-ink")}>
                <TagIcon className="size-3.5 shrink-0" />
                <span className="truncate">{c.name}</span>
              </button>
              <button
                type="button"
                className="hidden rounded p-1 text-ink-4 hover:text-danger group-hover:block"
                aria-label={t("common.delete")}
                onClick={async () => {
                  if (await confirm({ title: t("commands.deleteCategory"), description: c.name, danger: true, confirmLabel: t("common.delete") })) {
                    await CommandsAPI.deleteCategory(c.id).catch(toastError)
                    if (cat === c.id) setCat("all")
                    void reload()
                  }
                }}
              >
                <Trash2Icon className="size-3" />
              </button>
            </div>
          ))}
        </div>
        <button type="button" onClick={() => void newCategory()} className="flex h-8 items-center gap-2 border-t border-line px-3 text-xs text-ink-3 hover:text-ink">
          <PlusIcon className="size-3.5" /> {t("commands.newCategory")}
        </button>
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3">
          <div className="relative w-64">
            <SearchIcon className="pointer-events-none absolute start-2 top-1/2 size-3.5 -translate-y-1/2 text-ink-4" />
            <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("commands.search")} className="h-7 ps-7 text-xs" />
          </div>
          <span className="truncate text-xs text-ink-3">{focused ? t("commands.target", { name: server?.name ?? "" }) : t("commands.noTarget")}</span>
          <div className="ms-auto flex items-center gap-1">
            <Tip content={t("commands.import")}>
              <Button size="icon-sm" variant="ghost" onClick={() => void importAll()}>
                <UploadIcon />
              </Button>
            </Tip>
            <Tip content={t("commands.export")}>
              <Button size="icon-sm" variant="ghost" onClick={() => void exportAll()}>
                <DownloadIcon />
              </Button>
            </Tip>
            <Button size="sm" variant="primary" onClick={() => setEdit({ name: "", body: "", description: "", categoryId: typeof cat === "number" ? cat : 0 })}>
              <PlusIcon /> {t("commands.new")}
            </Button>
          </div>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {filtered.length === 0 ? (
            <EmptyState icon={<TerminalSquareIcon />} title={list.length ? t("commands.noMatch") : t("commands.empty")} description={list.length ? undefined : t("commands.emptyHint")} />
          ) : (
            <ul className="divide-y divide-line">
              {filtered.map((c) => (
                <li key={c.id} className="group flex items-start gap-3 px-3 py-2 hover:bg-panel-2">
                  <div className="grid min-w-0 flex-1 gap-0.5">
                    <div className="flex items-center gap-2 text-[0.8125rem]">
                      {c.pinned && <PinIcon className="size-3 text-ink-3" />}
                      {c.favorite && <StarIcon className="size-3 fill-current text-ink-2" />}
                      <span className="truncate font-medium">{c.name}</span>
                      {c.dangerous?.length > 0 && <Badge tone="danger">{t("commands.destructive")}</Badge>}
                      {c.variables?.length > 0 && <Badge>{t("commands.vars", { n: c.variables.length })}</Badge>}
                      {c.lastRunAt > 0 && <span className="text-[11px] text-ink-4">{relative(c.lastRunAt)}</span>}
                    </div>
                    <code dir="ltr" className="truncate text-start font-mono text-xs text-ink-2" title={c.body}>
                      {c.body.split("\n")[0]}
                      {c.body.includes("\n") && " …"}
                    </code>
                    {c.description && <p className="truncate text-xs text-ink-3">{c.description}</p>}
                  </div>
                  <div className="flex shrink-0 items-center gap-0.5 opacity-70 group-hover:opacity-100">
                    <Tip content={t("commands.run")}>
                      <Button size="icon-xs" variant="ghost" onClick={() => void sendCommand(c, true)}>
                        <PlayIcon />
                      </Button>
                    </Tip>
                    <Tip content={t("commands.insert")}>
                      <Button size="icon-xs" variant="ghost" onClick={() => void sendCommand(c, false)}>
                        <CornerDownLeftIcon className="mirror-rtl" />
                      </Button>
                    </Tip>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button size="icon-xs" variant="ghost" aria-label={t("common.more")}>
                          <MoreHorizontalIcon />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setEdit(c)}>
                          <EditIcon /> {t("common.edit")}
                        </DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => void rt.clipboardSet(c.body)}>
                          <CopyIcon /> {t("commands.copy")}
                        </DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => void CommandsAPI.duplicate(c.id, ` (${t("common.copySuffix")})`).then(reload).catch(toastError)}>
                          <CopyIcon /> {t("common.duplicate")}
                        </DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => void CommandsAPI.setFlags(c.id, !c.favorite, c.pinned).then(reload).catch(toastError)}>
                          <StarIcon /> {c.favorite ? t("commands.unfavorite") : t("commands.favorite")}
                        </DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => void CommandsAPI.setFlags(c.id, c.favorite, !c.pinned).then(reload).catch(toastError)}>
                          <PinIcon /> {c.pinned ? t("commands.unpin") : t("commands.pin")}
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          variant="danger"
                          onSelect={async () => {
                            if (await confirm({ title: t("commands.deleteTitle"), description: c.name, danger: true, confirmLabel: t("common.delete") })) {
                              await CommandsAPI.remove(c.id).catch(toastError)
                              void reload()
                            }
                          }}
                        >
                          <Trash2Icon /> {t("common.delete")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
      {edit && <CommandForm initial={edit} cats={cats} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); void reload() }} />}
    </div>
  )
}

function CommandForm({ initial, cats, onClose, onSaved }: { initial: Partial<Command>; cats: CommandCategory[]; onClose(): void; onSaved(): void }) {
  const { t } = useTranslation()
  const [c, setC] = React.useState<Partial<Command>>({ favorite: false, pinned: false, confirm: false, ...initial })
  const [busy, setBusy] = React.useState(false)
  const [danger, setDanger] = React.useState<string[]>([])
  React.useEffect(() => {
    const h = setTimeout(() => {
      CommandsAPI.check(c.body ?? "").then((d) => setDanger(d ?? [])).catch(() => {})
    }, 250)
    return () => clearTimeout(h)
  }, [c.body])
  const save = async () => {
    setBusy(true)
    try {
      await CommandsAPI.save(c)
      onSaved()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="lg">
        <DialogHeader title={c.id ? t("commands.editTitle") : t("commands.newTitle")} description={<>{t("commands.varHelp")} <Ltr mono>{"{{name}}  {{name:default}}"}</Ltr></>} />
        <DialogBody className="grid gap-3">
          <div className="grid grid-cols-[1fr_200px] gap-3">
            <Field label={t("commands.name")}>
              <Input autoFocus value={c.name ?? ""} onChange={(e) => setC({ ...c, name: e.target.value })} />
            </Field>
            <Field label={t("commands.category")}>
              <Select value={c.categoryId ?? 0} onChange={(e) => setC({ ...c, categoryId: Number(e.target.value) })}>
                <option value={0}>{t("commands.noCategory")}</option>
                {cats.map((x) => (
                  <option key={x.id} value={x.id}>
                    {x.name}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field label={t("commands.body")} error={danger.length ? t("commands.dangerDetected", { reasons: danger.map((d) => t(`danger.${d}`)).join("، ") }) : undefined}>
            <Textarea ltr rows={7} value={c.body ?? ""} placeholder="docker logs -f {{container:web}}" onChange={(e) => setC({ ...c, body: e.target.value })} />
          </Field>
          <Field label={t("commands.description")}>
            <Input value={c.description ?? ""} onChange={(e) => setC({ ...c, description: e.target.value })} />
          </Field>
          <div className="grid gap-0 rounded-[10px] border border-line px-3">
            <SwitchRow label={t("commands.favorite")} checked={!!c.favorite} onCheckedChange={(v) => setC({ ...c, favorite: v })} />
            <SwitchRow label={t("commands.pin")} checked={!!c.pinned} onCheckedChange={(v) => setC({ ...c, pinned: v })} />
            <SwitchRow label={t("commands.alwaysConfirm")} help={t("commands.alwaysConfirmHelp")} checked={!!c.confirm} onCheckedChange={(v) => setC({ ...c, confirm: v })} />
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" disabled={busy || !c.name?.trim() || !c.body?.trim()} onClick={() => void save()}>
            {t("common.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function CommandHistoryPanel() {
  const { t } = useTranslation()
  const [runs, setRuns] = React.useState<Awaited<ReturnType<typeof CommandsAPI.runs>>>([])
  const load = React.useCallback(() => {
    CommandsAPI.runs(300).then(setRuns).catch(toastError)
  }, [])
  React.useEffect(load, [load])
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3 text-xs text-ink-3">
        {t("commands.historyHint")}
        <div className="ms-auto">
          <Button
            size="sm"
            variant="ghost"
            onClick={async () => {
              const r = await confirmEx({ title: t("commands.clearHistory"), danger: true, confirmLabel: t("common.clear") })
              if (r.ok) {
                await CommandsAPI.clearRuns().catch(toastError)
                load()
              }
            }}
          >
            <Trash2Icon /> {t("common.clear")}
          </Button>
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-auto">
        {runs.length === 0 ? (
          <EmptyState title={t("commands.noHistory")} />
        ) : (
          <ul className="divide-y divide-line">
            {runs.map((r) => (
              <li key={r.id} className="flex items-center gap-3 px-3 py-1.5 text-[0.8125rem]">
                <span className="w-28 shrink-0 truncate text-xs text-ink-3">{relative(r.at)}</span>
                <span className="w-36 shrink-0 truncate">{r.name}</span>
                <span className="w-32 shrink-0 truncate text-xs text-ink-3">{r.serverName}</span>
                <code dir="ltr" className="min-w-0 flex-1 truncate text-start font-mono text-xs text-ink-2">
                  {r.rendered}
                </code>
                <Badge tone={r.executed ? "solid" : "neutral"}>{r.executed ? t("commands.executed") : t("commands.inserted")}</Badge>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
