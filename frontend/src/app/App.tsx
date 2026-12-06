import * as React from "react"
import { DirectionProvider } from "@radix-ui/react-direction"
import { useTranslation } from "react-i18next"
import { applyLanguage } from "@/i18n"
import { AppAPI } from "@/lib/api"
import { matches } from "@/lib/shortcuts"
import { rt } from "@/lib/wails"
import { freshLayout, useApp, type Tab } from "@/store/app"
import { TooltipProvider } from "@/components/ui/misc"
import { ConfirmHost } from "@/components/confirm"
import { PromptHost } from "@/components/prompts"
import { Toaster, toast } from "@/components/toast"
import { ResizeHandle } from "@/components/split"
import { Sidebar } from "@/layout/sidebar"
import { TitleBar } from "@/layout/title-bar"
import { StatusBar } from "@/layout/status-bar"
import { Dock } from "@/layout/dock"
import { TabContent, TabStrip, closeTabSafely } from "@/layout/workspace"
import { SettingsDialog } from "@/features/settings/settings-dialog"
import { VariablesHost } from "@/features/commands/commands-panel"
import { uploadLocal } from "@/features/files/ops"
import { FileOpsHost } from "@/features/files/file-ops"
import { openSession } from "@/features/servers/actions"
import { useBackendEvents } from "./backend"

function applyTheme(theme: string) {
  const dark = theme === "dark" || (theme === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches)
  document.documentElement.classList.toggle("dark", dark)
}

/** Persists open tabs and layout; terminals are restored as new sessions. */
function useWorkspacePersistence() {
  const tabs = useApp((s) => s.tabs)
  const active = useApp((s) => s.activeTab)
  const layout = useApp((s) => s.layout)
  React.useEffect(() => {
    const h = setTimeout(() => {
      const doc = JSON.stringify({
        v: 1,
        active,
        layout: { ...layout, focusMode: false },
        tabs: tabs.filter((t) => t.kind !== "welcome").map((t) => ({ ...t, dirty: false })),
      })
      void AppAPI.saveWorkspace(doc).catch(() => {})
    }, 800)
    return () => clearTimeout(h)
  }, [tabs, active, layout])
}

function restoreWorkspace(raw: string, enabled: boolean) {
  if (!raw) return
  try {
    const doc = JSON.parse(raw) as { active: string; layout: Record<string, unknown>; tabs: Tab[] }
    const servers = useApp.getState().servers
    const tabs = enabled
      ? (doc.tabs ?? [])
          .filter((t) => t.serverId === 0 || servers.some((s) => s.id === t.serverId))
          .map((t) => (t.kind === "session" && t.layout ? { ...t, layout: freshLayout(t.layout), activePane: undefined } : t))
      : []
    useApp.getState().restoreTabs(tabs, tabs.some((t) => t.id === doc.active) ? doc.active : (tabs[0]?.id ?? ""), doc.layout ?? {})
  } catch {
    /* ignore a damaged workspace document */
  }
}

/** Global keyboard shortcuts. Terminal-focused keys are filtered by the terminal itself. */
function useGlobalShortcuts(openSettings: () => void) {
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const st = useApp.getState()
      const sc = st.settings?.shortcuts ?? {}
      const inTerminal = !!(e.target as HTMLElement | null)?.closest?.(".xterm")
      if (matches(e, sc["tab.next"] ?? "Ctrl+Tab")) {
        e.preventDefault()
        return st.nextTab(1)
      }
      if (matches(e, sc["tab.prev"] ?? "Ctrl+Shift+Tab")) {
        e.preventDefault()
        return st.nextTab(-1)
      }
      // Inside a terminal Ctrl+T / Ctrl+W belong to the shell; Ctrl+Shift+T/W are the safe alternatives.
      const closeKey = matches(e, sc["tab.close"] ?? "Ctrl+W") && !inTerminal
      if (closeKey || (inTerminal && matches(e, "Ctrl+Shift+W"))) {
        e.preventDefault()
        if (st.activeTab) void closeTabSafely(st.activeTab)
        return
      }
      const newKey = matches(e, sc["tab.new"] ?? "Ctrl+T") && !inTerminal
      if (newKey || (inTerminal && matches(e, "Ctrl+Shift+T"))) {
        e.preventDefault()
        const tab = st.tabs.find((t) => t.id === st.activeTab)
        if (tab?.serverId) openSession(tab.serverId, { newTab: true })
        else st.setLayout({ sidebarOpen: true })
        return
      }
      if (matches(e, sc["app.sidebar"] ?? "Ctrl+B") && !inTerminal) {
        e.preventDefault()
        return st.setLayout({ sidebarOpen: !st.layout.sidebarOpen })
      }
      if (matches(e, sc["app.fullscreen"] ?? "F11")) {
        e.preventDefault()
        void rt.isFullscreen().then((f) => (f ? rt.unfullscreen() : rt.fullscreen()))
        st.setLayout({ focusMode: !st.layout.focusMode })
        return
      }
      if (matches(e, sc["app.commands"] ?? "Ctrl+Shift+P")) {
        e.preventDefault()
        return st.setLayout({ dockOpen: true, dockTab: "commands" })
      }
      if (e.key === "Escape" && st.layout.focusMode && !inTerminal) st.setLayout({ focusMode: false })
      if (matches(e, "Ctrl+,")) {
        e.preventDefault()
        openSettings()
      }
      // Block the WebView's own reload/print/find shortcuts.
      if ((e.ctrlKey && (e.code === "KeyR" || e.code === "KeyP" || e.code === "KeyJ")) || e.key === "F5") {
        if (!(e.target as HTMLElement | null)?.closest?.("[data-drop-server]") && !inTerminal) e.preventDefault()
      }
    }
    window.addEventListener("keydown", onKey)
    return () => window.removeEventListener("keydown", onKey)
  }, [openSettings])
}

/** Routes Windows Explorer drops to the file manager under the cursor. */
function useFileDrop() {
  const { t } = useTranslation()
  React.useEffect(() => {
    const prevent = (e: DragEvent) => {
      if (e.dataTransfer?.types.includes("Files")) e.preventDefault()
    }
    window.addEventListener("dragover", prevent)
    window.addEventListener("drop", prevent)
    rt.onFileDrop((x, y, paths) => {
      const el = document.elementFromPoint(x, y) as HTMLElement | null
      const zone = el?.closest<HTMLElement>("[data-drop-server]")
      if (!zone || !paths?.length) {
        toast({ kind: "info", title: t("files.dropHint") })
        return
      }
      const serverId = Number(zone.dataset.dropServer)
      const folder = el?.closest<HTMLElement>("[data-drop-dir]")?.dataset.dropDir ?? zone.dataset.dropDirDefault ?? ""
      if (!serverId || !folder) return
      void uploadLocal(serverId, paths, folder)
    })
    return () => {
      window.removeEventListener("dragover", prevent)
      window.removeEventListener("drop", prevent)
      rt.offFileDrop()
    }
  }, [t])
}

export function App() {
  const settings = useApp((s) => s.settings)
  const boot = useApp((s) => s.boot)
  const layout = useApp((s) => s.layout)
  const setLayout = useApp((s) => s.setLayout)
  const [settingsOpen, setSettingsOpen] = React.useState(false)
  const openSettings = React.useCallback(() => setSettingsOpen(true), [])
  const { t, i18n } = useTranslation()

  useBackendEvents()
  useGlobalShortcuts(openSettings)
  useFileDrop()
  useWorkspacePersistence()

  React.useEffect(() => {
    if (!settings) return
    applyLanguage(settings.language)
    applyTheme(settings.theme)
    document.documentElement.style.setProperty("--ui-size", `${settings.uiFontSize}px`)
    if (settings.theme !== "system") return
    const mq = window.matchMedia("(prefers-color-scheme: dark)")
    const fn = () => applyTheme("system")
    mq.addEventListener("change", fn)
    return () => mq.removeEventListener("change", fn)
  }, [settings])

  React.useEffect(() => {
    if (!boot) return
    restoreWorkspace(boot.workspace, boot.settings.app.restoreWorkspace)
    if (boot.restored) toast({ kind: "success", title: t("backup.applied") })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [boot])

  const dir = i18n.resolvedLanguage === "fa" ? "rtl" : "ltr"

  return (
    <DirectionProvider dir={dir}>
      <TooltipProvider delayDuration={350}>
        <div className="flex h-full flex-col">
          {!layout.focusMode && <TitleBar onSettings={openSettings} />}
          <div className="flex min-h-0 flex-1">
            {layout.sidebarOpen && !layout.focusMode && (
              <>
                <aside className="shrink-0" style={{ width: layout.sidebarWidth }}>
                  <Sidebar />
                </aside>
                <ResizeHandle axis="x" onDelta={(d) => setLayout({ sidebarWidth: Math.max(220, Math.min(520, useApp.getState().layout.sidebarWidth + d)) })} />
              </>
            )}
            <main className="flex min-w-0 flex-1 flex-col">
              <TabStrip />
              <TabContent />
              <Dock />
            </main>
          </div>
          {!layout.focusMode && <StatusBar />}
        </div>
        {settingsOpen && <SettingsDialog onClose={() => setSettingsOpen(false)} />}
        <PromptHost />
        <VariablesHost />
        <ConfirmHost />
        <FileOpsHost />
        <Toaster />
      </TooltipProvider>
    </DirectionProvider>
  )
}
