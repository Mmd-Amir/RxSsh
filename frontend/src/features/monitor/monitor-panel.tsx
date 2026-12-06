import * as React from "react"
import { ArrowDownIcon, ArrowUpIcon, PauseIcon, RefreshCwIcon, SearchIcon, SkullIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { MonitorAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import { bytes, duration, num, speed } from "@/lib/format"
import type { MonitorSnapshot, Process } from "@/lib/types"
import { cn } from "@/lib/utils"
import { on } from "@/lib/wails"
import { useApp, type Tab } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/field"
import { EmptyState, Ltr, Progress, Skeleton, Tabs } from "@/components/ui/misc"
import { confirmEx } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"

const HISTORY = 120

/** Minimal canvas line chart: hairline grid, one ink stroke (no fills). */
function Spark({ values, max, className, secondary }: { values: number[]; max?: number; className?: string; secondary?: number[] }) {
  const ref = React.useRef<HTMLCanvasElement>(null)
  React.useEffect(() => {
    const c = ref.current
    if (!c) return
    const dpr = window.devicePixelRatio || 1
    const w = c.clientWidth
    const h = c.clientHeight
    c.width = w * dpr
    c.height = h * dpr
    const ctx = c.getContext("2d")
    if (!ctx) return
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
    ctx.clearRect(0, 0, w, h)
    const css = getComputedStyle(document.documentElement)
    const line = css.getPropertyValue("--line").trim()
    const ink = css.getPropertyValue("--ink").trim()
    const ink3 = css.getPropertyValue("--ink-3").trim()
    ctx.strokeStyle = line
    ctx.lineWidth = 1
    for (let i = 1; i < 4; i++) {
      const y = Math.round((h * i) / 4) + 0.5
      ctx.beginPath()
      ctx.moveTo(0, y)
      ctx.lineTo(w, y)
      ctx.stroke()
    }
    const top = max ?? Math.max(1, ...values, ...(secondary ?? []))
    const draw = (vals: number[], color: string) => {
      if (vals.length < 2) return
      ctx.strokeStyle = color
      ctx.lineWidth = 1.5
      ctx.beginPath()
      vals.forEach((v, i) => {
        const x = w - ((vals.length - 1 - i) / (HISTORY - 1)) * w
        const y = h - (Math.min(v, top) / top) * (h - 2) - 1
        if (i === 0) ctx.moveTo(x, y)
        else ctx.lineTo(x, y)
      })
      ctx.stroke()
    }
    if (secondary) draw(secondary, ink3)
    draw(values, ink)
  }, [values, max, secondary])
  return <canvas ref={ref} className={cn("h-16 w-full", className)} />
}

function Metric({ label, value, sub, children }: { label: string; value: React.ReactNode; sub?: React.ReactNode; children?: React.ReactNode }) {
  return (
    <div className="grid gap-2 px-4 py-3">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-xs text-ink-3">{label}</span>
        <span className="text-lg font-semibold num">{value}</span>
      </div>
      {children}
      {sub && <div className="text-[11px] text-ink-3 num">{sub}</div>}
    </div>
  )
}

export function MonitorPanel({ tab }: { tab: Tab }) {
  const { t } = useTranslation()
  const serverId = tab.serverId
  const [snap, setSnap] = React.useState<MonitorSnapshot | null>(null)
  const [hist, setHist] = React.useState<{ cpu: number[]; mem: number[]; rx: number[]; tx: number[] }>({ cpu: [], mem: [], rx: [], tx: [] })
  const [view, setView] = React.useState<"overview" | "processes">("overview")
  const weak = useApp((s) => s.weak)

  React.useEffect(() => {
    void MonitorAPI.start(serverId)
    MonitorAPI.last(serverId).then((s) => s && setSnap(s)).catch(() => {})
    const off = on<MonitorSnapshot>(`monitor:${serverId}`, (s) => {
      setSnap(s)
      if (s.paused || s.error) return
      setHist((h) => ({
        cpu: [...h.cpu, s.cpu].slice(-HISTORY),
        mem: [...h.mem, s.memTotal ? (s.memUsed / s.memTotal) * 100 : 0].slice(-HISTORY),
        rx: [...h.rx, s.netRx].slice(-HISTORY),
        tx: [...h.tx, s.netTx].slice(-HISTORY),
      }))
    })
    return () => {
      off()
      void MonitorAPI.stop(serverId)
    }
  }, [serverId])

  const info = snap?.info
  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <Tabs
        value={view}
        onChange={setView}
        items={[
          { value: "overview", label: t("monitor.overview") },
          { value: "processes", label: t("monitor.processes") },
        ]}
        end={
          <span className="text-xs text-ink-3">
            {snap?.paused ? (
              <span className="inline-flex items-center gap-1 text-warn">
                <PauseIcon className="size-3" /> {t("monitor.paused")}
              </span>
            ) : weak ? (
              t("monitor.weakInterval")
            ) : null}
          </span>
        }
      />
      {view === "processes" ? (
        <Processes serverId={serverId} />
      ) : !snap ? (
        <div className="grid gap-3 p-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <Skeleton key={i} className="h-5" />
          ))}
        </div>
      ) : snap.error && !snap.info?.hostname ? (
        <EmptyState title={errorMessage(new Error(snap.error))} description={t("monitor.errorHint")} />
      ) : (
        <div className="min-h-0 flex-1 overflow-auto">
          {snap.error && <p className="border-b border-line px-4 py-2 text-xs text-danger">{errorMessage(new Error(snap.error))}</p>}
          <dl className="grid grid-cols-[160px_1fr] gap-x-6 gap-y-2 border-b border-line px-4 py-3 text-[0.8125rem]">
            <dt className="text-ink-3">{t("monitor.hostname")}</dt>
            <dd><Ltr mono>{info?.hostname}</Ltr></dd>
            <dt className="text-ink-3">{t("monitor.os")}</dt>
            <dd><Ltr>{info?.os}</Ltr></dd>
            <dt className="text-ink-3">{t("monitor.kernel")}</dt>
            <dd><Ltr mono>{info?.kernel} · {info?.arch}</Ltr></dd>
            <dt className="text-ink-3">{t("monitor.cpu")}</dt>
            <dd><Ltr>{info?.cpuModel || "—"}</Ltr> · <span className="num">{t("monitor.cores", { n: num(info?.cores ?? 0) })}</span></dd>
            <dt className="text-ink-3">{t("monitor.uptime")}</dt>
            <dd className="num">{duration(snap.uptime)}</dd>
            <dt className="text-ink-3">{t("monitor.load")}</dt>
            <dd className="num" dir="ltr" style={{ textAlign: "start" }}>{snap.load.map((l) => num(l, 2)).join("  ")}</dd>
          </dl>
          <div className="grid grid-cols-1 divide-y divide-line border-b border-line lg:grid-cols-3 lg:divide-x lg:divide-y-0 rtl:lg:divide-x-reverse">
            <Metric label={t("monitor.cpuUsage")} value={`${num(snap.cpu, 1)}%`}>
              <Spark values={hist.cpu} max={100} />
            </Metric>
            <Metric label={t("monitor.memory")} value={`${num(snap.memTotal ? (snap.memUsed / snap.memTotal) * 100 : 0, 1)}%`} sub={`${bytes(snap.memUsed)} / ${bytes(snap.memTotal)} · ${t("monitor.swap")} ${bytes(snap.swapUsed)} / ${bytes(snap.swapTotal)}`}>
              <Spark values={hist.mem} max={100} />
            </Metric>
            <Metric
              label={t("monitor.network")}
              value={
                <span className="inline-flex items-center gap-2 text-sm">
                  <ArrowDownIcon className="size-3.5 text-ink-3" />
                  {speed(snap.netRx)}
                  <ArrowUpIcon className="size-3.5 text-ink-3" />
                  {speed(snap.netTx)}
                </span>
              }
              sub={t("monitor.netLegend")}
            >
              <Spark values={hist.rx} secondary={hist.tx} />
            </Metric>
          </div>
          <div className="px-4 py-3">
            <p className="mb-2 text-xs text-ink-3">{t("monitor.disks")}</p>
            <table className="w-full text-[0.8125rem]">
              <thead>
                <tr className="text-start text-xs text-ink-3">
                  <th className="py-1.5 text-start font-normal">{t("monitor.mount")}</th>
                  <th className="text-start font-normal">{t("monitor.fs")}</th>
                  <th className="w-1/3 text-start font-normal">{t("monitor.usage")}</th>
                  <th className="text-end font-normal">{t("monitor.free")}</th>
                  <th className="text-end font-normal">{t("monitor.total")}</th>
                </tr>
              </thead>
              <tbody>
                {(snap.disks ?? []).map((d) => {
                  const p = d.total ? (d.used / d.total) * 100 : 0
                  return (
                    <tr key={d.mount} className="border-t border-line">
                      <td className="py-2"><Ltr mono>{d.mount}</Ltr></td>
                      <td className="text-xs text-ink-3"><Ltr>{d.fs || "—"}</Ltr></td>
                      <td>
                        <div className="flex items-center gap-2">
                          <Progress value={p} tone={p > 90 ? "danger" : p > 75 ? "warn" : "ink"} />
                          <span className="w-12 shrink-0 text-xs num">{num(p, 0)}%</span>
                        </div>
                      </td>
                      <td className="text-end text-xs num">{bytes(d.free)}</td>
                      <td className="text-end text-xs text-ink-3 num">{bytes(d.total)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}

type PSort = "cpu" | "mem" | "pid" | "user" | "command"

function Processes({ serverId }: { serverId: number }) {
  const { t } = useTranslation()
  const [list, setList] = React.useState<Process[] | null>(null)
  const [q, setQ] = React.useState("")
  const [sort, setSort] = React.useState<{ k: PSort; asc: boolean }>({ k: "cpu", asc: false })
  const [loading, setLoading] = React.useState(false)
  const load = React.useCallback(async () => {
    setLoading(true)
    try {
      setList(await MonitorAPI.processes(serverId))
    } catch (e) {
      toastError(e)
    } finally {
      setLoading(false)
    }
  }, [serverId])
  React.useEffect(() => {
    void load()
  }, [load])
  const rows = React.useMemo(() => {
    const s = q.trim().toLowerCase()
    const f = (list ?? []).filter((p) => !s || p.command.toLowerCase().includes(s) || p.args.toLowerCase().includes(s) || p.user.toLowerCase().includes(s) || String(p.pid) === s)
    const dir = sort.asc ? 1 : -1
    return f.sort((a, b) => {
      const va = a[sort.k]
      const vb = b[sort.k]
      return (typeof va === "number" && typeof vb === "number" ? va - vb : String(va).localeCompare(String(vb))) * dir
    })
  }, [list, q, sort])
  const kill = async (p: Process) => {
    const r = await confirmEx({
      title: t("monitor.killTitle", { pid: p.pid }),
      description: <p>{t("monitor.killBody")}</p>,
      detail: `${p.pid}  ${p.user}  ${p.args || p.command}`,
      danger: true,
      choices: [
        { value: "TERM", label: t("monitor.sigterm") },
        { value: "KILL", label: t("monitor.sigkill"), variant: "danger" },
      ],
    })
    if (!r.ok || !r.choice) return
    try {
      await MonitorAPI.kill(serverId, p.pid, r.choice)
      toast({ kind: "success", title: t("monitor.signalSent", { pid: p.pid }) })
      setTimeout(() => void load(), 800)
    } catch (e) {
      toastError(e)
    }
  }
  const H = ({ k, children, className }: { k: PSort; children: React.ReactNode; className?: string }) => (
    <th className={cn("py-1.5 font-normal", className)}>
      <button type="button" className="text-xs text-ink-3 hover:text-ink" onClick={() => setSort((s) => ({ k, asc: s.k === k ? !s.asc : k === "user" || k === "command" }))}>
        {children}
        {sort.k === k ? (sort.asc ? " ↑" : " ↓") : ""}
      </button>
    </th>
  )
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3">
        <div className="relative w-64">
          <SearchIcon className="pointer-events-none absolute start-2 top-1/2 size-3.5 -translate-y-1/2 text-ink-4" />
          <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("monitor.searchProcesses")} className="h-7 ps-7 text-xs" />
        </div>
        <span className="text-xs text-ink-3 num">{list ? t("monitor.processCount", { n: num(rows.length) }) : ""}</span>
        <Button size="icon-sm" variant="ghost" className="ms-auto" onClick={() => void load()} aria-label={t("files.refresh")}>
          <RefreshCwIcon className={cn(loading && "animate-spin")} />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-auto">
        <table className="w-full text-[0.8125rem]">
          <thead className="sticky top-0 bg-panel">
            <tr className="border-b border-line">
              <H k="pid" className="w-20 ps-3 text-start">PID</H>
              <H k="user" className="w-28 text-start">{t("monitor.user")}</H>
              <H k="cpu" className="w-20 text-end">CPU %</H>
              <H k="mem" className="w-20 text-end">MEM %</H>
              <th className="w-24 text-end text-xs font-normal text-ink-3">RSS</th>
              <th className="w-24 text-end text-xs font-normal text-ink-3">{t("monitor.elapsed")}</th>
              <H k="command" className="ps-4 text-start">{t("monitor.command")}</H>
              <th className="w-12" />
            </tr>
          </thead>
          <tbody>
            {rows.map((p) => (
              <tr key={p.pid} className="group border-b border-line hover:bg-panel-2">
                <td className="py-1.5 ps-3 font-mono text-xs num">{p.pid}</td>
                <td className="truncate text-xs"><Ltr>{p.user}</Ltr></td>
                <td className="text-end text-xs num">{num(p.cpu, 1)}</td>
                <td className="text-end text-xs num">{num(p.mem, 1)}</td>
                <td className="text-end text-xs text-ink-3 num">{bytes(p.rss)}</td>
                <td className="text-end font-mono text-[11px] text-ink-3"><Ltr>{p.elapsed}</Ltr></td>
                <td className="max-w-0 truncate ps-4 font-mono text-xs text-ink-2" title={p.args}>
                  <Ltr>{p.args || p.command}</Ltr>
                </td>
                <td className="pe-2 text-end">
                  <Button size="icon-xs" variant="ghost" className="opacity-0 group-hover:opacity-100" onClick={() => void kill(p)} aria-label={t("monitor.kill")}>
                    <SkullIcon />
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

