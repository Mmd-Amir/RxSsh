import i18n from "@/i18n"
import { AppAPI } from "@/lib/api"
import { useApp } from "@/store/app"
import { confirm } from "@/components/confirm"
import { isTabDirty } from "@/features/editor/editor-tab"

/** Close button logic: tray, unsaved editors and running transfers are respected. */
export async function requestQuit(fromBackend = false, transfers?: number) {
  const st = useApp.getState()
  const s = st.settings
  if (!fromBackend && s?.app.closeToTray && (await AppAPI.hideToTray().catch(() => false))) return
  const dirty = st.tabs.filter((t) => isTabDirty(t.id))
  if (dirty.length) {
    const ok = await confirm({ title: i18n.t("quit.unsavedTitle"), description: i18n.t("quit.unsavedBody", { n: dirty.length }), danger: true, confirmLabel: i18n.t("quit.quitAnyway") })
    if (!ok) return
  }
  const n = transfers ?? (await AppAPI.activeTransfers().catch(() => 0))
  if (n > 0 && (s?.app.confirmOnExit ?? true)) {
    const ok = await confirm({ title: i18n.t("quit.transfersTitle"), description: i18n.t("quit.transfersBody", { n }), confirmLabel: i18n.t("quit.quitAnyway"), danger: true })
    if (!ok) return
  }
  await AppAPI.confirmQuit()
}
