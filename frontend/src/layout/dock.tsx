import { ChevronDownIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { useApp, type DockTab } from "@/store/app"
import { activeCount, useTransfers } from "@/store/transfers"
import { Button } from "@/components/ui/button"
import { Badge, Tabs } from "@/components/ui/misc"
import { ResizeHandle } from "@/components/split"
import { TransfersPanel } from "@/features/transfers/transfers-panel"
import { CommandHistoryPanel, CommandsPanel } from "@/features/commands/commands-panel"

/** Bottom dock: transfers queue and saved commands. */
export function Dock() {
  const { t } = useTranslation()
  const layout = useApp((s) => s.layout)
  const setLayout = useApp((s) => s.setLayout)
  const items = useTransfers((s) => s.items)
  const n = activeCount(items)
  if (!layout.dockOpen || layout.focusMode) return null
  return (
    <>
      <ResizeHandle axis="y" onDelta={(d) => setLayout({ dockHeight: Math.max(140, Math.min(window.innerHeight - 220, useApp.getState().layout.dockHeight - d)) })} />
      <div className="flex shrink-0 flex-col bg-panel" style={{ height: layout.dockHeight }}>
        <Tabs<DockTab>
          value={layout.dockTab}
          onChange={(v) => setLayout({ dockTab: v })}
          items={[
            { value: "transfers", label: t("dock.transfers"), badge: n > 0 ? <Badge tone="solid">{n}</Badge> : undefined },
            { value: "commands", label: t("dock.commands") },
            { value: "history", label: t("dock.history") },
          ]}
          end={
            <Button size="icon-xs" variant="ghost" onClick={() => setLayout({ dockOpen: false })} aria-label={t("dock.hide")}>
              <ChevronDownIcon />
            </Button>
          }
        />
        <div className="min-h-0 flex-1">
          {layout.dockTab === "transfers" && <TransfersPanel />}
          {layout.dockTab === "commands" && <CommandsPanel />}
          {layout.dockTab === "history" && <CommandHistoryPanel />}
        </div>
      </div>
    </>
  )
}
