import * as React from "react"
import { LoaderIcon, RefreshCwIcon, SaveIcon, WrapTextIcon, ZoomInIcon, ZoomOutIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import type * as Monaco from "monaco-editor"
import { EditorAPI } from "@/lib/api"
import { errorCode, errorMessage, parseError } from "@/lib/errors"
import { bytes } from "@/lib/format"
import * as P from "@/lib/path"
import type { EditorDocument } from "@/lib/types"
import { cn } from "@/lib/utils"
import { useApp, type Tab } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Segmented, Select } from "@/components/ui/field"
import { Badge, EmptyState, Ltr, Skeleton, Tip } from "@/components/ui/misc"
import { confirm, confirmEx } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"

const LANGS = ["plaintext", "json", "yaml", "xml", "toml", "ini", "dotenv", "shell", "go", "python", "javascript", "typescript", "html", "css", "scss", "markdown", "sql", "php", "dockerfile", "nginx", "lua", "rust", "java", "c", "cpp", "powershell"]

// Unsaved-change registry so the tab bar can ask before closing.
const dirtyTabs = new Set<string>()
export function isTabDirty(id: string) {
  return dirtyTabs.has(id)
}
const saveHandlers = new Map<string, () => Promise<boolean>>()
export function saveTab(id: string): Promise<boolean> {
  return saveHandlers.get(id)?.() ?? Promise.resolve(true)
}

export function EditorTab({ tab, visible }: { tab: Tab; visible: boolean }) {
  const { t } = useTranslation()
  const settings = useApp((s) => s.settings)
  const updateTab = useApp((s) => s.updateTab)
  const hostRef = React.useRef<HTMLDivElement>(null)
  const editorRef = React.useRef<Monaco.editor.IStandaloneCodeEditor | null>(null)
  const monacoRef = React.useRef<typeof Monaco | null>(null)
  const docRef = React.useRef<EditorDocument | null>(null)
  const [doc, setDoc] = React.useState<EditorDocument | null>(null)
  const [error, setError] = React.useState<unknown>(null)
  const [dirty, setDirty] = React.useState(false)
  const [saving, setSaving] = React.useState(false)
  const [wrap, setWrap] = React.useState(settings?.editor.wordWrap ?? false)
  const [fontSize, setFontSize] = React.useState(settings?.editor.fontSize ?? 14)
  const [lang, setLang] = React.useState("plaintext")
  const [conflict, setConflict] = React.useState<{ remote: string; remoteHash: string; remoteMtime: number } | null>(null)
  const [cursor, setCursor] = React.useState({ line: 1, col: 1 })
  const serverId = tab.serverId
  const path = tab.path ?? ""
  const html = P.isHtml(path)
  const [view, setView] = React.useState<"code" | "split" | "preview">(html && tab.preview ? "preview" : "code")
  const [previewSrc, setPreviewSrc] = React.useState("")
  const [previewKey, setPreviewKey] = React.useState(0)

  const load = React.useCallback(
    async (force = false) => {
      setError(null)
      try {
        const d = await EditorAPI.open(serverId, path, force)
        docRef.current = d
        setDoc(d)
        setLang(d.language)
        const ed = editorRef.current
        const m = monacoRef.current
        if (ed && m) {
          const model = ed.getModel()
          if (model) {
            model.setValue(d.content)
            m.editor.setModelLanguage(model, d.language)
            model.setEOL(d.eol === "crlf" ? m.editor.EndOfLineSequence.CRLF : m.editor.EndOfLineSequence.LF)
          }
          ed.updateOptions({ readOnly: d.readOnly })
        }
        setDirty(false)
      } catch (e) {
        if (errorCode(e) === "too_large") {
          const ok = await confirm({ title: t("editor.tooLargeTitle"), description: t("editor.tooLargeBody", { size: bytes(Number(parseError(e).params.size ?? 0)) }), confirmLabel: t("editor.openAnyway") })
          if (ok) return load(true)
        }
        setError(e)
      }
    },
    [serverId, path, t],
  )

  const save = React.useCallback(
    async (force = false): Promise<boolean> => {
      const ed = editorRef.current
      const d = docRef.current
      if (!ed || !d) return false
      if (d.readOnly) {
        toast({ kind: "warning", title: t("editor.readOnly") })
        return false
      }
      setSaving(true)
      try {
        const content = ed.getValue()
        const res = await EditorAPI.save({ serverId, path, content, baseHash: d.hash, baseMtime: d.modTime, force, backup: settings?.editor.backupOnSave ?? false, bom: d.bom })
        docRef.current = { ...d, hash: res.hash, modTime: res.modTime, size: res.size, content }
        setDoc(docRef.current)
        setDirty(false)
        toast({ kind: "success", title: t("editor.saved"), description: res.backup ? t("editor.backupAt", { path: res.backup }) : undefined })
        return true
      } catch (e) {
        if (errorCode(e) === "conflict") {
          const p = parseError(e).params
          setConflict({ remote: p.remoteContent ?? "", remoteHash: p.remoteHash ?? "", remoteMtime: Number(p.remoteMtime ?? 0) })
        } else toastError(e)
        return false
      } finally {
        setSaving(false)
      }
    },
    [serverId, path, settings, t],
  )

  // create editor
  React.useEffect(() => {
    let disposed = false
    let ed: Monaco.editor.IStandaloneCodeEditor | null = null
    void (async () => {
      const mod = await import("./monaco")
      const monaco = mod.setupMonaco()
      if (disposed || !hostRef.current) return
      monacoRef.current = monaco
      const dark = document.documentElement.classList.contains("dark")
      ed = monaco.editor.create(hostRef.current, {
        value: "",
        language: "plaintext",
        theme: dark ? "rx-dark" : "rx-light",
        automaticLayout: true,
        fontFamily: settings?.editor.fontFamily,
        fontSize,
        wordWrap: wrap ? "on" : "off",
        minimap: { enabled: settings?.editor.minimap ?? true },
        lineNumbers: "on",
        renderWhitespace: "selection",
        scrollBeyondLastLine: false,
        smoothScrolling: false,
        tabSize: 4,
        unicodeHighlight: { ambiguousCharacters: false },
        largeFileOptimizations: true,
        contextmenu: true,
      })
      editorRef.current = ed
      ed.onDidChangeModelContent(() => {
        const d = docRef.current
        if (!d) return
        setDirty(ed?.getValue() !== d.content)
      })
      ed.onDidChangeCursorPosition((e) => setCursor({ line: e.position.lineNumber, col: e.position.column }))
      ed.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => void save())
      await load()
    })()
    return () => {
      disposed = true
      ed?.getModel()?.dispose()
      ed?.dispose()
      editorRef.current = null
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverId, path])

  React.useEffect(() => {
    editorRef.current?.updateOptions({ wordWrap: wrap ? "on" : "off", fontSize })
  }, [wrap, fontSize])

  React.useEffect(() => {
    const m = monacoRef.current
    const model = editorRef.current?.getModel()
    if (m && model) m.editor.setModelLanguage(model, lang)
  }, [lang])

  React.useEffect(() => {
    if (visible) setTimeout(() => editorRef.current?.layout(), 0)
  }, [visible, view])

  // HTML preview follows the editor content (unsaved edits included).
  React.useEffect(() => {
    if (!html || view === "code") return
    const ed = editorRef.current
    const update = () => setPreviewSrc(ed?.getValue() ?? docRef.current?.content ?? "")
    update()
    if (!ed) return
    let h: ReturnType<typeof setTimeout> | undefined
    const sub = ed.onDidChangeModelContent(() => {
      clearTimeout(h)
      h = setTimeout(update, 400)
    })
    return () => {
      clearTimeout(h)
      sub.dispose()
    }
  }, [html, view, doc])

  React.useEffect(() => {
    if (dirty) dirtyTabs.add(tab.id)
    else dirtyTabs.delete(tab.id)
    updateTab(tab.id, { dirty })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dirty, tab.id])

  React.useEffect(() => {
    saveHandlers.set(tab.id, () => save())
    return () => {
      saveHandlers.delete(tab.id)
      dirtyTabs.delete(tab.id)
    }
  }, [tab.id, save])

  // External change check when the tab becomes visible.
  React.useEffect(() => {
    if (!visible || !docRef.current) return
    EditorAPI.stat(serverId, path)
      .then(async (st) => {
        const d = docRef.current
        if (!d || st.modTime === d.modTime) return
        if (!dirty) {
          const r = await confirmEx({ title: t("editor.changedTitle"), description: t("editor.changedBody"), confirmLabel: t("editor.reload") })
          if (r.ok) void load()
        } else toast({ kind: "warning", title: t("editor.changedDirty") })
      })
      .catch(() => {})
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visible])

  const reload = async () => {
    if (dirty && !(await confirm({ title: t("editor.discardTitle"), description: t("editor.discardBody"), danger: true, confirmLabel: t("editor.reload") }))) return
    void load()
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b border-line px-3">
        <Ltr mono className="min-w-0 truncate text-xs text-ink-2" title={doc?.realPath ?? path}>
          {path}
        </Ltr>
        {dirty && <Badge tone="warn">{t("editor.unsaved")}</Badge>}
        {doc?.readOnly && <Badge>{t("editor.readOnlyBadge")}</Badge>}
        <div className="ms-auto flex items-center gap-1">
          {html && (
            <Segmented
              value={view}
              onChange={setView}
              options={[
                { value: "code", label: t("editor.viewCode") },
                { value: "split", label: t("editor.viewSplit") },
                { value: "preview", label: t("editor.viewPreview") },
              ]}
              className="me-1"
            />
          )}
          <Select value={lang} onChange={(e) => setLang(e.target.value)} className="w-32" aria-label={t("editor.language")}>
            {LANGS.map((l) => (
              <option key={l} value={l}>
                {l}
              </option>
            ))}
          </Select>
          <Tip content={t("editor.wordWrap")}>
            <Button size="icon-sm" variant={wrap ? "default" : "ghost"} onClick={() => setWrap((v) => !v)}>
              <WrapTextIcon />
            </Button>
          </Tip>
          <Tip content={t("terminal.zoomOut")}>
            <Button size="icon-sm" variant="ghost" onClick={() => setFontSize((f) => Math.max(8, f - 1))}>
              <ZoomOutIcon />
            </Button>
          </Tip>
          <Tip content={t("terminal.zoomIn")}>
            <Button size="icon-sm" variant="ghost" onClick={() => setFontSize((f) => Math.min(36, f + 1))}>
              <ZoomInIcon />
            </Button>
          </Tip>
          <Tip content={t("editor.reload")}>
            <Button size="icon-sm" variant="ghost" onClick={() => void reload()}>
              <RefreshCwIcon />
            </Button>
          </Tip>
          <Button size="sm" variant={dirty ? "primary" : "default"} disabled={saving || !doc} onClick={() => void save()}>
            {saving ? <LoaderIcon className="animate-spin" /> : <SaveIcon />}
            {t("common.save")}
          </Button>
        </div>
      </div>
      <div dir="ltr" className="flex min-h-0 flex-1">
        <div className={cn("relative min-w-0 flex-1", view === "preview" && "hidden")}>
          <div ref={hostRef} className={cn("rx-monaco", (error || !doc) && "invisible")} />
          {error ? (
            <div className="absolute inset-0">
              <EmptyState title={errorMessage(error)} action={<Button onClick={() => void load()}>{t("common.retry")}</Button>} />
            </div>
          ) : !doc ? (
            <div className="absolute inset-0 grid content-start gap-2.5 p-4">
              {Array.from({ length: 10 }).map((_, i) => (
                <Skeleton key={i} className="h-3.5" />
              ))}
            </div>
          ) : null}
        </div>
        {html && view !== "code" && (
          <div className={cn("flex min-w-0 flex-1 flex-col", view === "split" && "border-s border-line")}>
            <div dir="rtl" className="flex h-7 shrink-0 items-center gap-2 border-b border-line bg-panel-2 px-3 text-[11px] text-ink-3">
              <span className="min-w-0 flex-1 truncate">{t("editor.previewNote")}</span>
              <Tip content={t("editor.previewReload")}>
                <Button size="icon-xs" variant="ghost" onClick={() => setPreviewKey((k) => k + 1)}>
                  <RefreshCwIcon />
                </Button>
              </Tip>
            </div>
            {/* Sandboxed without allow-same-origin: page scripts run in an
                opaque origin and cannot reach the app. */}
            <iframe
              key={previewKey}
              title={t("editor.viewPreview")}
              sandbox="allow-scripts allow-forms allow-modals allow-popups"
              srcDoc={previewSrc}
              className="min-h-0 w-full flex-1 border-0 bg-white"
            />
          </div>
        )}
      </div>
      <div className="flex h-6 shrink-0 items-center gap-4 border-t border-line bg-panel-2 px-3 text-[11px] text-ink-3 num">
        <span dir="ltr">
          Ln {cursor.line}, Col {cursor.col}
        </span>
        {doc && <span>{bytes(doc.size)}</span>}
        {doc && <span dir="ltr">{doc.eol.toUpperCase()} · UTF-8{doc.bom ? " BOM" : ""}</span>}
        {doc && (
          <span dir="ltr" className="ms-auto font-mono">
            {(doc.mode & 0o7777).toString(8).padStart(4, "0")}
          </span>
        )}
      </div>
      {conflict && (
        <ConflictDialog
          local={editorRef.current?.getValue() ?? ""}
          remote={conflict.remote}
          language={lang}
          onCancel={() => setConflict(null)}
          onOverwrite={async () => {
            setConflict(null)
            await save(true)
          }}
          onTakeRemote={() => {
            setConflict(null)
            void load()
          }}
        />
      )}
    </div>
  )
}

function ConflictDialog({ local, remote, language, onCancel, onOverwrite, onTakeRemote }: { local: string; remote: string; language: string; onCancel(): void; onOverwrite(): void; onTakeRemote(): void }) {
  const { t } = useTranslation()
  const ref = React.useRef<HTMLDivElement>(null)
  React.useEffect(() => {
    let diff: Monaco.editor.IStandaloneDiffEditor | null = null
    const models: Monaco.editor.ITextModel[] = []
    void import("./monaco").then((mod) => {
      const monaco = mod.setupMonaco()
      if (!ref.current) return
      const dark = document.documentElement.classList.contains("dark")
      diff = monaco.editor.createDiffEditor(ref.current, { theme: dark ? "rx-dark" : "rx-light", readOnly: true, automaticLayout: true, renderSideBySide: true, originalEditable: false })
      const a = monaco.editor.createModel(remote, language)
      const b = monaco.editor.createModel(local, language)
      models.push(a, b)
      diff.setModel({ original: a, modified: b })
    })
    return () => {
      diff?.dispose()
      models.forEach((m) => m.dispose())
    }
  }, [local, remote, language])
  return (
    <Dialog open onOpenChange={(o) => !o && onCancel()}>
      <DialogContent size="full" className="h-[80vh]">
        <DialogHeader title={t("editor.conflictTitle")} description={t("editor.conflictBody")} />
        <DialogBody className="p-0">
          <div className="flex h-7 items-center justify-between border-b border-line px-4 text-xs text-ink-3" dir="ltr">
            <span>{t("editor.serverVersion")}</span>
            <span>{t("editor.yourVersion")}</span>
          </div>
          <div className="relative h-[calc(100%-28px)]">
            <div ref={ref} className="rx-monaco" />
          </div>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onCancel}>
            {t("common.cancel")}
          </Button>
          <Button onClick={onTakeRemote}>{t("editor.useServer")}</Button>
          <Button variant="danger-solid" onClick={onOverwrite}>
            {t("editor.overwriteServer")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function ImageTab({ tab }: { tab: Tab }) {
  const { t } = useTranslation()
  const [src, setSrc] = React.useState<string | null>(null)
  const [error, setError] = React.useState<unknown>(null)
  const [zoom, setZoom] = React.useState(1)
  React.useEffect(() => {
    EditorAPI.preview(tab.serverId, tab.path ?? "").then(setSrc).catch(setError)
  }, [tab.serverId, tab.path])
  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b border-line px-3">
        <Ltr mono className="truncate text-xs text-ink-2">
          {tab.path}
        </Ltr>
        <div className="ms-auto flex items-center gap-1">
          <Button size="icon-sm" variant="ghost" onClick={() => setZoom((z) => Math.max(0.1, z / 1.25))} aria-label={t("terminal.zoomOut")}>
            <ZoomOutIcon />
          </Button>
          <span className="w-12 text-center text-xs text-ink-3 num">{Math.round(zoom * 100)}%</span>
          <Button size="icon-sm" variant="ghost" onClick={() => setZoom((z) => Math.min(8, z * 1.25))} aria-label={t("terminal.zoomIn")}>
            <ZoomInIcon />
          </Button>
        </div>
      </div>
      <div className="flex min-h-0 flex-1 items-center justify-center overflow-auto bg-panel-2 p-6">
        {error ? <EmptyState title={errorMessage(error)} /> : src ? <img src={src} alt={tab.title} style={{ transform: `scale(${zoom})` }} className="max-w-none origin-center" /> : <LoaderIcon className="size-5 animate-spin text-ink-3" />}
      </div>
    </div>
  )
}
