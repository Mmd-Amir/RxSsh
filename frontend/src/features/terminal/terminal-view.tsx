import * as React from "react"
import { Terminal, type ITerminalOptions } from "@xterm/xterm"
import { FitAddon } from "@xterm/addon-fit"
import { SearchAddon } from "@xterm/addon-search"
import { Unicode11Addon } from "@xterm/addon-unicode11"
import { WebLinksAddon } from "@xterm/addon-web-links"
import { WebglAddon } from "@xterm/addon-webgl"
import {
  ArrowDownIcon,
  ArrowUpIcon,
  ClipboardPasteIcon,
  CopyIcon,
  EraserIcon,
  FileDownIcon,
  FolderOpenIcon,
  RefreshCwIcon,
  ScrollTextIcon,
  SearchIcon,
  SplitIcon,
  SquareSplitVerticalIcon,
  TextSelectIcon,
  XIcon,
  ZoomInIcon,
  ZoomOutIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI, TermAPI } from "@/lib/api"
import { errorMessage, parseError } from "@/lib/errors"
import { duration } from "@/lib/format"
import { matches } from "@/lib/shortcuts"
import type { TermState } from "@/lib/types"
import { b64ToBytes, cn, debounce } from "@/lib/utils"
import { on, rt } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/field"
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger } from "@/components/ui/menu"
import { Led, Tip } from "@/components/ui/misc"
import { toast, toastError } from "@/components/toast"
import { guardPaste } from "./paste"
import { themeFor } from "./themes"

// ---------------------------------------------------------------- registry

export interface TermHandle {
  serverId: number
  /** Sends text as if pasted; `execute` appends Enter. */
  sendText(text: string, execute: boolean): void
  focus(): void
}

const registry = new Map<string, TermHandle>()
export function getTerminal(termId: string): TermHandle | undefined {
  return registry.get(termId)
}

// ---------------------------------------------------------------- view

interface Props {
  termId: string
  serverId: number
  cwd?: string
  persist: string
  visible: boolean
  focused: boolean
  canClose: boolean
  onFocus(): void
  onSplit(dir: "row" | "col"): void
  onClose(): void
  onOpenFiles?(): void
}

const ACK_INTERVAL = 40

export function TerminalView({ termId, serverId, cwd, persist, visible, focused, canClose, onFocus, onSplit, onClose, onOpenFiles }: Props) {
  const { t } = useTranslation()
  const hostRef = React.useRef<HTMLDivElement>(null)
  const termRef = React.useRef<Terminal | null>(null)
  const fitRef = React.useRef<FitAddon | null>(null)
  const searchRef = React.useRef<SearchAddon | null>(null)
  const seq = React.useRef(0)
  const [state, setState] = React.useState<TermState>({ state: "connecting" })
  const [searchOpen, setSearchOpen] = React.useState(false)
  const [logging, setLogging] = React.useState(false)
  const [fontDelta, setFontDelta] = React.useState(0)
  const settings = useApp((s) => s.settings)
  const theme = useApp((s) => s.settings?.theme)
  const settingsRef = React.useRef(settings)
  settingsRef.current = settings

  const send = React.useCallback(
    (data: string) => {
      const s = seq.current++
      TermAPI.write(termId, s, data).catch(() => {
        /* disconnected: input intentionally dropped */
      })
    },
    [termId],
  )

  const pasteText = React.useCallback(
    async (raw?: string) => {
      const term = termRef.current
      if (!term) return
      const text = raw ?? (await rt.clipboardGet())
      const guarded = await guardPaste(text)
      if (!guarded) return
      if (settingsRef.current?.terminal.bracketedPaste ?? true) term.paste(guarded)
      else send(guarded.replace(/\r?\n/g, "\r"))
      term.focus()
    },
    [send],
  )

  const copySelection = React.useCallback(() => {
    const term = termRef.current
    if (!term || !term.hasSelection()) return false
    void rt.clipboardSet(term.getSelection())
    return true
  }, [])

  // ------------------------------------------------------------ create once
  React.useEffect(() => {
    const host = hostRef.current
    if (!host) return
    const s = settingsRef.current
    const dark = document.documentElement.classList.contains("dark")
    const opts: ITerminalOptions = {
      fontFamily: s?.terminal.fontFamily ?? "Cascadia Mono, Consolas, monospace",
      fontSize: s?.terminal.fontSize ?? 14,
      lineHeight: s?.terminal.lineHeight ?? 1.15,
      cursorStyle: s?.terminal.cursorStyle ?? "block",
      cursorBlink: s?.terminal.cursorBlink ?? true,
      scrollback: s?.terminal.scrollback ?? 10000,
      theme: themeFor(s?.terminal.colorScheme ?? "rx-dark", dark),
      allowProposedApi: true,
      allowTransparency: false,
      convertEol: false,
      macOptionIsMeta: true,
      rightClickSelectsWord: false,
      smoothScrollDuration: 0,
      fastScrollModifier: "alt",
      drawBoldTextInBrightColors: true,
      minimumContrastRatio: 1,
    }
    const term = new Terminal(opts)
    const fit = new FitAddon()
    const search = new SearchAddon()
    term.loadAddon(fit)
    term.loadAddon(search)
    term.loadAddon(new Unicode11Addon())
    term.unicode.activeVersion = "11"
    term.loadAddon(
      new WebLinksAddon((ev, uri) => {
        if (ev.ctrlKey) rt.openURL(uri)
      }),
    )
    term.open(host)
    if (s?.terminal.webgl ?? true) {
      try {
        const gl = new WebglAddon()
        gl.onContextLoss(() => gl.dispose())
        term.loadAddon(gl)
      } catch {
        /* falls back to the DOM renderer */
      }
    }
    termRef.current = term
    fitRef.current = fit
    searchRef.current = search
    try {
      fit.fit()
    } catch {
      /* not laid out yet */
    }

    // Output: decode, render, then acknowledge (flow control).
    let pendingAck = 0
    let ackTimer: ReturnType<typeof setTimeout> | null = null
    const flushAck = () => {
      ackTimer = null
      if (pendingAck > 0) {
        const n = pendingAck
        pendingAck = 0
        void TermAPI.ack(termId, n)
      }
    }
    const offData = on<string>(`term:data:${termId}`, (b64) => {
      const bytes = b64ToBytes(b64)
      term.write(bytes, () => {
        pendingAck += bytes.length
        if (!ackTimer) ackTimer = setTimeout(flushAck, ACK_INTERVAL)
      })
    })
    const offState = on<TermState>(`term:state:${termId}`, (st) => {
      setState(st)
      if (st.state === "reconnecting" && st.attempt === 1) term.write("\r\n\x1b[2m── connection lost ──\x1b[0m\r\n")
      if (st.state === "connected" && st.reconnected) {
        term.write(persist ? "\r\n\x1b[2m── reattached ──\x1b[0m\r\n" : "\r\n\x1b[2m── reconnected: new shell session ──\x1b[0m\r\n")
        TermAPI.resize(termId, term.cols, term.rows).catch(() => {})
      }
      if (st.state === "exited") term.write(`\r\n\x1b[2m── session ended (exit ${st.exitCode ?? 0}) ──\x1b[0m\r\n`)
    })

    term.onData(send)
    term.onBinary(send)
    term.onSelectionChange(() => {
      if (settingsRef.current?.terminal.copyOnSelect && term.hasSelection()) void rt.clipboardSet(term.getSelection())
    })
    term.textarea?.addEventListener("focus", () => {
      onFocus()
      useApp.getState().setFocusedTerm({ termId, serverId })
    })

    // Windows clipboard history (Win+V) and the emoji panel (Win+.) insert text
    // through the IME/TSF path instead of a Ctrl+V keystroke. xterm ignores that
    // input after a Win keydown, so it would sit in the hidden textarea unsent.
    // While a Win key press is recent, capture that input here (before xterm sees
    // it) and route it through the normal paste path, multiline warning included.
    const ta = term.textarea
    let winAt = 0
    let winComposing = false
    const winRecent = () => winAt > 0 && Date.now() - winAt < 120_000
    const commitWinText = (text: string) => {
      winAt = 0
      winComposing = false
      if (ta) ta.value = ""
      void pasteText(text || undefined)
    }
    const onKeyCapture = (e: KeyboardEvent) => {
      if (e.key === "Meta" || e.key === "OS" || e.metaKey) winAt = Date.now()
      else if (e.keyCode !== 229 && e.key !== "Process" && e.key !== "Unidentified") winAt = 0
    }
    const onCompStart = (e: CompositionEvent) => {
      if (!winRecent()) return
      winComposing = true
      e.stopPropagation()
    }
    const onCompUpdate = (e: CompositionEvent) => {
      if (winComposing) e.stopPropagation()
    }
    const onCompEnd = (e: CompositionEvent) => {
      if (!winComposing) return
      e.stopPropagation()
      commitWinText(e.data)
    }
    const onInputCapture = (e: Event) => {
      const ie = e as InputEvent
      if (winComposing) {
        e.stopPropagation()
        return
      }
      if (!winRecent() || ie.isComposing) return
      if ((ie.inputType === "insertText" || ie.inputType === "insertFromPaste") && ie.data) {
        e.stopPropagation()
        commitWinText(ie.data)
      }
    }
    host.addEventListener("keydown", onKeyCapture, true)
    host.addEventListener("compositionstart", onCompStart, true)
    host.addEventListener("compositionupdate", onCompUpdate, true)
    host.addEventListener("compositionend", onCompEnd, true)
    host.addEventListener("input", onInputCapture, true)

    term.attachCustomKeyEventHandler((e) => {
      if (e.type !== "keydown") return true
      const sc = settingsRef.current?.shortcuts ?? {}
      // Win (meta) is not Ctrl on Windows: Win+V belongs to clipboard history.
      const ctrl = e.ctrlKey
      if (matches(e, sc["term.copy"] ?? "Ctrl+Shift+C")) {
        copySelection()
        e.preventDefault()
        return false
      }
      if (matches(e, sc["term.paste"] ?? "Ctrl+Shift+V") || (e.shiftKey && !ctrl && e.code === "Insert") || (ctrl && !e.shiftKey && !e.altKey && e.code === "KeyV")) {
        e.preventDefault()
        void pasteText()
        return false
      }
      if (ctrl && !e.shiftKey && !e.altKey && e.code === "KeyC" && term.hasSelection()) {
        copySelection()
        term.clearSelection()
        e.preventDefault()
        return false
      }
      if (matches(e, sc["term.find"] ?? "Ctrl+Shift+F")) {
        e.preventDefault()
        setSearchOpen(true)
        return false
      }
      if (matches(e, sc["term.zoomIn"] ?? "Ctrl+=")) {
        e.preventDefault()
        setFontDelta((d) => Math.min(d + 1, 24))
        return false
      }
      if (matches(e, sc["term.zoomOut"] ?? "Ctrl+-")) {
        e.preventDefault()
        setFontDelta((d) => Math.max(d - 1, -8))
        return false
      }
      if (matches(e, sc["term.zoomReset"] ?? "Ctrl+0")) {
        e.preventDefault()
        setFontDelta(0)
        return false
      }
      if (matches(e, sc["term.clear"] ?? "Ctrl+Shift+K")) {
        e.preventDefault()
        term.clear()
        return false
      }
      // Leave tab switching / app shortcuts to the window handler.
      if (ctrl && e.code === "Tab") return false
      if (ctrl && e.shiftKey && (e.code === "KeyT" || e.code === "KeyW" || e.code === "KeyP")) return false
      if (e.key === "F11") return false
      return true
    })

    const doResize = debounce(() => {
      const el = hostRef.current
      if (!el || el.clientWidth < 40 || el.clientHeight < 20) return
      try {
        fit.fit()
      } catch {
        return
      }
      TermAPI.resize(termId, term.cols, term.rows).catch(() => {})
    }, 50)
    const ro = new ResizeObserver(() => doResize())
    ro.observe(host)

    registry.set(termId, {
      serverId,
      focus: () => term.focus(),
      sendText: (text, execute) => {
        const bracket = settingsRef.current?.terminal.bracketedPaste ?? true
        if (bracket && /\n/.test(text)) term.paste(text)
        else send(text.replace(/\r?\n/g, "\r"))
        if (execute) send("\r")
        term.focus()
      },
    })

    TermAPI.open(termId, serverId, {
      cols: term.cols,
      rows: term.rows,
      persist,
      cwd: cwd ?? "",
      termType: settingsRef.current?.terminal.termType ?? "xterm-256color",
    })
      .then(() => term.focus())
      .catch((err) => {
        setState({ state: "failed", error: JSON.stringify(parseError(err)) })
        term.write(`\x1b[31m${parseError(err).detail.replace(/\n/g, "\r\n")}\x1b[0m\r\n`)
      })

    return () => {
      host.removeEventListener("keydown", onKeyCapture, true)
      host.removeEventListener("compositionstart", onCompStart, true)
      host.removeEventListener("compositionupdate", onCompUpdate, true)
      host.removeEventListener("compositionend", onCompEnd, true)
      host.removeEventListener("input", onInputCapture, true)
      ro.disconnect()
      doResize.cancel()
      offData()
      offState()
      if (ackTimer) clearTimeout(ackTimer)
      registry.delete(termId)
      void TermAPI.close(termId)
      term.dispose()
      termRef.current = null
      if (useApp.getState().focusedTerm?.termId === termId) useApp.getState().setFocusedTerm(null)
    }
    // Created once per terminal id by design.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [termId])

  // ------------------------------------------------------------ live options
  React.useEffect(() => {
    const term = termRef.current
    if (!term || !settings) return
    const dark = document.documentElement.classList.contains("dark")
    term.options.fontFamily = settings.terminal.fontFamily
    term.options.fontSize = Math.max(6, settings.terminal.fontSize + fontDelta)
    term.options.lineHeight = settings.terminal.lineHeight
    term.options.cursorStyle = settings.terminal.cursorStyle
    term.options.cursorBlink = settings.terminal.cursorBlink
    term.options.scrollback = settings.terminal.scrollback
    term.options.theme = themeFor(settings.terminal.colorScheme, dark)
    try {
      fitRef.current?.fit()
      TermAPI.resize(termId, term.cols, term.rows).catch(() => {})
    } catch {
      /* hidden */
    }
  }, [settings, theme, fontDelta, termId])

  React.useEffect(() => {
    if (visible && focused) termRef.current?.focus()
    if (visible) {
      requestAnimationFrame(() => {
        try {
          fitRef.current?.fit()
        } catch {
          /* ignore */
        }
      })
    }
  }, [visible, focused])

  // ------------------------------------------------------------ actions
  const saveOutput = async () => {
    const term = termRef.current
    if (!term) return
    const path = await AppAPI.pickSaveFile(t("terminal.saveOutput"), `terminal-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.txt`, [{ name: "Text", pattern: "*.txt;*.log" }])
    if (!path) return
    const buf = term.buffer.active
    const lines: string[] = []
    for (let i = 0; i < buf.length; i++) lines.push(buf.getLine(i)?.translateToString(true) ?? "")
    while (lines.length && lines[lines.length - 1] === "") lines.pop()
    try {
      await AppAPI.saveTextFile(path, lines.join("\r\n") + "\r\n")
      toast({ kind: "success", title: t("terminal.outputSaved") })
    } catch (e) {
      toastError(e)
    }
  }

  const toggleLog = async () => {
    try {
      if (logging) {
        await TermAPI.stopLog(termId)
        setLogging(false)
        return
      }
      const path = await AppAPI.pickSaveFile(t("terminal.logToFile"), `session-${Date.now()}.log`, [{ name: "Log", pattern: "*.log;*.txt" }])
      if (!path) return
      await TermAPI.startLog(termId, path)
      setLogging(true)
      toast({ kind: "info", title: t("terminal.loggingStarted") })
    } catch (e) {
      toastError(e)
    }
  }

  const live = state.state === "connected"

  return (
    <div className={cn("relative h-full w-full", focused && "ring-0")} onMouseDown={onFocus}>
      <ContextMenu>
        <ContextMenuTrigger asChild>
          <div
            className="absolute inset-0"
            onContextMenuCapture={(e) => {
              if (settingsRef.current?.terminal.rightClickPaste) {
                e.preventDefault()
                e.stopPropagation()
                if (!copySelection()) void pasteText()
              }
            }}
          >
            <div ref={hostRef} className="rx-term" style={{ background: themeFor(settings?.terminal.colorScheme ?? "rx-dark", document.documentElement.classList.contains("dark")).background }} />
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem onSelect={() => copySelection()} shortcut="Ctrl+Shift+C">
            <CopyIcon /> {t("common.copy")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => void pasteText()} shortcut="Ctrl+V">
            <ClipboardPasteIcon /> {t("common.paste")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => termRef.current?.selectAll()}>
            <TextSelectIcon /> {t("common.selectAll")}
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem onSelect={() => setSearchOpen(true)} shortcut="Ctrl+Shift+F">
            <SearchIcon /> {t("terminal.find")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => termRef.current?.clear()} shortcut="Ctrl+Shift+K">
            <EraserIcon /> {t("terminal.clear")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => setFontDelta((d) => d + 1)} shortcut="Ctrl+=">
            <ZoomInIcon /> {t("terminal.zoomIn")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => setFontDelta((d) => d - 1)} shortcut="Ctrl+-">
            <ZoomOutIcon /> {t("terminal.zoomOut")}
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem onSelect={() => onSplit("row")}>
            <SplitIcon /> {t("terminal.splitVertical")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => onSplit("col")}>
            <SquareSplitVerticalIcon /> {t("terminal.splitHorizontal")}
          </ContextMenuItem>
          {onOpenFiles && (
            <ContextMenuItem onSelect={onOpenFiles}>
              <FolderOpenIcon /> {t("terminal.openFiles")}
            </ContextMenuItem>
          )}
          <ContextMenuSeparator />
          <ContextMenuItem onSelect={() => void saveOutput()}>
            <FileDownIcon /> {t("terminal.saveOutput")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => void toggleLog()}>
            <ScrollTextIcon /> {logging ? t("terminal.stopLogging") : t("terminal.logToFile")}
          </ContextMenuItem>
          <ContextMenuItem onSelect={() => void TermAPI.reconnect(termId)}>
            <RefreshCwIcon /> {t("terminal.reconnect")}
          </ContextMenuItem>
          {canClose && (
            <>
              <ContextMenuSeparator />
              <ContextMenuItem variant="danger" onSelect={onClose}>
                <XIcon /> {t("terminal.closePane")}
              </ContextMenuItem>
            </>
          )}
        </ContextMenuContent>
      </ContextMenu>

      {canClose && !searchOpen && (
        <Tip content={t("terminal.closePane")}>
          <button
            type="button"
            aria-label={t("terminal.closePane")}
            onMouseDown={(e) => e.stopPropagation()}
            onClick={onClose}
            className={cn(
              "absolute top-1.5 end-4 z-20 grid size-6 place-items-center rounded-full border border-line-2 bg-panel text-ink-3 transition-opacity hover:border-ink-4 hover:text-danger",
              focused ? "opacity-90" : "opacity-50 hover:opacity-100",
            )}
          >
            <XIcon className="size-3.5" />
          </button>
        </Tip>
      )}
      {searchOpen && <SearchBar addon={searchRef.current} onClose={() => { setSearchOpen(false); termRef.current?.focus() }} />}
      {!live && <StateBanner state={state} termId={termId} />}
      {logging && (
        <span className="pointer-events-none absolute end-3 bottom-2 inline-flex items-center gap-1.5 rounded-full border border-line-2 bg-panel px-2 py-0.5 text-[11px] text-ink-2">
          <Led state="error" /> {t("terminal.logging")}
        </span>
      )}
    </div>
  )
}

function StateBanner({ state, termId }: { state: TermState; termId: string }) {
  const { t } = useTranslation()
  const [now, setNow] = React.useState(Date.now())
  const startRef = React.useRef(Date.now())
  React.useEffect(() => {
    startRef.current = Date.now()
  }, [state])
  React.useEffect(() => {
    if (state.state !== "reconnecting") return
    const h = setInterval(() => setNow(Date.now()), 500)
    return () => clearInterval(h)
  }, [state.state])
  const remaining = state.nextInMs ? Math.max(0, state.nextInMs - (now - startRef.current)) / 1000 : 0
  const led = state.state === "connecting" || state.state === "reconnecting" ? "connecting" : state.state === "failed" ? "error" : "idle"
  let text = ""
  switch (state.state) {
    case "connecting":
      text = state.attempt ? t("terminal.state.reconnectingNow", { n: state.attempt }) : t("terminal.state.connecting")
      break
    case "reconnecting":
      text = t("terminal.state.reconnecting", { n: state.attempt ?? 1, time: duration(remaining) })
      break
    case "disconnected":
      text = t("terminal.state.disconnected")
      break
    case "exited":
      text = t("terminal.state.exited", { code: state.exitCode ?? 0 })
      break
    case "failed":
      text = t("terminal.state.failed")
      break
    case "closed":
      text = t("terminal.state.closed")
      break
  }
  const errText = state.error ? errorMessage(new Error(state.error)) : ""
  return (
    <div className="absolute inset-x-3 top-3 z-10 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-[12px] border border-line-2 bg-panel/95 px-3.5 py-2 text-[0.8125rem] backdrop-blur">
      <Led state={led} />
      <span className="font-medium">{text}</span>
      {errText && state.state !== "connecting" && <span className="text-ink-3">{errText}</span>}
      <div className="ms-auto flex items-center gap-1.5">
        {(state.state === "reconnecting" || state.state === "disconnected" || state.state === "failed" || state.state === "exited") && (
          <Button size="xs" variant="primary" onClick={() => void TermAPI.reconnect(termId)}>
            <RefreshCwIcon /> {state.state === "reconnecting" ? t("terminal.retryNow") : t("terminal.reconnect")}
          </Button>
        )}
        {state.state === "reconnecting" && (
          <Button size="xs" variant="ghost" onClick={() => void TermAPI.cancelReconnect(termId)}>
            {t("terminal.stopRetrying")}
          </Button>
        )}
        {state.error && (
          <Tip content={<pre dir="ltr" className="font-mono text-[11px] whitespace-pre-wrap">{parseError(new Error(state.error)).detail}</pre>}>
            <span className="cursor-help text-xs text-ink-3 underline decoration-dotted underline-offset-4">{t("errors.technicalDetails")}</span>
          </Tip>
        )}
      </div>
    </div>
  )
}

function SearchBar({ addon, onClose }: { addon: SearchAddon | null; onClose(): void }) {
  const { t } = useTranslation()
  const [q, setQ] = React.useState("")
  const [cs, setCs] = React.useState(false)
  const [re, setRe] = React.useState(false)
  const find = (dir: 1 | -1) => {
    if (!addon || !q) return
    const opts = { caseSensitive: cs, regex: re }
    if (dir === 1) addon.findNext(q, opts)
    else addon.findPrevious(q, opts)
  }
  return (
    <div className="absolute top-2 end-3 z-20 flex items-center gap-1 rounded-full border border-line-2 bg-panel p-1 ps-3" dir="ltr">
      <SearchIcon className="size-3.5 text-ink-3" />
      <Input
        autoFocus
        ltr
        value={q}
        placeholder={t("terminal.findPlaceholder")}
        className="h-6 w-48 border-0 bg-transparent px-1 focus:border-0"
        onChange={(e) => setQ(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") find(e.shiftKey ? -1 : 1)
          if (e.key === "Escape") onClose()
        }}
      />
      <button type="button" onClick={() => setCs((v) => !v)} className={cn("h-6 rounded-full px-1.5 text-[11px]", cs ? "bg-accent-fill text-accent-ink" : "text-ink-3")}>
        Aa
      </button>
      <button type="button" onClick={() => setRe((v) => !v)} className={cn("h-6 rounded-full px-1.5 font-mono text-[11px]", re ? "bg-accent-fill text-accent-ink" : "text-ink-3")}>
        .*
      </button>
      <Button size="icon-xs" variant="ghost" onClick={() => find(-1)} aria-label={t("terminal.findPrev")}>
        <ArrowUpIcon />
      </Button>
      <Button size="icon-xs" variant="ghost" onClick={() => find(1)} aria-label={t("terminal.findNext")}>
        <ArrowDownIcon />
      </Button>
      <Button size="icon-xs" variant="ghost" onClick={onClose} aria-label={t("common.close")}>
        <XIcon />
      </Button>
    </div>
  )
}
