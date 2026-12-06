import * as React from "react"
import { CableIcon, CopyIcon, HardDriveIcon, MinusIcon, PanelLeftIcon, PanelBottomIcon, SettingsIcon, SquareIcon, XIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI } from "@/lib/api"
import { rt } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Tip } from "@/components/ui/misc"
import { cn } from "@/lib/utils"
import logo from "@/assets/logo.svg"
import { requestQuit } from "./quit"

function WinButton({ onClick, label, danger, children }: { onClick(): void; label: string; danger?: boolean; children: React.ReactNode }) {
  return (
    <button type="button" aria-label={label} onClick={onClick} className={cn("no-drag inline-flex h-full w-11 items-center justify-center text-ink-2 transition-colors", danger ? "hover:bg-[#c42b1c] hover:text-white" : "hover:bg-panel-3 hover:text-ink")}>
      {children}
    </button>
  )
}

function IconToggle({ active, label, onClick, children }: { active?: boolean; label: string; onClick(): void; children: React.ReactNode }) {
  return (
    <Tip content={label}>
      <button type="button" aria-label={label} aria-pressed={active} onClick={onClick} className={cn("no-drag inline-flex size-7 items-center justify-center rounded-full text-ink-3 hover:bg-panel-2 hover:text-ink [&_svg]:size-4", active && "text-ink")}>
        {children}
      </button>
    </Tip>
  )
}

export function TitleBar({ onSettings }: { onSettings(): void }) {
  const { t, i18n } = useTranslation()
  const rtl = i18n.dir() === "rtl"
  const layout = useApp((s) => s.layout)
  const setLayout = useApp((s) => s.setLayout)
  const openTab = useApp((s) => s.openTab)
  const settings = useApp((s) => s.settings)
  const [max, setMax] = React.useState(false)
  React.useEffect(() => {
    const check = () => void rt.isMaximised().then(setMax)
    check()
    window.addEventListener("resize", check)
    return () => window.removeEventListener("resize", check)
  }, [])

  const minimise = async () => {
    if (settings?.app.minimizeToTray && (await AppAPI.hideToTray().catch(() => false))) return
    rt.minimise()
  }

  const single = (kind: "tunnels" | "local") => {
    const st = useApp.getState()
    const existing = st.tabs.find((x) => x.kind === kind)
    if (existing) return st.activate(existing.id)
    openTab({ kind, serverId: 0, title: t(kind === "tunnels" ? "nav.tunnels" : "nav.local") })
  }

  return (
    <header className="drag-region flex h-[var(--titlebar-h)] shrink-0 items-center border-b border-line bg-ground" onDoubleClick={(e) => e.target === e.currentTarget && rt.toggleMaximise()}>
      <div className="flex items-center gap-2.5 ps-3.5 pe-2">
        <img src={logo} alt="" className="size-[22px] rounded-[6px]" draggable={false} />
        <span className="text-[0.8125rem] font-semibold">RX SSH</span>
      </div>
      <div className="flex items-center gap-0.5 ps-2">
        <IconToggle label={t("titlebar.sidebar")} active={layout.sidebarOpen} onClick={() => setLayout({ sidebarOpen: !layout.sidebarOpen })}>
          <PanelLeftIcon className="mirror-rtl" />
        </IconToggle>
        <IconToggle label={t("titlebar.dock")} active={layout.dockOpen} onClick={() => setLayout({ dockOpen: !layout.dockOpen })}>
          <PanelBottomIcon />
        </IconToggle>
        <IconToggle label={t("nav.tunnels")} onClick={() => single("tunnels")}>
          <CableIcon />
        </IconToggle>
        <IconToggle label={t("nav.local")} onClick={() => single("local")}>
          <HardDriveIcon />
        </IconToggle>
        <IconToggle label={t("settings.title")} onClick={onSettings}>
          <SettingsIcon />
        </IconToggle>
      </div>
      <div className="h-full flex-1" />
      {/* Window controls look and sit exactly as in Windows in both languages:
          top-right corner, left→right min, max, close (close in the corner).
          In RTL the header runs right→left, so the group is moved to the
          start of the row, which is the right edge. */}
      <div dir="ltr" className={cn("flex h-full items-stretch", rtl && "order-first")}>
        <WinButton label={t("titlebar.minimize")} onClick={() => void minimise()}>
          <MinusIcon className="size-4" />
        </WinButton>
        <WinButton label={max ? t("titlebar.restore") : t("titlebar.maximize")} onClick={() => rt.toggleMaximise()}>
          {max ? <CopyIcon className="size-3.5" /> : <SquareIcon className="size-3.5" />}
        </WinButton>
        <WinButton label={t("titlebar.close")} danger onClick={() => void requestQuit()}>
          <XIcon className="size-4" />
        </WinButton>
      </div>
    </header>
  )
}
