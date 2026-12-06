import * as React from "react"
import { CableIcon, EditIcon, PlayIcon, PlusIcon, SquareIcon, Trash2Icon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { TunnelsAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import { bytes, num } from "@/lib/format"
import type { TunnelProfile, TunnelStatus } from "@/lib/types"
import { on } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Field, Input, Select, SwitchRow } from "@/components/ui/field"
import { EmptyState, Led, Ltr } from "@/components/ui/misc"
import { confirm } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"

export function TunnelsPanel() {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const [list, setList] = React.useState<TunnelProfile[]>([])
  const [status, setStatus] = React.useState<Record<number, TunnelStatus>>({})
  const [edit, setEdit] = React.useState<TunnelProfile | null>(null)
  const [busy, setBusy] = React.useState<number | null>(null)

  const load = React.useCallback(async () => {
    try {
      const [l, s] = await Promise.all([TunnelsAPI.list(), TunnelsAPI.statuses()])
      setList(l)
      setStatus(Object.fromEntries(s.map((x) => [x.id, x])))
    } catch (e) {
      toastError(e)
    }
  }, [])
  React.useEffect(() => {
    void load()
    const off = on<TunnelStatus>("tunnel:status", (s) => setStatus((m) => ({ ...m, [s.id]: s })))
    const h = setInterval(() => TunnelsAPI.statuses().then((s) => setStatus(Object.fromEntries(s.map((x) => [x.id, x])))).catch(() => {}), 3000)
    return () => {
      off()
      clearInterval(h)
    }
  }, [load])

  const start = async (p: TunnelProfile) => {
    setBusy(p.id)
    try {
      await TunnelsAPI.start(p.id)
      toast({ kind: "success", title: t("tunnels.started", { name: p.name }) })
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(null)
    }
  }

  const describe = (p: TunnelProfile) => {
    if (p.kind === "dynamic") return `SOCKS5 ${p.bindHost}:${p.bindPort}`
    if (p.kind === "local") return `${p.bindHost}:${p.bindPort} → ${p.targetHost}:${p.targetPort}`
    return `server ${p.bindHost}:${p.bindPort} → ${p.targetHost}:${p.targetPort}`
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-2 border-b border-line px-3">
        <span className="text-[0.8125rem] font-medium">{t("tunnels.title")}</span>
        <span className="text-xs text-ink-3">{t("tunnels.subtitle")}</span>
        <Button
          size="sm"
          variant="primary"
          className="ms-auto"
          disabled={!servers.length}
          onClick={() => setEdit({ id: 0, serverId: servers[0]?.id ?? 0, name: "", kind: "local", bindHost: "127.0.0.1", bindPort: 8080, targetHost: "127.0.0.1", targetPort: 80, autoStart: false, autoReconnect: true })}
        >
          <PlusIcon /> {t("tunnels.new")}
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-auto">
        {list.length === 0 ? (
          <EmptyState icon={<CableIcon />} title={t("tunnels.empty")} description={t("tunnels.emptyHint")} />
        ) : (
          <table className="w-full text-[0.8125rem]">
            <thead>
              <tr className="border-b border-line text-xs text-ink-3">
                <th className="py-2 ps-3 text-start font-normal">{t("tunnels.name")}</th>
                <th className="text-start font-normal">{t("tunnels.server")}</th>
                <th className="text-start font-normal">{t("tunnels.mapping")}</th>
                <th className="text-start font-normal">{t("tunnels.state")}</th>
                <th className="text-end font-normal">{t("tunnels.traffic")}</th>
                <th className="w-32" />
              </tr>
            </thead>
            <tbody>
              {list.map((p) => {
                const st = status[p.id]
                const state = st?.state ?? "stopped"
                const running = state === "running" || state === "reconnecting" || state === "starting"
                return (
                  <tr key={p.id} className="border-b border-line hover:bg-panel-2">
                    <td className="py-2 ps-3">
                      <div className="font-medium">{p.name}</div>
                      <div className="text-[11px] text-ink-3">{t(`tunnels.kind.${p.kind}`)}</div>
                    </td>
                    <td className="text-xs">{servers.find((s) => s.id === p.serverId)?.name ?? "—"}</td>
                    <td>
                      <Ltr mono className="text-xs">{describe(p)}</Ltr>
                    </td>
                    <td>
                      <span className="inline-flex items-center gap-1.5 text-xs">
                        <Led state={state === "running" ? "online" : state === "reconnecting" || state === "starting" ? "connecting" : state === "error" ? "error" : "idle"} />
                        {t(`tunnels.status.${state}`)}
                        {st?.connections ? <span className="text-ink-3 num">· {t("tunnels.conns", { n: num(st.connections) })}</span> : null}
                      </span>
                      {st?.error && <div className="max-w-64 truncate text-[11px] text-danger">{errorMessage(new Error(st.error))}</div>}
                    </td>
                    <td className="text-end text-[11px] text-ink-3 num">
                      ↓ {bytes(st?.bytesIn ?? 0)} · ↑ {bytes(st?.bytesOut ?? 0)}
                    </td>
                    <td className="pe-3 text-end">
                      <div className="inline-flex gap-0.5">
                        {running ? (
                          <Button size="icon-xs" variant="ghost" onClick={() => void TunnelsAPI.stop(p.id).then(load)} aria-label={t("tunnels.stop")}>
                            <SquareIcon />
                          </Button>
                        ) : (
                          <Button size="icon-xs" variant="ghost" disabled={busy === p.id} onClick={() => void start(p)} aria-label={t("tunnels.start")}>
                            <PlayIcon />
                          </Button>
                        )}
                        <Button size="icon-xs" variant="ghost" onClick={() => setEdit(p)} aria-label={t("common.edit")}>
                          <EditIcon />
                        </Button>
                        <Button
                          size="icon-xs"
                          variant="ghost"
                          aria-label={t("common.delete")}
                          onClick={async () => {
                            if (await confirm({ title: t("tunnels.deleteTitle"), description: p.name, danger: true, confirmLabel: t("common.delete") })) {
                              await TunnelsAPI.remove(p.id).catch(toastError)
                              void load()
                            }
                          }}
                        >
                          <Trash2Icon />
                        </Button>
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
      </div>
      {edit && (
        <TunnelForm
          initial={edit}
          onClose={() => setEdit(null)}
          onSaved={() => {
            setEdit(null)
            void load()
          }}
        />
      )}
    </div>
  )
}

function TunnelForm({ initial, onClose, onSaved }: { initial: TunnelProfile; onClose(): void; onSaved(): void }) {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const [p, setP] = React.useState(initial)
  const [portMsg, setPortMsg] = React.useState<string | null>(null)
  const set = (patch: Partial<TunnelProfile>) => setP((x) => ({ ...x, ...patch }))
  React.useEffect(() => {
    if (p.kind === "remote" || !p.bindPort) return setPortMsg(null)
    const h = setTimeout(() => {
      TunnelsAPI.checkPort(p.bindHost, p.bindPort)
        .then(() => setPortMsg(null))
        .catch((e) => setPortMsg(errorMessage(e)))
    }, 300)
    return () => clearTimeout(h)
  }, [p.kind, p.bindHost, p.bindPort])
  const save = async () => {
    try {
      await TunnelsAPI.save(p)
      onSaved()
    } catch (e) {
      toastError(e)
    }
  }
  const publicBind = p.kind !== "remote" && p.bindHost !== "127.0.0.1" && p.bindHost !== "localhost" && p.bindHost !== "::1"
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="md">
        <DialogHeader title={p.id ? t("tunnels.edit") : t("tunnels.new")} description={t(`tunnels.kindHelp.${p.kind}`)} />
        <DialogBody className="grid gap-3">
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("tunnels.name")}>
              <Input value={p.name} onChange={(e) => set({ name: e.target.value })} />
            </Field>
            <Field label={t("tunnels.server")}>
              <Select value={p.serverId} onChange={(e) => set({ serverId: Number(e.target.value) })}>
                {servers.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field label={t("tunnels.type")}>
            <Select value={p.kind} onChange={(e) => set({ kind: e.target.value as TunnelProfile["kind"], bindHost: e.target.value === "remote" ? "localhost" : "127.0.0.1" })}>
              <option value="local">{t("tunnels.kind.local")}</option>
              <option value="remote">{t("tunnels.kind.remote")}</option>
              <option value="dynamic">{t("tunnels.kind.dynamic")}</option>
            </Select>
          </Field>
          <div className="grid grid-cols-[1fr_120px] gap-3">
            <Field label={p.kind === "remote" ? t("tunnels.remoteBind") : t("tunnels.localBind")}>
              <Input ltr value={p.bindHost} onChange={(e) => set({ bindHost: e.target.value })} />
            </Field>
            <Field label={t("tunnels.port")} error={portMsg ?? undefined}>
              <Input ltr type="number" value={p.bindPort} onChange={(e) => set({ bindPort: Number(e.target.value) })} />
            </Field>
          </div>
          {publicBind && <p className="text-xs text-warn">{t("tunnels.publicWarning")}</p>}
          {p.kind !== "dynamic" && (
            <div className="grid grid-cols-[1fr_120px] gap-3">
              <Field label={p.kind === "local" ? t("tunnels.targetFromServer") : t("tunnels.targetLocal")}>
                <Input ltr value={p.targetHost} onChange={(e) => set({ targetHost: e.target.value })} />
              </Field>
              <Field label={t("tunnels.port")}>
                <Input ltr type="number" value={p.targetPort} onChange={(e) => set({ targetPort: Number(e.target.value) })} />
              </Field>
            </div>
          )}
          <div className="rounded-[10px] border border-line px-3">
            <SwitchRow label={t("tunnels.autoStart")} checked={p.autoStart} onCheckedChange={(v) => set({ autoStart: v })} />
            <SwitchRow label={t("tunnels.autoReconnect")} checked={p.autoReconnect} onCheckedChange={(v) => set({ autoReconnect: v })} />
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={() => void save()} disabled={!p.serverId}>
            {t("common.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
