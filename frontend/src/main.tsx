import { createRoot } from "react-dom/client"
import "./index.css"
import i18n, { applyLanguage } from "./i18n"
import { AppAPI, ServersAPI } from "./lib/api"
import { hasRuntime } from "./lib/wails"
import { useApp } from "./store/app"
import { App } from "./app/App"

function Fatal({ message }: { message: string }) {
  return (
    <div className="flex h-full items-center justify-center p-8">
      <div className="max-w-md rounded-[14px] border border-line bg-panel p-6">
        <p className="text-base font-semibold">{i18n.t("boot.failed")}</p>
        <pre dir="ltr" className="mt-3 font-mono text-xs whitespace-pre-wrap text-ink-3 selectable">
          {message}
        </pre>
      </div>
    </div>
  )
}

async function waitForRuntime(timeoutMs = 8000) {
  const start = Date.now()
  while (!hasRuntime()) {
    if (Date.now() - start > timeoutMs) throw new Error("Wails runtime not available")
    await new Promise((r) => setTimeout(r, 25))
  }
}

async function start() {
  const root = createRoot(document.getElementById("root") as HTMLElement)
  try {
    await waitForRuntime()
    const boot = await AppAPI.bootstrap()
    applyLanguage(boot.settings.language)
    document.documentElement.classList.toggle("dark", boot.settings.theme !== "light")
    const [servers, groups] = await Promise.all([ServersAPI.list(), ServersAPI.groups()])
    const st = useApp.getState()
    st.setServers(servers ?? [])
    st.setGroups(groups ?? [])
    st.setBoot(boot)
    // No StrictMode: its double-invoked effects would open and close each
    // live SSH terminal twice in development.
    root.render(<App />)
  } catch (e) {
    root.render(<Fatal message={e instanceof Error ? e.message : String(e)} />)
  }
}

void start()
