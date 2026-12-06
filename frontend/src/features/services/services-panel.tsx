import * as React from "react"
import { PauseIcon, PlayIcon, RefreshCwIcon, RotateCwIcon, ScrollTextIcon, SearchIcon, SquareIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { ServicesAPI } from "@/lib/api"
import { errorCode, errorMessage } from "@/lib/errors"
import { num } from "@/lib/format"
import type { Unit } from "@/lib/types"
import { cn } from "@/lib/utils"
import { on } from "@/lib/wails"
import type { Tab } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Checkbox, Input } from "@/components/ui/field"
import { EmptyState, Led, Ltr, Skeleton } from "@/components/ui/misc"
import { confirm, promptText } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"

function led(u: Unit) {
  if (u.active === "active") return "online" as const
  if (u.active === "failed") return "error" as const
  if (u.active === "activating" || u.active === "deactivating" || u.active === "reloading") return "connecting" as const
  return "idle" as const
}

export function ServicesPanel({ tab }: { tab: Tab }) {
  const { t } = useTranslation()
  const serverId = tab.serverId
  const [units, setUnits] = React.useState<Unit[] | null>(null)
  const [available, setAvailable] = React.useState<boolean | null>(null)
  const [error, setError] = React.useState<unknown>(null)
  const [q, setQ] = React.useState("")
  const [failedOnly, setFailedOnly] = React.useState(false)
  const [selected, setSelected] = React.useState<string>("") // "" = whole journal
  const [busy, setBusy] = React.useState(false)

  const load = React.useCallback(async () => {
    setBusy(true)
    setError(null)
    try {
      const ok = await ServicesAPI.available(serverId)
      setAvailable(ok)
      if (ok) setUnits(await ServicesAPI.list(serverId))
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }, [serverId])
  React.useEffect(() => {
    void load()
  }, [load])

  const act = async (u: Unit, action: string) => {
    const ok = await confirm({
      title: t("services.confirmTitle", { action: t(`services.action.${action}`), unit: u.name }),
      description: t(action === "stop" ? "services.stopWarning" : "services.confirmBody"),
      danger: action === "stop" || action === "disable",
      confirmLabel: t(`services.action.${action}`),
    })
    if (!ok) return
    const runIt = async (sudo: string) => {
      await ServicesAPI.action(serverId, u.name, action, sudo)
      toast({ kind: "success", title: t("services.done", { action: t(`services.action.${action}`), unit: u.name }) })
      void load()
    }
    try {
      await runIt("")
    } catch (e) {
      if (errorCode(e) === "sudo_required") {
        const pw = await promptText({ title: t("services.sudoTitle"), description: t("services.sudoBody"), label: t("secret.password"), password: true, ltr: true })
        if (!pw) return
        try {
          await runIt(pw)
        } catch (e2) {
          toastError(e2)
        }
      } else toastError(e)
    }
  }

  const list = (units ?? []).filter((u) => (!failedOnly || u.active === "failed") && (!q || u.name.toLowerCase().includes(q.toLowerCase()) || u.description.toLowerCase().includes(q.toLowerCase())))
  const failedCount = (units ?? []).filter((u) => u.active === "failed").length

  if (available === false) return <EmptyState title={t("services.noSystemd")} description={t("services.noSystemdHint")} />
  if (error && !units) return <EmptyState title={errorMessage(error)} action={<Button onClick={() => void load()}>{t("common.retry")}</Button>} />

  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3">
        <div className="relative w-64">
          <SearchIcon className="pointer-events-none absolute start-2 top-1/2 size-3.5 -translate-y-1/2 text-ink-4" />
          <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("services.search")} className="h-7 ps-7 text-xs" />
        </div>
        <label className="flex items-center gap-1.5 text-xs text-ink-2">
          <Checkbox checked={failedOnly} onCheckedChange={(v) => setFailedOnly(v === true)} />
          {t("services.failedOnly", { n: num(failedCount) })}
        </label>
        <Button size="sm" variant="ghost" className="ms-auto" onClick={() => setSelected("")}>
          <ScrollTextIcon /> {t("services.journal")}
        </Button>
        <Button size="icon-sm" variant="ghost" onClick={() => void load()} aria-label={t("files.refresh")}>
          <RefreshCwIcon className={cn(busy && "animate-spin")} />
        </Button>
      </div>
      <div className="grid min-h-0 flex-1 grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="min-h-0 overflow-auto border-e border-line">
          {!units ? (
            <div className="grid gap-2.5 p-4">
              {Array.from({ length: 8 }).map((_, i) => (
                <Skeleton key={i} className="h-4" />
              ))}
            </div>
          ) : (
            <ul className="divide-y divide-line">
              {list.map((u) => (
                <li key={u.name} className={cn("group flex cursor-default items-center gap-2.5 px-3 py-1.5 hover:bg-panel-2", selected === u.name && "bg-panel-3")} onClick={() => setSelected(u.name)}>
                  <Led state={led(u)} />
                  <div className="grid min-w-0 flex-1">
                    <Ltr mono className="truncate text-xs text-ink">{u.name}</Ltr>
                    <span className="truncate text-[11px] text-ink-3">
                      <Ltr>{u.active}/{u.sub}</Ltr> · <Ltr>{u.enabled || "—"}</Ltr> · {u.description}
                    </span>
                  </div>
                  <div className="flex shrink-0 gap-0.5 opacity-0 group-hover:opacity-100">
                    <Button size="icon-xs" variant="ghost" title={t("services.action.start")} onClick={(e) => { e.stopPropagation(); void act(u, "start") }}>
                      <PlayIcon />
                    </Button>
                    <Button size="icon-xs" variant="ghost" title={t("services.action.restart")} onClick={(e) => { e.stopPropagation(); void act(u, "restart") }}>
                      <RotateCwIcon />
                    </Button>
                    <Button size="icon-xs" variant="ghost" title={t("services.action.reload")} onClick={(e) => { e.stopPropagation(); void act(u, "reload") }}>
                      <RefreshCwIcon />
                    </Button>
                    <Button size="icon-xs" variant="ghost" title={t("services.action.stop")} onClick={(e) => { e.stopPropagation(); void act(u, "stop") }}>
                      <SquareIcon />
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
        <LogView serverId={serverId} unit={selected} />
      </div>
    </div>
  )
}

function LogView({ serverId, unit }: { serverId: number; unit: string }) {
  const { t } = useTranslation()
  const [text, setText] = React.useState<string[]>([])
  const [status, setStatus] = React.useState("")
  const [follow, setFollow] = React.useState(false)
  const [loading, setLoading] = React.useState(false)
  const boxRef = React.useRef<HTMLPreElement>(null)

  React.useEffect(() => {
    let alive = true
    setLoading(true)
    setFollow(false)
    Promise.all([ServicesAPI.logs(serverId, unit, 300), unit ? ServicesAPI.status(serverId, unit) : Promise.resolve("")])
      .then(([l, s]) => {
        if (!alive) return
        setText(l.split("\n"))
        setStatus(s)
      })
      .catch(toastError)
      .finally(() => alive && setLoading(false))
    return () => {
      alive = false
    }
  }, [serverId, unit])

  React.useEffect(() => {
    if (!follow) return
    let streamId = ""
    let off: (() => void) | null = null
    let stopped = false
    ServicesAPI.follow(serverId, unit)
      .then((id) => {
        if (stopped) return void ServicesAPI.stopFollow(id)
        streamId = id
        setText([])
        off = on<{ lines?: string[]; done?: boolean; error?: string }>(`journal:${id}`, (ev) => {
          if (ev.lines) setText((tx) => [...tx, ...ev.lines!].slice(-5000))
          if (ev.done) {
            setFollow(false)
            if (ev.error) toastError(new Error(ev.error))
          }
        })
      })
      .catch((e) => {
        toastError(e)
        setFollow(false)
      })
    return () => {
      stopped = true
      off?.()
      if (streamId) void ServicesAPI.stopFollow(streamId)
    }
  }, [follow, serverId, unit])

  React.useEffect(() => {
    const el = boxRef.current
    if (el && follow) el.scrollTop = el.scrollHeight
  }, [text, follow])

  return (
    <div className="flex min-h-0 flex-col">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b border-line px-3">
        <span className="truncate text-xs text-ink-2">{unit ? <Ltr mono>{unit}</Ltr> : t("services.journal")}</span>
        <Button size="xs" variant={follow ? "primary" : "default"} className="ms-auto" onClick={() => setFollow((f) => !f)}>
          {follow ? <PauseIcon /> : <PlayIcon />}
          {follow ? t("services.stopFollow") : t("services.follow")}
        </Button>
      </div>
      {status && (
        <pre dir="ltr" className="max-h-40 shrink-0 overflow-auto border-b border-line bg-panel-2 px-3 py-2 font-mono text-[11px] leading-relaxed text-ink-2 selectable">
          {status}
        </pre>
      )}
      <pre ref={boxRef} dir="ltr" className={cn("min-h-0 flex-1 overflow-auto px-3 py-2 font-mono text-[11px] leading-relaxed whitespace-pre-wrap text-ink-2 selectable", loading && "opacity-50")}>
        {text.join("\n")}
      </pre>
    </div>
  )
}
