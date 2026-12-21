import * as React from "react"
import { ArchiveRestoreIcon, DatabaseBackupIcon, FileInputIcon, FileOutputIcon, FolderOpenIcon, RotateCcwIcon, Trash2Icon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI } from "@/lib/api"
import { fromEvent } from "@/lib/shortcuts"
import type { Settings } from "@/lib/types"
import { cn } from "@/lib/utils"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Field, Input, Segmented, Select, SwitchRow } from "@/components/ui/field"
import { Kbd } from "@/components/ui/misc"
import { confirm } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { MONO_FONTS, TERMINAL_THEMES } from "@/features/terminal/themes"
import { KnownHostsDialog } from "@/features/servers/manage"
import { CloudSettings } from "./cloud-settings"

type Section = "general" | "terminal" | "editor" | "connection" | "weak" | "transfers" | "monitor" | "notifications" | "shortcuts" | "security" | "cloud" | "backup" | "logs" | "about"
const SECTIONS: Section[] = ["general", "terminal", "editor", "connection", "weak", "transfers", "monitor", "notifications", "shortcuts", "security", "cloud", "backup", "logs", "about"]

const SPEEDS = [32, 64, 128, 256, 512, 1024, 2048]

export function SettingsDialog({ onClose, initial = "general" }: { onClose(): void; initial?: Section }) {
  const { t } = useTranslation()
  const current = useApp((s) => s.settings)
  const boot = useApp((s) => s.boot)
  const setSettings = useApp((s) => s.setSettings)
  const [draft, setDraft] = React.useState<Settings | null>(current)
  const [section, setSection] = React.useState<Section>(initial)
  const [saving, setSaving] = React.useState(false)
  const [known, setKnown] = React.useState(false)
  if (!draft) return null
  const dirty = JSON.stringify(draft) !== JSON.stringify(current)
  type G = keyof Settings
  const upd = <K extends G>(group: K, patch: Partial<Settings[K]>) => setDraft((d) => (d ? { ...d, [group]: { ...(d[group] as object), ...(patch as object) } } : d))
  const top = (patch: Partial<Settings>) => setDraft((d) => (d ? { ...d, ...patch } : d))

  const save = async () => {
    setSaving(true)
    try {
      const s = await AppAPI.saveSettings(draft)
      setSettings(s)
      setDraft(s)
      toast({ kind: "success", title: t("settings.saved") })
    } catch (e) {
      toastError(e)
    } finally {
      setSaving(false)
    }
  }

  const num = (v: string, fallback: number) => (Number.isFinite(Number(v)) && v !== "" ? Number(v) : fallback)
  const n = (label: string, value: number, onChange: (v: number) => void, help?: string, min?: number, max?: number) => (
    <Field label={label} help={help}>
      <Input ltr type="number" min={min} max={max} value={value} onChange={(e) => onChange(num(e.target.value, value))} className="w-40" />
    </Field>
  )

  const speedSelect = (mode: string, kb: number, onMode: (m: "unlimited" | "fixed" | "smart") => void, onKb: (k: number) => void) => (
    <div className="flex flex-wrap items-center gap-2">
      <Segmented
        value={mode as "unlimited" | "fixed" | "smart"}
        onChange={onMode}
        options={[
          { value: "unlimited", label: t("limiter.unlimited") },
          { value: "fixed", label: t("limiter.fixed") },
          { value: "smart", label: t("limiter.smart") },
        ]}
      />
      {mode === "fixed" && (
        <>
          <Select value={SPEEDS.includes(kb) ? kb : 0} onChange={(e) => Number(e.target.value) && onKb(Number(e.target.value))} className="w-32">
            {SPEEDS.map((s) => (
              <option key={s} value={s}>
                {s >= 1024 ? `${s / 1024} MB/s` : `${s} KB/s`}
              </option>
            ))}
            <option value={0}>{t("limiter.custom")}</option>
          </Select>
          <Input ltr type="number" min={8} value={kb} onChange={(e) => onKb(num(e.target.value, kb))} className="w-28" />
          <span className="text-xs text-ink-3">KB/s</span>
        </>
      )}
    </div>
  )

  let body: React.ReactNode = null
  switch (section) {
    case "general":
      body = (
        <>
          <Field label={t("settings.language")}>
            <Segmented value={draft.language} onChange={(v) => top({ language: v })} options={[{ value: "fa", label: "فارسی" }, { value: "en", label: "English" }]} />
          </Field>
          <Field label={t("settings.theme")}>
            <Segmented value={draft.theme} onChange={(v) => top({ theme: v })} options={[{ value: "dark", label: t("settings.themeDark") }, { value: "light", label: t("settings.themeLight") }, { value: "system", label: t("settings.themeSystem") }]} />
          </Field>
          {n(t("settings.uiFontSize"), draft.uiFontSize, (v) => top({ uiFontSize: v }), undefined, 12, 20)}
          <SwitchRow label={t("settings.restoreWorkspace")} help={t("settings.restoreWorkspaceHelp")} checked={draft.app.restoreWorkspace} onCheckedChange={(v) => upd("app", { restoreWorkspace: v })} />
          <SwitchRow label={t("settings.minimizeToTray")} checked={draft.app.minimizeToTray} onCheckedChange={(v) => upd("app", { minimizeToTray: v })} />
          <SwitchRow label={t("settings.closeToTray")} help={t("settings.trayHelp")} checked={draft.app.closeToTray} onCheckedChange={(v) => upd("app", { closeToTray: v })} />
          <SwitchRow label={t("settings.confirmOnExit")} checked={draft.app.confirmOnExit} onCheckedChange={(v) => upd("app", { confirmOnExit: v })} />
          <SwitchRow label={t("settings.showHidden")} checked={draft.app.showHidden} onCheckedChange={(v) => upd("app", { showHidden: v })} />
        </>
      )
      break
    case "terminal":
      body = (
        <>
          <Field label={t("settings.termFont")} help={t("settings.termFontHelp")}>
            <div className="flex gap-2">
              <Input ltr value={draft.terminal.fontFamily} onChange={(e) => upd("terminal", { fontFamily: e.target.value })} />
              <Select value="" onChange={(e) => e.target.value && upd("terminal", { fontFamily: `${e.target.value}, Consolas, monospace` })} className="w-44">
                <option value="">{t("settings.pickFont")}</option>
                {MONO_FONTS.map((f) => (
                  <option key={f} value={f}>
                    {f}
                  </option>
                ))}
              </Select>
            </div>
          </Field>
          <div className="grid grid-cols-3 gap-3">
            {n(t("settings.fontSize"), draft.terminal.fontSize, (v) => upd("terminal", { fontSize: v }), undefined, 8, 36)}
            <Field label={t("settings.lineHeight")}>
              <Input ltr type="number" step={0.05} value={draft.terminal.lineHeight} onChange={(e) => upd("terminal", { lineHeight: num(e.target.value, 1.15) })} className="w-40" />
            </Field>
            {n(t("settings.scrollback"), draft.terminal.scrollback, (v) => upd("terminal", { scrollback: v }), undefined, 500, 200000)}
          </div>
          <Field label={t("settings.colorScheme")}>
            <Select value={draft.terminal.colorScheme} onChange={(e) => upd("terminal", { colorScheme: e.target.value })} className="w-56">
              {Object.entries(TERMINAL_THEMES).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("settings.cursor")}>
            <Segmented value={draft.terminal.cursorStyle} onChange={(v) => upd("terminal", { cursorStyle: v })} options={[{ value: "block", label: t("settings.cursorBlock") }, { value: "bar", label: t("settings.cursorBar") }, { value: "underline", label: t("settings.cursorUnderline") }]} />
          </Field>
          <SwitchRow label={t("settings.cursorBlink")} checked={draft.terminal.cursorBlink} onCheckedChange={(v) => upd("terminal", { cursorBlink: v })} />
          <SwitchRow label={t("settings.copyOnSelect")} checked={draft.terminal.copyOnSelect} onCheckedChange={(v) => upd("terminal", { copyOnSelect: v })} />
          <SwitchRow label={t("settings.rightClickPaste")} help={t("settings.rightClickPasteHelp")} checked={draft.terminal.rightClickPaste} onCheckedChange={(v) => upd("terminal", { rightClickPaste: v })} />
          <SwitchRow label={t("settings.bracketedPaste")} help={t("settings.bracketedPasteHelp")} checked={draft.terminal.bracketedPaste} onCheckedChange={(v) => upd("terminal", { bracketedPaste: v })} />
          <SwitchRow label={t("settings.multilineWarn")} checked={draft.terminal.multilinePasteWarn} onCheckedChange={(v) => upd("terminal", { multilinePasteWarn: v })} />
          <SwitchRow label={t("settings.webgl")} help={t("settings.webglHelp")} checked={draft.terminal.webgl} onCheckedChange={(v) => upd("terminal", { webgl: v })} />
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("settings.termType")}>
              <Select value={draft.terminal.termType} onChange={(e) => upd("terminal", { termType: e.target.value })}>
                {["xterm-256color", "xterm", "screen-256color", "tmux-256color", "vt100"].map((x) => (
                  <option key={x}>{x}</option>
                ))}
              </Select>
            </Field>
            <Field label={t("server.persist")} help={t("server.persistHelp")}>
              <Select value={draft.terminal.persistSession} onChange={(e) => upd("terminal", { persistSession: e.target.value as Settings["terminal"]["persistSession"] })}>
                <option value="">{t("settings.persistNone")}</option>
                <option value="tmux">tmux</option>
                <option value="screen">screen</option>
              </Select>
            </Field>
          </div>
        </>
      )
      break
    case "editor":
      body = (
        <>
          <Field label={t("settings.editorFont")}>
            <Input ltr value={draft.editor.fontFamily} onChange={(e) => upd("editor", { fontFamily: e.target.value })} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            {n(t("settings.fontSize"), draft.editor.fontSize, (v) => upd("editor", { fontSize: v }), undefined, 8, 36)}
            {n(t("settings.maxFileMB"), draft.editor.maxFileMB, (v) => upd("editor", { maxFileMB: v }), t("settings.maxFileMBHelp"), 1, 100)}
          </div>
          <SwitchRow label={t("editor.wordWrap")} checked={draft.editor.wordWrap} onCheckedChange={(v) => upd("editor", { wordWrap: v })} />
          <SwitchRow label={t("settings.minimap")} checked={draft.editor.minimap} onCheckedChange={(v) => upd("editor", { minimap: v })} />
          <SwitchRow label={t("settings.backupOnSave")} help={t("settings.backupOnSaveHelp")} checked={draft.editor.backupOnSave} onCheckedChange={(v) => upd("editor", { backupOnSave: v })} />
        </>
      )
      break
    case "connection":
      body = (
        <>
          <div className="grid grid-cols-2 gap-3">
            {n(t("settings.connectTimeout"), draft.network.connectTimeoutSec, (v) => upd("network", { connectTimeoutSec: v }), t("settings.seconds"), 5, 300)}
            {n(t("settings.authTimeout"), draft.network.authTimeoutSec, (v) => upd("network", { authTimeoutSec: v }), t("settings.seconds"), 10, 600)}
            {n(t("settings.keepAlive"), draft.network.keepAliveSec, (v) => upd("network", { keepAliveSec: v }), t("settings.keepAliveHelp"), 5, 600)}
            {n(t("settings.keepAliveMax"), draft.network.keepAliveMax, (v) => upd("network", { keepAliveMax: v }), t("settings.keepAliveMaxHelp"), 1, 30)}
            {n(t("settings.tcpKeepAlive"), draft.network.tcpKeepAliveSec, (v) => upd("network", { tcpKeepAliveSec: v }), t("settings.seconds"), 5, 600)}
            {n(t("settings.sftpTimeout"), draft.network.sftpTimeoutSec, (v) => upd("network", { sftpTimeoutSec: v }), t("settings.sftpTimeoutHelp"), 10, 900)}
          </div>
          <SwitchRow label={t("settings.autoReconnect")} help={t("settings.autoReconnectHelp")} checked={draft.network.autoReconnect} onCheckedChange={(v) => upd("network", { autoReconnect: v })} />
          <div className="grid grid-cols-3 gap-3">
            {n(t("settings.reconnectAttempts"), draft.network.reconnectMaxAttempts, (v) => upd("network", { reconnectMaxAttempts: v }), t("settings.zeroUnlimited"), 0, 1000)}
            {n(t("settings.reconnectBase"), draft.network.reconnectBaseSec, (v) => upd("network", { reconnectBaseSec: v }), t("settings.seconds"), 1, 60)}
            {n(t("settings.reconnectMax"), draft.network.reconnectMaxSec, (v) => upd("network", { reconnectMaxSec: v }), t("settings.seconds"), 1, 900)}
          </div>
          <div className="grid grid-cols-2 gap-3">
            {n(t("settings.maxConns"), draft.network.maxConnsPerServer, (v) => upd("network", { maxConnsPerServer: v }), t("settings.maxConnsHelp"), 2, 16)}
            {n(t("settings.idleClose"), draft.network.idleCloseSec, (v) => upd("network", { idleCloseSec: v }), t("settings.seconds"), 30, 3600)}
          </div>
          <Button className="justify-self-start" onClick={() => setKnown(true)}>
            {t("sidebar.knownHosts")}
          </Button>
        </>
      )
      break
    case "weak":
      body = (
        <>
          <p className="rounded-[10px] border border-line bg-panel-2 px-3 py-2.5 text-[0.8125rem] leading-relaxed text-ink-2">{t("settings.weakIntro")}</p>
          <SwitchRow label={t("limiter.weakMode")} help={t("settings.weakHelp")} checked={draft.network.weakMode} onCheckedChange={(v) => upd("network", { weakMode: v })} />
          <SwitchRow label={t("settings.adaptiveWeak")} help={t("settings.adaptiveWeakHelp")} checked={draft.network.adaptiveWeak} onCheckedChange={(v) => upd("network", { adaptiveWeak: v })} />
          <Field label={t("limiter.upload")}>{speedSelect(draft.transfer.uploadMode, draft.transfer.uploadLimitKB, (m) => upd("transfer", { uploadMode: m }), (k) => upd("transfer", { uploadLimitKB: k }))}</Field>
          <Field label={t("limiter.download")}>{speedSelect(draft.transfer.downloadMode, draft.transfer.downloadLimitKB, (m) => upd("transfer", { downloadMode: m }), (k) => upd("transfer", { downloadLimitKB: k }))}</Field>
          <p className="text-xs leading-relaxed text-ink-3">{t("settings.smartHelp")}</p>
          {n(t("settings.reserve"), draft.transfer.reservePercent, (v) => upd("transfer", { reservePercent: v }), t("settings.reserveHelp"), 0, 80)}
          <SwitchRow label={t("settings.terminalPriority")} help={t("settings.terminalPriorityHelp")} checked={draft.transfer.terminalPriority} onCheckedChange={(v) => upd("transfer", { terminalPriority: v })} />
          <SwitchRow label={t("settings.pauseMonitorWeak")} checked={draft.monitor.pauseInWeak} onCheckedChange={(v) => upd("monitor", { pauseInWeak: v })} />
        </>
      )
      break
    case "transfers":
      body = (
        <>
          <div className="grid grid-cols-2 gap-3">
            {n(t("settings.maxConcurrent"), draft.transfer.maxConcurrent, (v) => upd("transfer", { maxConcurrent: v }), t("settings.maxConcurrentHelp"), 1, 8)}
            {n(t("settings.chunk"), draft.transfer.chunkKB, (v) => upd("transfer", { chunkKB: v }), "KB", 16, 4096)}
            {n(t("settings.pipeline"), draft.transfer.pipelineDepth, (v) => upd("transfer", { pipelineDepth: v }), t("settings.pipelineHelp"), 1, 128)}
            {n(t("settings.stallTimeout"), draft.transfer.stallTimeoutSec, (v) => upd("transfer", { stallTimeoutSec: v }), t("settings.stallTimeoutHelp"), 20, 1800)}
            {n(t("settings.maxRetries"), draft.transfer.maxRetries, (v) => upd("transfer", { maxRetries: v }), t("settings.maxRetriesHelp"), 0, 10000)}
            {n(t("settings.resumeVerify"), draft.transfer.resumeVerifyKB, (v) => upd("transfer", { resumeVerifyKB: v }), t("settings.resumeVerifyHelp"), 0, 4096)}
          </div>
          <Field label={t("settings.conflict")}>
            <Select value={draft.transfer.conflictPolicy} onChange={(e) => upd("transfer", { conflictPolicy: e.target.value as Settings["transfer"]["conflictPolicy"] })} className="w-56">
              <option value="ask">{t("settings.conflictAsk")}</option>
              <option value="rename">{t("conflict.rename")}</option>
              <option value="overwrite">{t("conflict.overwrite")}</option>
              <option value="skip">{t("conflict.skip")}</option>
            </Select>
          </Field>
          <Field label={t("settings.downloadDir")} help={t("settings.downloadDirHelp")}>
            <div className="flex gap-2">
              <Input ltr value={draft.transfer.defaultDownloadDir} onChange={(e) => upd("transfer", { defaultDownloadDir: e.target.value })} />
              <Button
                size="sm"
                onClick={async () => {
                  const d = await AppAPI.pickFolder(t("settings.downloadDir"))
                  if (d) upd("transfer", { defaultDownloadDir: d })
                }}
              >
                <FolderOpenIcon /> {t("common.browse")}
              </Button>
            </div>
          </Field>
          <SwitchRow label={t("settings.verifySha")} help={t("settings.verifyShaHelp")} checked={draft.transfer.verifySha256} onCheckedChange={(v) => upd("transfer", { verifySha256: v })} />
          <SwitchRow label={t("settings.autoResume")} help={t("settings.autoResumeHelp")} checked={draft.transfer.autoResumeOnStart} onCheckedChange={(v) => upd("transfer", { autoResumeOnStart: v })} />
        </>
      )
      break
    case "monitor":
      body = (
        <div className="grid grid-cols-2 gap-3">
          {n(t("settings.monitorInterval"), draft.monitor.intervalSec, (v) => upd("monitor", { intervalSec: v }), t("settings.seconds"), 1, 300)}
          {n(t("settings.monitorWeakInterval"), draft.monitor.weakIntervalSec, (v) => upd("monitor", { weakIntervalSec: v }), t("settings.seconds"), 2, 900)}
        </div>
      )
      break
    case "notifications":
      body = (
        <>
          <SwitchRow label={t("settings.notifyComplete")} checked={draft.notifications.transferComplete} onCheckedChange={(v) => upd("notifications", { transferComplete: v })} />
          <SwitchRow label={t("settings.notifyFailed")} checked={draft.notifications.transferFailed} onCheckedChange={(v) => upd("notifications", { transferFailed: v })} />
          <SwitchRow label={t("settings.notifyDisconnect")} checked={draft.notifications.disconnect} onCheckedChange={(v) => upd("notifications", { disconnect: v })} />
          <SwitchRow label={t("settings.notifyReconnect")} checked={draft.notifications.reconnect} onCheckedChange={(v) => upd("notifications", { reconnect: v })} />
        </>
      )
      break
    case "shortcuts":
      body = (
        <>
          <p className="text-xs leading-relaxed text-ink-3">{t("settings.shortcutsHelp")}</p>
          <div className="divide-y divide-line rounded-[10px] border border-line">
            {Object.keys(draft.shortcuts)
              .sort()
              .map((k) => (
                <ShortcutRow key={k} name={k} value={draft.shortcuts[k]} onChange={(v) => setDraft((d) => (d ? { ...d, shortcuts: { ...d.shortcuts, [k]: v } } : d))} />
              ))}
          </div>
        </>
      )
      break
    case "security":
      body = (
        <>
          <p className="rounded-[10px] border border-line bg-panel-2 px-3 py-2.5 text-[0.8125rem] leading-relaxed text-ink-2">{t("settings.securityIntro")}</p>
          <SwitchRow label={t("settings.confirmDestructive")} help={t("settings.confirmDestructiveHelp")} checked={draft.security.confirmDestructive} onCheckedChange={(v) => upd("security", { confirmDestructive: v })} />
          <SwitchRow label={t("settings.confirmDelete")} checked={draft.security.confirmDelete} onCheckedChange={(v) => upd("security", { confirmDelete: v })} />
          <SwitchRow label={t("settings.confirmMultiline")} checked={draft.security.confirmMultiline} onCheckedChange={(v) => upd("security", { confirmMultiline: v })} />
        </>
      )
      break
    case "cloud":
      body = <CloudSettings />
      break
    case "backup":
      body = <BackupSection />
      break
    case "logs":
      body = (
        <>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("settings.logLevel")}>
              <Select value={draft.logs.level} onChange={(e) => upd("logs", { level: e.target.value })}>
                {["debug", "info", "warn", "error"].map((l) => (
                  <option key={l}>{l}</option>
                ))}
              </Select>
            </Field>
            {n(t("settings.logKeepDays"), draft.logs.keepDays, (v) => upd("logs", { keepDays: v }), undefined, 1, 365)}
          </div>
          <LogsSection />
        </>
      )
      break
    case "about":
      body = (
        <dl className="grid grid-cols-[140px_1fr] gap-y-2 text-[0.8125rem]">
          <dt className="text-ink-3">{t("settings.version")}</dt>
          <dd className="num">RX SSH {boot?.version}</dd>
          <dt className="text-ink-3">{t("settings.dataFolder")}</dt>
          <dd><bdi dir="ltr" className="font-mono text-xs selectable">{boot?.paths.root}</bdi></dd>
          <dt className="text-ink-3">{t("settings.mode")}</dt>
          <dd>{boot?.portable ? t("settings.portable") : t("settings.installed")}</dd>
          <dt className="text-ink-3">{t("settings.schema")}</dt>
          <dd className="num">{boot?.schema}</dd>
        </dl>
      )
      break
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="xl" className="h-[min(760px,calc(100vh-64px))]">
        <DialogHeader title={t("settings.title")} />
        <div className="flex min-h-0 flex-1">
          <nav className="w-48 shrink-0 overflow-y-auto border-e border-line p-2">
            {SECTIONS.map((s) => (
              <button key={s} type="button" onClick={() => setSection(s)} className={cn("flex h-8 w-full items-center rounded-[8px] px-2.5 text-[0.8125rem] text-ink-2 hover:bg-panel-2", section === s && "bg-panel-3 text-ink")}>
                {t(`settings.section.${s}`)}
              </button>
            ))}
          </nav>
          <div className="grid min-w-0 flex-1 content-start gap-3.5 overflow-y-auto px-6 py-5">{body}</div>
        </div>
        <DialogFooter>
          <Button
            variant="ghost"
            className="me-auto"
            onClick={async () => {
              if (!(await confirm({ title: t("settings.resetTitle"), description: t("settings.resetBody"), danger: true, confirmLabel: t("settings.reset") }))) return
              try {
                const s = await AppAPI.resetSettings()
                setSettings(s)
                setDraft(s)
              } catch (e) {
                toastError(e)
              }
            }}
          >
            <RotateCcwIcon /> {t("settings.reset")}
          </Button>
          <Button variant="ghost" onClick={onClose}>
            {t("common.close")}
          </Button>
          <Button variant="primary" disabled={!dirty || saving} onClick={() => void save()}>
            {t("common.save")}
          </Button>
        </DialogFooter>
        {known && <KnownHostsDialog onClose={() => setKnown(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function ShortcutRow({ name, value, onChange }: { name: string; value: string; onChange(v: string): void }) {
  const { t } = useTranslation()
  const [rec, setRec] = React.useState(false)
  return (
    <div className="flex items-center gap-3 px-3 py-2 text-[0.8125rem]">
      <span className="flex-1">{t(`shortcuts.${name}`)}</span>
      <button
        type="button"
        onClick={() => setRec(true)}
        onBlur={() => setRec(false)}
        onKeyDown={(e) => {
          if (!rec) return
          e.preventDefault()
          e.stopPropagation()
          if (e.key === "Escape") return setRec(false)
          const spec = fromEvent(e.nativeEvent)
          if (spec && !["Ctrl", "Shift", "Alt", "Ctrl+Shift", "Ctrl+Alt"].includes(spec)) {
            onChange(spec)
            setRec(false)
          }
        }}
        className={cn("min-w-32 rounded-full border px-3 py-1 text-xs", rec ? "border-ink text-ink" : "border-line-2 text-ink-2")}
      >
        {rec ? t("settings.pressKeys") : <Kbd>{value}</Kbd>}
      </button>
    </div>
  )
}

function BackupSection() {
  const { t } = useTranslation()
  const run = async (fn: () => Promise<unknown>, ok: string) => {
    try {
      await fn()
      toast({ kind: "success", title: ok })
    } catch (e) {
      toastError(e)
    }
  }
  return (
    <>
      <p className="text-[0.8125rem] leading-relaxed text-ink-2">{t("backup.intro")}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          onClick={async () => {
            const p = await AppAPI.pickSaveFile(t("backup.create"), `rxssh-backup-${new Date().toISOString().slice(0, 10)}.db`, [{ name: "RX SSH backup", pattern: "*.db" }])
            if (p) void run(() => AppAPI.backupCreate(p), t("backup.created"))
          }}
        >
          <DatabaseBackupIcon /> {t("backup.create")}
        </Button>
        <Button
          onClick={async () => {
            const p = await AppAPI.pickFile(t("backup.restore"), [{ name: "RX SSH backup", pattern: "*.db" }])
            if (!p) return
            if (!(await confirm({ title: t("backup.restoreTitle"), description: t("backup.restoreBody"), danger: true, confirmLabel: t("backup.restore") }))) return
            void run(() => AppAPI.backupRestore(p), t("backup.staged"))
          }}
        >
          <ArchiveRestoreIcon /> {t("backup.restore")}
        </Button>
        <Button onClick={() => void AppAPI.openFolder("backups")}>
          <FolderOpenIcon /> {t("backup.openFolder")}
        </Button>
      </div>
      <p className="text-xs leading-relaxed text-ink-3">{t("backup.dpapiNote")}</p>
      <div className="mt-2 flex flex-wrap gap-2">
        <Button
          onClick={async () => {
            const p = await AppAPI.pickSaveFile(t("backup.exportSettings"), "rxssh-settings.json", [{ name: "JSON", pattern: "*.json" }])
            if (p) void run(() => AppAPI.exportSettings(p), t("backup.settingsExported"))
          }}
        >
          <FileOutputIcon /> {t("backup.exportSettings")}
        </Button>
        <Button
          onClick={async () => {
            const p = await AppAPI.pickFile(t("backup.importSettings"), [{ name: "JSON", pattern: "*.json" }])
            if (p)
              void run(async () => {
                const s = await AppAPI.importSettings(p)
                useApp.getState().setSettings(s)
              }, t("backup.settingsImported"))
          }}
        >
          <FileInputIcon /> {t("backup.importSettings")}
        </Button>
      </div>
    </>
  )
}

function LogsSection() {
  const { t } = useTranslation()
  const [text, setText] = React.useState("")
  const load = React.useCallback(() => {
    AppAPI.logsTail(400).then(setText).catch(() => setText(""))
  }, [])
  React.useEffect(load, [load])
  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={load}>
          {t("files.refresh")}
        </Button>
        <Button size="sm" onClick={() => void AppAPI.openFolder("logs")}>
          <FolderOpenIcon /> {t("settings.openLogs")}
        </Button>
        <Button
          size="sm"
          variant="danger"
          onClick={async () => {
            if (await confirm({ title: t("settings.clearLogs"), danger: true, confirmLabel: t("common.clear") })) {
              await AppAPI.logsClear().catch(toastError)
              load()
            }
          }}
        >
          <Trash2Icon /> {t("settings.clearLogs")}
        </Button>
      </div>
      <pre dir="ltr" className="h-72 overflow-auto rounded-[10px] border border-line bg-panel-2 p-2.5 font-mono text-[11px] leading-relaxed whitespace-pre-wrap text-ink-2 selectable">
        {text}
      </pre>
      <p className="text-xs text-ink-3">{t("settings.logsPrivacy")}</p>
    </>
  )
}
