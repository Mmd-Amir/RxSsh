import * as React from "react"
import { useVirtualizer } from "@tanstack/react-virtual"
import {
  ArrowDownToLineIcon,
  ArrowLeftRightIcon,
  ArrowUpFromLineIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  FolderIcon,
  FolderSearchIcon,
  GaugeIcon,
  PauseIcon,
  PlayIcon,
  RotateCcwIcon,
  RotateCwIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI, TransfersAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import { bytes, duration, num, percent, relative, speed } from "@/lib/format"
import * as P from "@/lib/path"
import type { Settings, TransferItem } from "@/lib/types"
import { cn } from "@/lib/utils"
import { useApp } from "@/store/app"
import { useTransfers } from "@/store/transfers"
import { Button } from "@/components/ui/button"
import { Segmented } from "@/components/ui/field"
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/menu"
import { EmptyState, Led, Ltr, Progress, Tip } from "@/components/ui/misc"
import { confirm, promptText } from "@/components/confirm"
import { toastError } from "@/components/toast"

type Filter = "all" | "active" | "done" | "failed"

const PRESETS_KB = [32, 64, 128, 256, 512, 1024, 2048]

function run(p: Promise<unknown>) {
  p.catch(toastError)
}

export function TransfersPanel() {
  const { t } = useTranslation()
  const items = useTransfers((s) => s.items)
  const order = useTransfers((s) => s.order)
  const servers = useApp((s) => s.servers)
  const [filter, setFilter] = React.useState<Filter>("all")
  const parentRef = React.useRef<HTMLDivElement>(null)

  const list = React.useMemo(() => {
    const arr = order.map((id) => items[id]).filter(Boolean)
    const f = arr.filter((it) => {
      switch (filter) {
        case "active":
          return ["running", "queued", "waiting", "paused"].includes(it.status)
        case "done":
          return it.status === "completed" || it.status === "skipped"
        case "failed":
          return it.status === "failed" || it.status === "cancelled"
        default:
          return true
      }
    })
    const rank: Record<string, number> = { running: 0, waiting: 1, queued: 2, paused: 3, failed: 4, cancelled: 5, completed: 6, skipped: 7 }
    return f.sort((a, b) => rank[a.status] - rank[b.status] || b.priority - a.priority || (a.status === "completed" ? b.finishedAt - a.finishedAt : a.id - b.id))
  }, [items, order, filter])

  const totals = React.useMemo(() => {
    let active = 0
    let bytesLeft = 0
    let rate = 0
    for (const id of order) {
      const it = items[id]
      if (!it) continue
      if (["running", "queued", "waiting"].includes(it.status)) {
        active++
        bytesLeft += Math.max(0, it.size - it.transferred)
      }
      if (it.status === "running") rate += it.speed || 0
    }
    return { active, bytesLeft, rate }
  }, [items, order])

  const virt = useVirtualizer({ count: list.length, getScrollElement: () => parentRef.current, estimateSize: () => 52, overscan: 8 })
  const serverName = (id: number) => servers.find((s) => s.id === id)?.name ?? `#${id}`

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3">
        <Segmented<Filter>
          value={filter}
          onChange={setFilter}
          options={[
            { value: "all", label: t("transfers.filter.all") },
            { value: "active", label: t("transfers.filter.active") },
            { value: "done", label: t("transfers.filter.done") },
            { value: "failed", label: t("transfers.filter.failed") },
          ]}
        />
        <span className="text-xs text-ink-3 num">
          {totals.active > 0 ? t("transfers.summary", { n: num(totals.active), left: bytes(totals.bytesLeft), rate: speed(totals.rate) }) : t("transfers.idle")}
        </span>
        <div className="ms-auto flex items-center gap-1">
          <LimiterMenu />
          <Tip content={t("transfers.pauseAll")}>
            <Button size="icon-sm" variant="ghost" onClick={() => run(TransfersAPI.pauseAll())}>
              <PauseIcon />
            </Button>
          </Tip>
          <Tip content={t("transfers.resumeAll")}>
            <Button size="icon-sm" variant="ghost" onClick={() => run(TransfersAPI.resumeAll())}>
              <PlayIcon />
            </Button>
          </Tip>
          <Tip content={t("transfers.clearFinished")}>
            <Button size="icon-sm" variant="ghost" onClick={() => run(TransfersAPI.clearFinished())}>
              <Trash2Icon />
            </Button>
          </Tip>
        </div>
      </div>
      <div ref={parentRef} className="relative min-h-0 flex-1 overflow-auto">
        {list.length === 0 ? (
          <EmptyState icon={<ArrowLeftRightIcon />} title={t("transfers.empty")} description={t("transfers.emptyHint")} />
        ) : (
          <div style={{ height: virt.getTotalSize(), position: "relative" }}>
            {virt.getVirtualItems().map((vi) => {
              const it = list[vi.index]
              return (
                <div key={it.id} className="absolute inset-x-0" style={{ top: 0, transform: `translateY(${vi.start}px)`, height: 52 }}>
                  <Row it={it} serverName={serverName} />
                </div>
              )
            })}
          </div>
        )}
      </div>
    </div>
  )
}

function statusText(it: TransferItem, t: (k: string, o?: Record<string, unknown>) => string): string {
  switch (it.status) {
    case "running":
      if (it.phase === "verifying") return t("transfers.phase.verifying")
      if (it.phase === "finalizing") return t("transfers.phase.finalizing")
      if (it.phase === "verifying-resume") return t("transfers.phase.resumeCheck")
      if (it.phase === "connecting" || it.phase === "preparing") return t("transfers.phase.connecting")
      return it.confirmed > 0 && it.attempts > 0 ? t("transfers.phase.resuming") : t("transfers.status.running")
    case "waiting":
      return it.nextRetryAt ? t("transfers.status.waitingAt", { time: duration(Math.max(0, it.nextRetryAt - Date.now() / 1000)) }) : t("transfers.status.waiting")
    default:
      return t(`transfers.status.${it.status}`)
  }
}

function Row({ it, serverName }: { it: TransferItem; serverName: (id: number) => string }) {
  const { t } = useTranslation()
  const pct = it.isDir ? (it.status === "completed" ? 100 : 0) : percent(it.transferred, it.size)
  const name = it.direction === "download" ? P.winBase(it.dst) : P.basename(it.dst)
  const DirIcon = it.isDir ? FolderIcon : it.direction === "upload" ? ArrowUpFromLineIcon : it.direction === "download" ? ArrowDownToLineIcon : ArrowLeftRightIcon
  const tone = it.status === "failed" ? "danger" : it.status === "completed" ? "ok" : it.status === "waiting" ? "warn" : "ink"
  const led = it.status === "running" ? "online" : it.status === "waiting" ? "lost" : it.status === "failed" ? "error" : it.status === "paused" ? "warn" : "idle"
  const where = it.direction === "relay" ? `${serverName(it.serverId)} → ${serverName(it.destServerId)}` : serverName(it.serverId)
  const resumeIssue = it.errorCode === "resume_unverified" || it.errorCode === "source_changed" || it.errorCode === "verify_failed"

  return (
    <div className="group grid h-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3 border-b border-line px-3 hover:bg-panel-2">
      <div className="grid min-w-0 gap-1">
        <div className="flex min-w-0 items-center gap-2 text-[0.8125rem]">
          <Led state={led} />
          <DirIcon className="size-3.5 shrink-0 text-ink-3" />
          <bdi className="truncate font-medium" title={`${it.src}\n→ ${it.dst}`}>
            {name}
          </bdi>
          <span className="shrink-0 truncate text-xs text-ink-3">{where}</span>
          {it.batchLabel && <span className="hidden shrink-0 truncate text-xs text-ink-4 lg:inline">· {it.batchLabel}</span>}
        </div>
        <div className="flex items-center gap-3">
          <Progress value={pct} tone={tone} className="max-w-[340px] flex-1" />
          <span className="shrink-0 text-[11px] text-ink-3 num">
            {it.isDir ? statusText(it, t) : `${num(pct, 1)}% · ${bytes(it.transferred)} / ${bytes(it.size)}`}
          </span>
          {it.status === "running" && !it.isDir && (
            <span className="shrink-0 text-[11px] text-ink-2 num">
              {speed(it.speed)} · {t("transfers.avg")} {speed(it.avgSpeed)}
              {it.eta >= 0 && ` · ${duration(it.eta)}`}
            </span>
          )}
          {!it.isDir && <span className={cn("shrink-0 truncate text-[11px]", it.status === "failed" ? "text-danger" : "text-ink-3")}>{statusText(it, t)}</span>}
          {it.attempts > 0 && it.status !== "completed" && <span className="shrink-0 text-[11px] text-ink-4 num">{t("transfers.retries", { n: num(it.attempts) })}</span>}
          {it.status === "completed" && it.finishedAt > 0 && <span className="shrink-0 text-[11px] text-ink-4">{relative(it.finishedAt)}</span>}
          {it.sha256 && (
            <Tip content={<Ltr mono className="break-all text-[11px]">{it.sha256}</Ltr>}>
              <span className="shrink-0 text-[11px] text-ok">SHA-256 ✓</span>
            </Tip>
          )}
        </div>
        {it.errorCode && it.status !== "completed" && (
          <p className="truncate text-[11px] text-danger" title={it.errorDetail}>
            {errorMessage(new Error(JSON.stringify({ code: it.errorCode, detail: it.errorDetail })))}
          </p>
        )}
      </div>
      <div className="flex items-center gap-0.5 opacity-70 group-hover:opacity-100">
        {(it.status === "running" || it.status === "queued" || it.status === "waiting") && (
          <Tip content={t("transfers.pause")}>
            <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.pause(it.id))}>
              <PauseIcon />
            </Button>
          </Tip>
        )}
        {(it.status === "paused" || it.status === "failed" || it.status === "cancelled") && !resumeIssue && (
          <Tip content={it.status === "paused" ? t("transfers.resume") : t("transfers.retry")}>
            <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.resume(it.id))}>
              {it.status === "paused" ? <PlayIcon /> : <RotateCwIcon />}
            </Button>
          </Tip>
        )}
        {it.status === "waiting" && (
          <Tip content={t("transfers.retryNow")}>
            <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.retry(it.id))}>
              <RotateCwIcon />
            </Button>
          </Tip>
        )}
        {resumeIssue && it.status === "failed" && (
          <Tip content={t("transfers.restartHelp")}>
            <Button
              size="xs"
              variant="default"
              onClick={async () => {
                if (await confirm({ title: t("transfers.restartTitle"), description: t("transfers.restartBody"), confirmLabel: t("transfers.restart"), danger: true })) run(TransfersAPI.restartFromZero(it.id))
              }}
            >
              <RotateCcwIcon /> {t("transfers.restart")}
            </Button>
          </Tip>
        )}
        {["queued", "paused", "waiting"].includes(it.status) && (
          <>
            <Tip content={t("transfers.priorityUp")}>
              <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.setPriority(it.id, it.priority + 1))}>
                <ChevronUpIcon />
              </Button>
            </Tip>
            <Tip content={t("transfers.priorityDown")}>
              <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.setPriority(it.id, it.priority - 1))}>
                <ChevronDownIcon />
              </Button>
            </Tip>
          </>
        )}
        {it.status === "completed" && it.direction === "download" && (
          <Tip content={t("transfers.reveal")}>
            <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.revealLocal(it.dst))}>
              <FolderSearchIcon />
            </Button>
          </Tip>
        )}
        {["running", "queued", "paused", "waiting", "failed"].includes(it.status) ? (
          <Tip content={t("transfers.cancel")}>
            <Button
              size="icon-xs"
              variant="ghost"
              onClick={async () => {
                if (await confirm({ title: t("transfers.cancelTitle"), description: t("transfers.cancelBody"), confirmLabel: t("transfers.cancel"), danger: true })) run(TransfersAPI.cancel(it.id))
              }}
            >
              <XIcon />
            </Button>
          </Tip>
        ) : (
          <Tip content={t("common.remove")}>
            <Button size="icon-xs" variant="ghost" onClick={() => run(TransfersAPI.remove(it.id).then(() => useTransfers.getState().remove(it.id)))}>
              <XIcon />
            </Button>
          </Tip>
        )}
      </div>
    </div>
  )
}

/** Quick upload/download rate limiter + weak-internet toggle. */
export function LimiterMenu() {
  const { t } = useTranslation()
  const settings = useApp((s) => s.settings)
  const setSettings = useApp((s) => s.setSettings)
  const weak = useApp((s) => s.weak)
  if (!settings) return null
  const apply = async (patch: Partial<Settings["transfer"]>) => {
    try {
      const next = await AppAPI.saveSettings({ ...settings, transfer: { ...settings.transfer, ...patch } })
      setSettings(next)
    } catch (e) {
      toastError(e)
    }
  }
  const custom = async (dir: "up" | "down") => {
    const v = await promptText({ title: t("limiter.custom"), label: t("limiter.kbps"), ltr: true, initial: String(dir === "up" ? settings.transfer.uploadLimitKB : settings.transfer.downloadLimitKB), validate: (x) => (/^\d+$/.test(x) && Number(x) >= 8 ? null : t("limiter.invalid")) })
    if (!v) return
    void apply(dir === "up" ? { uploadMode: "fixed", uploadLimitKB: Number(v) } : { downloadMode: "fixed", downloadLimitKB: Number(v) })
  }
  const label = (mode: string, kb: number) => (mode === "unlimited" ? t("limiter.unlimited") : mode === "smart" ? t("limiter.smart") : `${kb >= 1024 ? num(kb / 1024, 1) + " MB/s" : num(kb) + " KB/s"}`)
  const section = (dir: "up" | "down") => {
    const mode = dir === "up" ? settings.transfer.uploadMode : settings.transfer.downloadMode
    const kb = dir === "up" ? settings.transfer.uploadLimitKB : settings.transfer.downloadLimitKB
    const set = (m: "unlimited" | "smart" | "fixed", k?: number) => void apply(dir === "up" ? { uploadMode: m, ...(k ? { uploadLimitKB: k } : {}) } : { downloadMode: m, ...(k ? { downloadLimitKB: k } : {}) })
    return (
      <>
        <DropdownMenuLabel>
          {dir === "up" ? t("limiter.upload") : t("limiter.download")}: <span className="text-ink num">{label(mode, kb)}</span>
        </DropdownMenuLabel>
        <div className="grid grid-cols-4 gap-1 px-1 pb-1">
          {PRESETS_KB.map((p) => (
            <button key={p} type="button" onClick={() => set("fixed", p)} className={cn("h-7 rounded-[8px] text-[11px] num hover:bg-panel-2", mode === "fixed" && kb === p && "bg-accent-fill text-accent-ink hover:bg-accent-fill")}>
              {p >= 1024 ? `${p / 1024} MB` : `${p} KB`}
            </button>
          ))}
          <button type="button" onClick={() => set("unlimited")} className={cn("h-7 rounded-[8px] text-[11px] hover:bg-panel-2", mode === "unlimited" && "bg-accent-fill text-accent-ink hover:bg-accent-fill")}>
            ∞
          </button>
        </div>
        <DropdownMenuItem onSelect={() => set("smart")}>{mode === "smart" ? "● " : ""}{t("limiter.smart")}</DropdownMenuItem>
        <DropdownMenuItem onSelect={() => void custom(dir)}>{t("limiter.custom")}…</DropdownMenuItem>
      </>
    )
  }
  return (
    <DropdownMenu>
      <Tip content={t("limiter.title")}>
        <DropdownMenuTrigger asChild>
          <Button size="sm" variant="ghost">
            <GaugeIcon />
            <span className="text-xs num">
              ↑ {label(settings.transfer.uploadMode, settings.transfer.uploadLimitKB)} · ↓ {label(settings.transfer.downloadMode, settings.transfer.downloadLimitKB)}
            </span>
          </Button>
        </DropdownMenuTrigger>
      </Tip>
      <DropdownMenuContent align="end" className="w-72">
        {section("up")}
        <DropdownMenuSeparator />
        {section("down")}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={() =>
            void AppAPI.setWeakMode(!settings.network.weakMode)
              .then(setSettings)
              .catch(toastError)
          }
        >
          {settings.network.weakMode ? "● " : ""}
          {t("limiter.weakMode")}
          {weak && !settings.network.weakMode && <span className="ms-auto text-[11px] text-warn">{t("limiter.autoActive")}</span>}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

