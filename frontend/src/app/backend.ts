import * as React from "react"
import i18n from "@/i18n"
import { TransfersAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import type { ConnStatus, NetSnapshot, TransferItem, TransferProgress } from "@/lib/types"
import { on } from "@/lib/wails"
import { useApp } from "@/store/app"
import { useTransfers } from "@/store/transfers"
import { toast } from "@/components/toast"
import { requestQuit } from "@/layout/quit"

/** Subscribes the stores to backend events for the lifetime of the app. */
export function useBackendEvents() {
  React.useEffect(() => {
    const reloadTransfers = () =>
      TransfersAPI.list()
        .then((l) => useTransfers.getState().setAll(l ?? []))
        .catch(() => {})
    void reloadTransfers()

    const lastLaneState = new Map<string, string>()
    const offs = [
      on<ConnStatus>("conn:status", (s) => {
        useApp.getState().applyConn(s)
        if (s.lane !== "terminal") return
        const key = `${s.serverId}`
        const prev = lastLaneState.get(key)
        lastLaneState.set(key, s.state)
        const st = useApp.getState()
        const name = st.servers.find((x) => x.id === s.serverId)?.name ?? ""
        if (s.state === "lost" && st.settings?.notifications.disconnect) {
          toast({ kind: "warning", title: i18n.t("notify.lost", { name }), description: s.error ? errorMessage(new Error(s.error)) : undefined })
        }
        if (s.state === "connected" && prev === "lost" && !s.rttMs && st.settings?.notifications.reconnect) {
          toast({ kind: "success", title: i18n.t("notify.reconnected", { name }) })
        }
      }),
      on<{ stats: NetSnapshot; weak: boolean }>("net:stats", (d) => useApp.getState().setNet(d.stats, d.weak)),
      on<{ active: boolean; adaptive: boolean }>("net:weak", (d) => {
        useApp.getState().setWeak(d.active)
        if (d.adaptive) toast({ kind: d.active ? "warning" : "info", title: i18n.t(d.active ? "notify.weakOn" : "notify.weakOff") })
      }),
      on<TransferItem>("transfer:update", (it) => useTransfers.getState().upsert(it)),
      on<TransferProgress[]>("transfer:progress", (list) => useTransfers.getState().progress(list)),
      on("transfer:reload", () => void reloadTransfers()),
      on<{ kind: string; item: TransferItem }>("transfer:done", ({ kind, item }) => {
        const s = useApp.getState().settings
        const name = item.dst.split(/[\\/]/).pop() ?? item.dst
        if (kind === "completed" && s?.notifications.transferComplete && !item.isDir) {
          toast({ kind: "success", title: i18n.t(item.direction === "upload" ? "notify.uploadDone" : item.direction === "download" ? "notify.downloadDone" : "notify.relayDone", { name }), description: item.sha256 ? i18n.t("notify.verified") : undefined })
        }
        if (kind === "failed" && s?.notifications.transferFailed) {
          toast({
            kind: "error",
            title: i18n.t("notify.transferFailed", { name }),
            description: errorMessage(new Error(JSON.stringify({ code: item.errorCode, detail: item.errorDetail }))),
            detail: item.errorDetail,
          })
        }
      }),
      on<{ transfers: number }>("app:confirm-quit", (d) => void requestQuit(true, d.transfers)),
    ]
    return () => offs.forEach((o) => o())
  }, [])
}
