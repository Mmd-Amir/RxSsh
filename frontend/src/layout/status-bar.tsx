import { ArrowDownIcon, ArrowLeftRightIcon, ArrowUpIcon, GaugeIcon, LanguagesIcon, SignalLowIcon, TerminalSquareIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI } from "@/lib/api"
import { ms, speed } from "@/lib/format"
import { cn } from "@/lib/utils"
import { serverLed, useApp } from "@/store/app"
import { activeCount, useTransfers } from "@/store/transfers"
import { Led, Tip } from "@/components/ui/misc"
import { toastError } from "@/components/toast"

function Item({ children, onClick, title, className }: { children: React.ReactNode; onClick?: () => void; title?: string; className?: string }) {
  const el = (
    <button type="button" onClick={onClick} disabled={!onClick} className={cn("inline-flex h-full items-center gap-1.5 px-2 text-[11px] text-ink-3 enabled:hover:bg-panel-2 enabled:hover:text-ink [&_svg]:size-3", className)}>
      {children}
    </button>
  )
  return title ? <Tip content={title} side="top">{el}</Tip> : el
}

/** The "board foot" strip: live connection, link and queue figures. */
export function StatusBar() {
  const { t, i18n } = useTranslation()
  const tabs = useApp((s) => s.tabs)
  const activeId = useApp((s) => s.activeTab)
  const servers = useApp((s) => s.servers)
  const conn = useApp((s) => s.conn)
  const net = useApp((s) => s.net)
  const weak = useApp((s) => s.weak)
  const settings = useApp((s) => s.settings)
  const setSettings = useApp((s) => s.setSettings)
  const setLayout = useApp((s) => s.setLayout)
  const items = useTransfers((s) => s.items)
  const tab = tabs.find((x) => x.id === activeId)
  const server = tab?.serverId ? servers.find((s) => s.id === tab.serverId) : undefined
  const st = tab?.serverId ? conn[tab.serverId] : undefined
  const led = serverLed(st)
  const connected = Object.values(conn).filter((c) => serverLed(c) === "online").length
  const n = activeCount(items)

  const toggleLang = async () => {
    if (!settings) return
    const lang = settings.language === "fa" ? "en" : "fa"
    try {
      setSettings(await AppAPI.saveSettings({ ...settings, language: lang }))
    } catch (e) {
      toastError(e)
    }
  }

  return (
    <footer className="flex h-[var(--statusbar-h)] shrink-0 items-stretch border-t border-line bg-panel-2">
      {server ? (
        <Item title={t(`led.${led}`)}>
          <Led state={led === "online" ? "online" : led === "connecting" ? "connecting" : led === "lost" ? "lost" : led === "error" ? "error" : "idle"} />
          <span className="text-ink-2">{server.name}</span>
          {st?.rttMs ? <span className="num">RTT {ms(st.rttMs)}</span> : null}
        </Item>
      ) : (
        <Item>
          <TerminalSquareIcon />
          <span className="num">{t("status.connectedServers", { n: connected })}</span>
        </Item>
      )}
      {net && (
        <Item title={t("status.linkTitle")}>
          <ArrowUpIcon />
          <span className="num">{speed(net.uploadSpeed)}</span>
          <ArrowDownIcon />
          <span className="num">{speed(net.downloadSpeed)}</span>
          {net.rttMs > 0 && <span className="num">· {ms(net.rttMs)}</span>}
          {net.congested && <span className="text-warn">· {t("status.congested")}</span>}
        </Item>
      )}
      <div className="flex-1" />
      {weak && (
        <Item title={t("status.weakTitle")} className="text-warn">
          <SignalLowIcon />
          {settings?.network.weakMode ? t("status.weakManual") : t("status.weakAuto")}
        </Item>
      )}
      {net && (
        <Item onClick={() => setLayout({ dockOpen: true, dockTab: "transfers" })} title={t("limiter.title")}>
          <GaugeIcon />
          <span className="num">
            ↑ {net.uploadRate > 0 ? speed(net.uploadRate) : net.uploadMode === "smart" ? t("limiter.smart") : "∞"}
          </span>
        </Item>
      )}
      <Item onClick={() => setLayout({ dockOpen: true, dockTab: "transfers" })} title={t("dock.transfers")}>
        <ArrowLeftRightIcon />
        <span className="num">{n > 0 ? t("status.transfers", { n }) : t("status.noTransfers")}</span>
      </Item>
      <Item onClick={() => void toggleLang()} title={t("settings.language")}>
        <LanguagesIcon />
        {i18n.resolvedLanguage === "fa" ? "فا" : "EN"}
      </Item>
    </footer>
  )
}
