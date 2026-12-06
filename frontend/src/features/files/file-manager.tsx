import * as React from "react"
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  ArrowUpIcon,
  BookmarkIcon,
  BookmarkPlusIcon,
  ClipboardPasteIcon,
  CopyIcon,
  DownloadIcon,
  EditIcon,
  EyeIcon,
  EyeOffIcon,
  FileArchiveIcon,
  FilePlusIcon,
  FolderInputIcon,
  GlobeIcon,
  FolderOpenIcon,
  FolderPlusIcon,
  FolderUpIcon,
  HistoryIcon,
  HomeIcon,
  InfoIcon,
  LinkIcon,
  PackageOpenIcon,
  RefreshCwIcon,
  ScissorsIcon,
  SearchIcon,
  SendIcon,
  ShieldIcon,
  SquareTerminalIcon,
  TerminalIcon,
  Trash2Icon,
  UploadIcon,
  XIcon,
  CalculatorIcon,
} from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI, FilesAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import { bytes, num } from "@/lib/format"
import * as P from "@/lib/path"
import { matches } from "@/lib/shortcuts"
import type { Bookmark, FileEntry, Listing } from "@/lib/types"
import { cn } from "@/lib/utils"
import { rt } from "@/lib/wails"
import { newTermPane, useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/field"
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/menu"
import { EmptyState, Ltr, Skeleton, Tip } from "@/components/ui/misc"
import { confirm, promptText } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { getTerminal } from "@/features/terminal/terminal-view"
import { useArchiveDoneCount } from "./archive-jobs"
import { startFileOp, useFileOpsDoneCount } from "./file-ops"
import { ArchiveJobDialog, CompressDialog, ExtractDialog, PermissionsDialog, PropertiesDialog, RelayDialog, SearchDialog } from "./dialogs"
import { FileTable, sortEntries, type SortKey } from "./file-table"
import { downloadRemote, pasteInto, uploadLocal, useFileClipboard } from "./ops"
import { PathInput } from "./path-input"

type DialogState =
  | null
  | { kind: "perm"; paths: string[]; mode: string; owner: string; isDir: boolean }
  | { kind: "props"; path: string }
  | { kind: "extract"; path: string }
  | { kind: "compress"; paths: string[] }
  | { kind: "job"; jobId: string; title: string }
  | { kind: "search"; q: string }
  | { kind: "relay"; paths: string[] }

const nameValid = (v: string) => (!v.trim() || v.includes("/") || v === "." || v === ".." ? "invalid" : null)

export function FileManager({ serverId, embedded, onOpenInTerminal, onClose }: { serverId: number; embedded?: boolean; onOpenInTerminal?: (path: string) => void; onClose?: () => void }) {
  const { t } = useTranslation()
  const settings = useApp((s) => s.settings)
  const openTab = useApp((s) => s.openTab)
  const server = useApp((s) => s.servers.find((x) => x.id === serverId))
  const clip = useFileClipboard((s) => s.clip)
  const setClip = useFileClipboard((s) => s.set)

  const [path, setPath] = React.useState<string>("")
  const [listing, setListing] = React.useState<Listing | null>(null)
  const [loading, setLoading] = React.useState(true)
  const [error, setError] = React.useState<unknown>(null)
  const [back, setBack] = React.useState<string[]>([])
  const [fwd, setFwd] = React.useState<string[]>([])
  const [hidden, setHidden] = React.useState(settings?.app.showHidden ?? false)
  const [filter, setFilter] = React.useState("")
  const [selected, setSelected] = React.useState<Set<string>>(new Set())
  const [cursor, setCursor] = React.useState<string | null>(null)
  const [anchor, setAnchor] = React.useState<number>(-1)
  const [sort, setSort] = React.useState<{ key: SortKey; asc: boolean }>({ key: "name", asc: true })
  const [editingAddress, setEditingAddress] = React.useState(false)
  const [address, setAddress] = React.useState("")
  const [ctxEntry, setCtxEntry] = React.useState<FileEntry | null>(null)
  const [dialog, setDialog] = React.useState<DialogState>(null)
  const [bookmarks, setBookmarks] = React.useState<Bookmark[]>([])
  const [history, setHistory] = React.useState<string[]>([])
  const [reveal, setReveal] = React.useState<string | null>(null)
  const rootRef = React.useRef<HTMLDivElement>(null)
  const addressRef = React.useRef<HTMLInputElement>(null)
  const filterRef = React.useRef<HTMLInputElement>(null)
  const crumbsRef = React.useRef<HTMLDivElement>(null)
  const reqId = React.useRef(0)

  // Keep the deepest folder of a long path in view.
  React.useLayoutEffect(() => {
    const el = crumbsRef.current
    if (el) el.scrollLeft = el.scrollWidth
  }, [path, editingAddress])

  const load = React.useCallback(
    async (target: string, opts?: { keepSelection?: boolean }) => {
      const id = ++reqId.current
      setLoading(true)
      setError(null)
      try {
        const l = await FilesAPI.list(serverId, target, hidden)
        if (id !== reqId.current) return
        setListing(l)
        setPath(l.path)
        if (!opts?.keepSelection) {
          setSelected(new Set())
          setCursor(null)
        }
      } catch (e) {
        if (id !== reqId.current) return
        setError(e)
      } finally {
        if (id === reqId.current) setLoading(false)
      }
    },
    [serverId, hidden],
  )

  // initial: home folder
  React.useEffect(() => {
    let alive = true
    FilesAPI.home(serverId)
      .then((h) => alive && void load(server?.startupDir?.startsWith("/") ? server.startupDir : h))
      .catch((e) => {
        if (!alive) return
        setError(e)
        setLoading(false)
      })
    FilesAPI.bookmarks(serverId).then(setBookmarks).catch(() => {})
    return () => {
      alive = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverId])

  React.useEffect(() => {
    if (path) void load(path, { keepSelection: true })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hidden])

  const refresh = React.useCallback(() => path && void load(path, { keepSelection: true }), [path, load])
  // An archive job or file operation that ends (even with its window hidden)
  // may have changed this folder.
  const jobsDone = useArchiveDoneCount() + useFileOpsDoneCount()
  const seenDone = React.useRef(jobsDone)
  React.useEffect(() => {
    if (jobsDone === seenDone.current) return
    seenDone.current = jobsDone
    refresh()
  }, [jobsDone, refresh])

  const navigate = (target: string) => {
    if (!target || target === path) return refresh()
    if (path) setBack((b) => [...b.slice(-50), path])
    setFwd([])
    void load(target)
  }
  const goBack = () => {
    const prev = back[back.length - 1]
    if (!prev) return
    setBack((b) => b.slice(0, -1))
    setFwd((f) => [path, ...f])
    void load(prev)
  }
  const goFwd = () => {
    const next = fwd[0]
    if (!next) return
    setFwd((f) => f.slice(1))
    setBack((b) => [...b, path])
    void load(next)
  }
  const goUp = () => path !== "/" && navigate(P.dirname(path))
  const goHome = async () => {
    try {
      navigate(await FilesAPI.home(serverId))
    } catch (e) {
      toastError(e)
    }
  }

  const entries = React.useMemo(() => {
    const list = listing?.entries ?? []
    const f = filter.trim().toLowerCase()
    return sortEntries(f ? list.filter((e) => e.name.toLowerCase().includes(f)) : list, sort.key, sort.asc)
  }, [listing, filter, sort])

  const selection = React.useMemo(() => entries.filter((e) => selected.has(e.path)), [entries, selected])
  const selPaths = selection.map((e) => e.path)

  // ------------------------------------------------------------ open
  const open = (e: FileEntry) => {
    if (e.isDir) return navigate(e.path)
    if (P.isImage(e.name)) return openTab({ kind: "image", serverId, path: e.path, title: e.name })
    openTab({ kind: "editor", serverId, path: e.path, title: e.name })
  }

  // ------------------------------------------------------------ selection
  const onRowMouseDown = (ev: React.MouseEvent, e: FileEntry, index: number) => {
    rootRef.current?.focus()
    if (ev.button === 2) {
      if (!selected.has(e.path)) {
        setSelected(new Set([e.path]))
        setAnchor(index)
      }
      setCursor(e.path)
      return
    }
    if (ev.shiftKey && anchor >= 0) {
      const [a, b] = [Math.min(anchor, index), Math.max(anchor, index)]
      setSelected(new Set(entries.slice(a, b + 1).map((x) => x.path)))
    } else if (ev.ctrlKey || ev.metaKey) {
      const next = new Set(selected)
      if (next.has(e.path)) next.delete(e.path)
      else next.add(e.path)
      setSelected(next)
      setAnchor(index)
    } else {
      setSelected(new Set([e.path]))
      setAnchor(index)
    }
    setCursor(e.path)
  }

  // ------------------------------------------------------------ actions
  const newFolder = async () => {
    const name = await promptText({ title: t("files.newFolder"), label: t("files.name"), ltr: true, validate: (v) => (nameValid(v) ? t("files.invalidName") : null) })
    if (!name) return
    try {
      const p = await FilesAPI.mkdir(serverId, path, name.trim())
      await load(path)
      setReveal(p)
      setSelected(new Set([p]))
    } catch (e) {
      toastError(e)
    }
  }
  const newFile = async () => {
    const name = await promptText({ title: t("files.newFile"), label: t("files.name"), ltr: true, validate: (v) => (nameValid(v) ? t("files.invalidName") : null) })
    if (!name) return
    try {
      const p = await FilesAPI.createFile(serverId, path, name.trim())
      await load(path)
      setReveal(p)
      setSelected(new Set([p]))
    } catch (e) {
      toastError(e)
    }
  }
  const rename = async (e?: FileEntry) => {
    const target = e ?? selection[0]
    if (!target) return
    const name = await promptText({ title: t("files.rename"), label: t("files.newName"), initial: target.name, ltr: true, selectStem: !target.isDir, validate: (v) => (nameValid(v) ? t("files.invalidName") : null) })
    if (!name || name === target.name) return
    try {
      const p = await FilesAPI.rename(serverId, target.path, name.trim())
      await load(path)
      setSelected(new Set([p]))
      setReveal(p)
    } catch (err) {
      toastError(err)
    }
  }
  const remove = async (items = selection) => {
    if (!items.length) return
    const hasDir = items.some((i) => i.isDir)
    if (settings?.security.confirmDelete ?? true) {
      const ok = await confirm({
        title: t("files.deleteTitle", { n: items.length }),
        description: <p>{hasDir ? t("files.deleteBodyRecursive") : t("files.deleteBody")}</p>,
        detail: items.slice(0, 20).map((i) => i.path).join("\n") + (items.length > 20 ? "\n…" : ""),
        confirmLabel: t("common.delete"),
        danger: true,
      })
      if (!ok) return
    }
    // Runs in the background with a progress window; the list reloads when it ends.
    await startFileOp({ serverId, op: "delete", paths: items.map((i) => i.path), recursive: true }, { okKey: "files.deleted", title: t("fileop.title.delete", { n: items.length }) })
  }
  const copyToClip = (mode: "copy" | "cut") => {
    if (!selPaths.length) return
    setClip({ serverId, paths: selPaths, mode })
    toast({ kind: "info", title: t(mode === "copy" ? "files.copiedToClipboard" : "files.cutToClipboard", { n: selPaths.length }) })
  }
  const paste = async (dir = path) => {
    try {
      await pasteInto(serverId, dir)
    } catch (e) {
      toastError(e)
    }
  }
  const moveTo = async (copy: boolean) => {
    if (!selPaths.length) return
    const dest = await promptText({ title: t(copy ? "files.copyTo" : "files.moveTo"), label: t("files.destination"), initial: path, ltr: true, validate: (v) => (v.startsWith("/") ? null : t("files.mustBeAbsolute")) })
    if (!dest) return
    await startFileOp(
      { serverId, op: copy ? "copy" : "move", paths: selPaths, destDir: P.clean(dest), policy: "rename" },
      { okKey: copy ? "files.copied" : "files.moved", title: t(copy ? "fileop.title.copy" : "fileop.title.move", { n: selPaths.length }) },
    )
  }
  const upload = async (folder: boolean) => {
    try {
      if (folder) {
        const dir = await AppAPI.pickFolder(t("files.uploadFolder"))
        if (dir) await uploadLocal(serverId, [dir], path)
      } else {
        const files = await AppAPI.pickFiles(t("files.uploadFiles"))
        if (files?.length) await uploadLocal(serverId, files, path)
      }
    } catch (e) {
      toastError(e)
    }
  }
  // Always asks where to save (see downloadRemote).
  const download = async () => {
    if (!selPaths.length) return
    await downloadRemote(serverId, selPaths)
  }
  const symlink = async () => {
    const target = selection[0]?.path ?? ""
    const link = await promptText({ title: t("files.newSymlink"), label: t("files.linkPath"), initial: target ? P.join(path, P.basename(target) + "-link") : path + "/", ltr: true })
    if (!link) return
    const tgt = await promptText({ title: t("files.newSymlink"), label: t("files.linkTarget"), initial: target, ltr: true })
    if (!tgt) return
    try {
      await FilesAPI.symlink(serverId, tgt, P.clean(link))
      void load(path)
    } catch (e) {
      toastError(e)
    }
  }
  const calcSize = async (e: FileEntry) => {
    try {
      const n = await FilesAPI.dirSize(serverId, e.path)
      toast({ kind: "info", title: t("files.folderSize", { name: e.name, size: bytes(n) }) })
    } catch (err) {
      toastError(err)
    }
  }
  const addBookmark = async () => {
    try {
      await FilesAPI.addBookmark(serverId, path, P.basename(path))
      setBookmarks(await FilesAPI.bookmarks(serverId))
      toast({ kind: "success", title: t("files.bookmarkAdded") })
    } catch (e) {
      toastError(e)
    }
  }
  const cdInTerminal = (dir: string) => {
    const ft = useApp.getState().focusedTerm
    const term = ft && ft.serverId === serverId ? getTerminal(ft.termId) : undefined
    if (term) term.sendText(`cd -- '${dir.replace(/'/g, `'\\''`)}'`, true)
    else onOpenInTerminal?.(dir)
  }
  const openTerminalHere = (dir: string) => {
    if (onOpenInTerminal) onOpenInTerminal(dir)
    else {
      const pane = newTermPane(dir)
      openTab({ kind: "session", serverId, title: server?.name ?? "", layout: pane, activePane: pane.id })
    }
  }

  // ------------------------------------------------------------ drag & drop (internal)
  const onDragStartRows = (ev: React.DragEvent, e: FileEntry) => {
    const paths = selected.has(e.path) ? selPaths : [e.path]
    if (!selected.has(e.path)) setSelected(new Set([e.path]))
    ev.dataTransfer.setData("application/x-rx-files", JSON.stringify({ serverId, paths }))
    ev.dataTransfer.effectAllowed = "copyMove"
  }
  const onDropOnFolder = async (ev: React.DragEvent, folder: FileEntry) => {
    const raw = ev.dataTransfer.getData("application/x-rx-files")
    if (!raw) return
    ev.preventDefault()
    const data = JSON.parse(raw) as { serverId: number; paths: string[] }
    const paths = data.paths.filter((p) => p !== folder.path && !folder.path.startsWith(p + "/"))
    if (!paths.length) return
    if (data.serverId !== serverId) {
      useFileClipboard.getState().set({ serverId: data.serverId, paths, mode: "copy" })
      return void paste(folder.path)
    }
    const copy = ev.ctrlKey
    const ok = await confirm({ title: t(copy ? "files.dndCopyTitle" : "files.dndMoveTitle", { n: paths.length }), description: <p><Ltr mono>{folder.path}</Ltr></p> })
    if (!ok) return
    await startFileOp(
      { serverId, op: copy ? "copy" : "move", paths, destDir: folder.path, policy: "rename" },
      { okKey: copy ? "files.copied" : "files.moved", title: t(copy ? "fileop.title.copy" : "fileop.title.move", { n: paths.length }) },
    )
  }

  // ------------------------------------------------------------ keyboard
  const onKeyDown = (e: React.KeyboardEvent) => {
    const target = e.target as HTMLElement
    if (target.tagName === "INPUT" || target.tagName === "TEXTAREA") return
    const sc = settings?.shortcuts ?? {}
    const ne = e.nativeEvent
    const idx = entries.findIndex((x) => x.path === cursor)
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault()
      const n = Math.max(0, Math.min(entries.length - 1, idx + (e.key === "ArrowDown" ? 1 : -1)))
      const ent = entries[n]
      if (!ent) return
      setCursor(ent.path)
      setReveal(ent.path)
      if (e.shiftKey && anchor >= 0) setSelected(new Set(entries.slice(Math.min(anchor, n), Math.max(anchor, n) + 1).map((x) => x.path)))
      else {
        setSelected(new Set([ent.path]))
        setAnchor(n)
      }
      return
    }
    if (e.key === "Enter") {
      const ent = entries[idx]
      if (ent) open(ent)
      return
    }
    if (e.key === "Backspace") return goUp()
    if (e.key === "Escape") return setSelected(new Set())
    if (matches(ne, sc["files.rename"] ?? "F2")) return void rename()
    if (matches(ne, sc["files.delete"] ?? "Delete")) return void remove()
    if (matches(ne, sc["files.reload"] ?? "F5") || matches(ne, sc["files.refresh"] ?? "Ctrl+R")) {
      e.preventDefault()
      return refresh()
    }
    if (matches(ne, sc["files.selectAll"] ?? "Ctrl+A")) {
      e.preventDefault()
      return setSelected(new Set(entries.map((x) => x.path)))
    }
    if (matches(ne, sc["files.copy"] ?? "Ctrl+C")) return copyToClip("copy")
    if (matches(ne, sc["files.cut"] ?? "Ctrl+X")) return copyToClip("cut")
    if (matches(ne, sc["files.paste"] ?? "Ctrl+V")) return void paste()
    if (matches(ne, sc["files.address"] ?? "Ctrl+L")) {
      e.preventDefault()
      setAddress(path)
      setEditingAddress(true)
      setTimeout(() => addressRef.current?.select(), 0)
      return
    }
    if (matches(ne, sc["files.find"] ?? "Ctrl+F")) {
      e.preventDefault()
      filterRef.current?.focus()
    }
  }

  // ------------------------------------------------------------ render
  const single = selection.length === 1 ? selection[0] : null
  const ctx = ctxEntry
  const crumbs = P.crumbs(path || "/")
  const totalSize = selection.reduce((a, e) => a + (e.isDir ? 0 : e.size), 0)

  return (
    <div
      ref={rootRef}
      tabIndex={-1}
      onKeyDown={onKeyDown}
      data-drop-server={serverId}
      data-drop-dir-default={path}
      style={{ "--wails-drop-target": "drop" } as React.CSSProperties}
      className="flex h-full min-h-0 flex-col bg-panel outline-none"
    >
      {/* toolbar: wraps to two rows in narrow docks so the address bar never collapses */}
      <div className="flex shrink-0 flex-wrap items-center gap-x-1 gap-y-1.5 border-b border-line px-2 py-1.5">
        <div className="flex shrink-0 items-center gap-0.5">
        <Tip content={t("files.back")}>
          <Button size="icon-sm" variant="ghost" onClick={goBack} disabled={!back.length}>
            <ArrowRightIcon className="hidden rtl:block" />
            <ArrowLeftIcon className="rtl:hidden" />
          </Button>
        </Tip>
        <Tip content={t("files.forward")}>
          <Button size="icon-sm" variant="ghost" onClick={goFwd} disabled={!fwd.length}>
            <ArrowLeftIcon className="hidden rtl:block" />
            <ArrowRightIcon className="rtl:hidden" />
          </Button>
        </Tip>
        <Tip content={t("files.up")}>
          <Button size="icon-sm" variant="ghost" onClick={goUp} disabled={path === "/"}>
            <ArrowUpIcon />
          </Button>
        </Tip>
        <Tip content={t("files.home")}>
          <Button size="icon-sm" variant="ghost" onClick={() => void goHome()}>
            <HomeIcon />
          </Button>
        </Tip>
        <Tip content={t("files.refresh")}>
          <Button size="icon-sm" variant="ghost" onClick={refresh}>
            <RefreshCwIcon className={cn(loading && "animate-spin")} />
          </Button>
        </Tip>
        </div>

        {/* address bar / breadcrumb */}
        <div className="min-w-0 flex-[1_1_12rem]" dir="ltr">
          {editingAddress ? (
            <PathInput
              ref={addressRef}
              serverId={serverId}
              base={path || "/"}
              hidden={hidden}
              value={address}
              onChange={setAddress}
              onSubmit={(v) => {
                setEditingAddress(false)
                navigate(P.clean(v.startsWith("/") ? v : P.join(path, v)))
              }}
              onCancel={() => setEditingAddress(false)}
            />
          ) : (
            <div
              ref={crumbsRef}
              className="flex h-7 cursor-text items-center gap-0.5 overflow-x-auto overflow-y-hidden rounded-[10px] border border-line-2 bg-panel px-2 [scrollbar-width:none] hover:border-ink-4"
              onClick={() => {
                setAddress(path)
                setEditingAddress(true)
              }}
            >
              {crumbs.map((c, i) => (
                <React.Fragment key={c.path}>
                  {i > 1 && <span className="text-ink-4">/</span>}
                  <button
                    type="button"
                    className="shrink-0 truncate rounded px-1 font-mono text-xs text-ink-2 hover:bg-panel-2 hover:text-ink"
                    onClick={(e) => {
                      e.stopPropagation()
                      navigate(c.path)
                    }}
                  >
                    {c.name}
                  </button>
                </React.Fragment>
              ))}
            </div>
          )}
        </div>

        <div className="ms-auto flex shrink-0 items-center gap-0.5">
        <div className="relative w-32 xl:w-40">
          <SearchIcon className="pointer-events-none absolute start-2 top-1/2 size-3.5 -translate-y-1/2 text-ink-4" />
          <Input
            ref={filterRef}
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && filter.trim()) setDialog({ kind: "search", q: filter.trim() })
              if (e.key === "Escape") setFilter("")
            }}
            placeholder={t("files.filter")}
            className="h-7 ps-7 text-xs"
          />
        </div>

        <DropdownMenu>
          <Tip content={t("files.bookmarks")}>
            <DropdownMenuTrigger asChild>
              <Button size="icon-sm" variant="ghost">
                <BookmarkIcon />
              </Button>
            </DropdownMenuTrigger>
          </Tip>
          <DropdownMenuContent align="end" className="w-72">
            <DropdownMenuItem onSelect={() => void addBookmark()}>
              <BookmarkPlusIcon /> {t("files.addBookmark")}
            </DropdownMenuItem>
            {bookmarks.length > 0 && <DropdownMenuSeparator />}
            {bookmarks.map((b) => (
              <DropdownMenuItem key={b.id} onSelect={() => navigate(b.path)}>
                <FolderOpenIcon />
                <span className="min-w-0 flex-1 truncate">{b.name || P.basename(b.path)}</span>
                <span
                  role="button"
                  tabIndex={-1}
                  className="rounded p-0.5 text-ink-4 hover:text-danger"
                  onClick={(e) => {
                    e.stopPropagation()
                    e.preventDefault()
                    void FilesAPI.removeBookmark(b.id).then(() => setBookmarks((l) => l.filter((x) => x.id !== b.id)))
                  }}
                >
                  <XIcon className="size-3" />
                </span>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
        <DropdownMenu onOpenChange={(o) => o && void FilesAPI.pathHistory(serverId).then(setHistory).catch(() => {})}>
          <Tip content={t("files.history")}>
            <DropdownMenuTrigger asChild>
              <Button size="icon-sm" variant="ghost">
                <HistoryIcon />
              </Button>
            </DropdownMenuTrigger>
          </Tip>
          <DropdownMenuContent align="end" className="w-72">
            <DropdownMenuLabel>{t("files.recentPaths")}</DropdownMenuLabel>
            {history.map((h) => (
              <DropdownMenuItem key={h} onSelect={() => navigate(h)}>
                <Ltr mono className="truncate text-xs">
                  {h}
                </Ltr>
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
        <Tip content={hidden ? t("files.hideHidden") : t("files.showHidden")}>
          <Button size="icon-sm" variant={hidden ? "default" : "ghost"} onClick={() => setHidden((v) => !v)}>
            {hidden ? <EyeIcon /> : <EyeOffIcon />}
          </Button>
        </Tip>
        <span className="mx-0.5 h-4 w-px bg-line" />
        <Tip content={t("files.newFolder")}>
          <Button size="icon-sm" variant="ghost" onClick={() => void newFolder()}>
            <FolderPlusIcon />
          </Button>
        </Tip>
        <DropdownMenu>
          <Tip content={t("files.upload")}>
            <DropdownMenuTrigger asChild>
              <Button size="icon-sm" variant="ghost">
                <UploadIcon />
              </Button>
            </DropdownMenuTrigger>
          </Tip>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => void upload(false)}>
              <UploadIcon /> {t("files.uploadFiles")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => void upload(true)}>
              <FolderUpIcon /> {t("files.uploadFolder")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Tip content={t("files.downloadTo")}>
          <Button size="icon-sm" variant="ghost" disabled={!selection.length} onClick={() => void download()}>
            <DownloadIcon />
          </Button>
        </Tip>
        {embedded && onClose && (
          <Tip content={t("common.close")}>
            <Button size="icon-sm" variant="ghost" onClick={onClose}>
              <XIcon />
            </Button>
          </Tip>
        )}
        </div>
      </div>

      {/* list */}
      <ContextMenu onOpenChange={(o) => !o && setCtxEntry(null)}>
        <ContextMenuTrigger asChild>
          <div className="flex min-h-0 flex-1 flex-col">
            {error && !listing ? (
              <EmptyState
                title={errorMessage(error)}
                description={t("files.loadFailed")}
                action={
                  <Button onClick={() => (path ? refresh() : void goHome())}>
                    <RefreshCwIcon /> {t("common.retry")}
                  </Button>
                }
              />
            ) : !listing ? (
              <div className="grid gap-2.5 p-4">
                {Array.from({ length: 8 }).map((_, i) => (
                  <Skeleton key={i} className="h-4" />
                ))}
              </div>
            ) : (
              <>
                {error ? (
                  <div className="flex items-center gap-2 border-b border-line bg-panel-2 px-3 py-1.5 text-xs text-danger">
                    {errorMessage(error)}
                    <Button size="xs" variant="ghost" onClick={refresh}>
                      {t("common.retry")}
                    </Button>
                  </div>
                ) : null}
                {entries.length === 0 ? (
                  <EmptyState title={filter ? t("files.noMatch") : t("files.emptyFolder")} description={filter ? undefined : t("files.emptyHint")} />
                ) : (
                  <FileTable
                    entries={entries}
                    selected={selected}
                    cursor={cursor}
                    sort={sort}
                    compact={embedded}
                    scrollToPath={reveal}
                    onSort={(k) => setSort((s) => ({ key: k, asc: s.key === k ? !s.asc : true }))}
                    onRowMouseDown={onRowMouseDown}
                    onOpen={open}
                    onContext={(e) => setCtxEntry(e)}
                    onDragStartRows={onDragStartRows}
                    onDropOnFolder={(ev, f) => void onDropOnFolder(ev, f)}
                  />
                )}
              </>
            )}
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent className="w-64">
          {ctx ? (
            <>
              <ContextMenuItem onSelect={() => open(ctx)}>
                {ctx.isDir ? <FolderOpenIcon /> : <EditIcon />} {ctx.isDir ? t("files.open") : t("files.edit")}
              </ContextMenuItem>
              {!ctx.isDir && P.isHtml(ctx.name) && (
                <ContextMenuItem onSelect={() => openTab({ kind: "editor", serverId, path: ctx.path, title: ctx.name, preview: true })}>
                  <GlobeIcon /> {t("files.previewHtml")}
                </ContextMenuItem>
              )}
              <ContextMenuItem onSelect={() => void downloadRemote(serverId, selPaths.length ? selPaths : [ctx.path])}>
                <DownloadIcon /> {t("files.downloadTo")}
              </ContextMenuItem>
              <ContextMenuSeparator />
              <ContextMenuItem onSelect={() => copyToClip("copy")} shortcut="Ctrl+C">
                <CopyIcon /> {t("common.copy")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => copyToClip("cut")} shortcut="Ctrl+X">
                <ScissorsIcon /> {t("common.cut")}
              </ContextMenuItem>
              {ctx.isDir && clip && (
                <ContextMenuItem onSelect={() => void paste(ctx.path)}>
                  <ClipboardPasteIcon /> {t("files.pasteInto")}
                </ContextMenuItem>
              )}
              <ContextMenuItem onSelect={() => void moveTo(false)}>
                <FolderInputIcon /> {t("files.moveTo")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void moveTo(true)}>
                <CopyIcon /> {t("files.copyTo")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => setDialog({ kind: "relay", paths: selPaths.length ? selPaths : [ctx.path] })}>
                <SendIcon /> {t("files.sendToServer")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void rename(ctx)} shortcut="F2">
                <EditIcon /> {t("files.rename")}
              </ContextMenuItem>
              <ContextMenuSeparator />
              {!ctx.isDir && P.isArchive(ctx.name) && (
                <ContextMenuItem onSelect={() => setDialog({ kind: "extract", path: ctx.path })}>
                  <PackageOpenIcon /> {t("archive.extract")}
                </ContextMenuItem>
              )}
              <ContextMenuItem onSelect={() => setDialog({ kind: "compress", paths: selPaths.length ? selPaths : [ctx.path] })}>
                <FileArchiveIcon /> {t("archive.compress")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => setDialog({ kind: "perm", paths: selPaths.length ? selPaths : [ctx.path], mode: ctx.perm, owner: `${ctx.owner}:${ctx.group}`, isDir: ctx.isDir })}>
                <ShieldIcon /> {t("files.permissions")}
              </ContextMenuItem>
              {ctx.isDir && (
                <ContextMenuItem onSelect={() => void calcSize(ctx)}>
                  <CalculatorIcon /> {t("files.calcSize")}
                </ContextMenuItem>
              )}
              <ContextMenuItem onSelect={() => void rt.clipboardSet(ctx.path)}>
                <LinkIcon /> {t("files.copyPath")}
              </ContextMenuItem>
              {ctx.isDir && (
                <>
                  <ContextMenuItem onSelect={() => openTerminalHere(ctx.path)}>
                    <SquareTerminalIcon /> {t("files.openTerminalHere")}
                  </ContextMenuItem>
                  <ContextMenuItem onSelect={() => cdInTerminal(ctx.path)}>
                    <TerminalIcon /> {t("files.cdInTerminal")}
                  </ContextMenuItem>
                </>
              )}
              <ContextMenuItem onSelect={() => setDialog({ kind: "props", path: ctx.path })}>
                <InfoIcon /> {t("files.properties")}
              </ContextMenuItem>
              <ContextMenuSeparator />
              <ContextMenuItem variant="danger" onSelect={() => void remove(selection.length ? selection : [ctx])} shortcut="Del">
                <Trash2Icon /> {t("common.delete")}
              </ContextMenuItem>
            </>
          ) : (
            <>
              <ContextMenuItem onSelect={() => void newFolder()}>
                <FolderPlusIcon /> {t("files.newFolder")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void newFile()}>
                <FilePlusIcon /> {t("files.newFile")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void symlink()}>
                <LinkIcon /> {t("files.newSymlink")}
              </ContextMenuItem>
              <ContextMenuSeparator />
              <ContextMenuItem disabled={!clip} onSelect={() => void paste()} shortcut="Ctrl+V">
                <ClipboardPasteIcon /> {t("common.paste")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void upload(false)}>
                <UploadIcon /> {t("files.uploadFiles")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void upload(true)}>
                <FolderUpIcon /> {t("files.uploadFolder")}
              </ContextMenuItem>
              <ContextMenuSeparator />
              <ContextMenuItem onSelect={() => setDialog({ kind: "search", q: "" })}>
                <SearchIcon /> {t("files.searchTitle")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => openTerminalHere(path)}>
                <SquareTerminalIcon /> {t("files.openTerminalHere")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => cdInTerminal(path)}>
                <TerminalIcon /> {t("files.cdInTerminal")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={() => void rt.clipboardSet(path)}>
                <LinkIcon /> {t("files.copyPath")}
              </ContextMenuItem>
              <ContextMenuItem onSelect={refresh} shortcut="F5">
                <RefreshCwIcon /> {t("files.refresh")}
              </ContextMenuItem>
            </>
          )}
        </ContextMenuContent>
      </ContextMenu>

      {/* foot strip */}
      <div className="flex h-7 shrink-0 items-center gap-3 border-t border-line bg-panel-2 px-3 text-[11px] text-ink-3">
        <span className="num">{t("files.itemsCount", { n: num(entries.length) })}</span>
        {selection.length > 0 && (
          <span className="num">
            {t("files.nSelected", { n: num(selection.length) })}
            {totalSize > 0 && ` · ${bytes(totalSize)}`}
          </span>
        )}
        {single && !single.isDir && <Ltr mono className="truncate">{single.path}</Ltr>}
        {listing?.truncated && <span className="text-warn">{t("files.truncated")}</span>}
        {clip && (
          <span className="ms-auto inline-flex items-center gap-1">
            {t(clip.mode === "copy" ? "files.clipCopy" : "files.clipCut", { n: clip.paths.length })}
            <button type="button" className="hover:text-ink" onClick={() => setClip(null)} aria-label={t("common.clear")}>
              <XIcon className="size-3" />
            </button>
          </span>
        )}
      </div>

      {dialog?.kind === "perm" && <PermissionsDialog serverId={serverId} paths={dialog.paths} initialMode={dialog.mode} initialOwner={dialog.owner} isDir={dialog.isDir} onClose={() => setDialog(null)} />}
      {dialog?.kind === "props" && <PropertiesDialog serverId={serverId} path={dialog.path} onClose={() => setDialog(null)} />}
      {dialog?.kind === "extract" && <ExtractDialog serverId={serverId} path={dialog.path} onClose={() => setDialog(null)} onStarted={(jobId) => setDialog({ kind: "job", jobId, title: t("archive.extractTitle") })} />}
      {dialog?.kind === "compress" && <CompressDialog serverId={serverId} paths={dialog.paths} onClose={() => setDialog(null)} onStarted={(jobId) => setDialog({ kind: "job", jobId, title: t("archive.compressTitle") })} />}
      {dialog?.kind === "job" && (
        <ArchiveJobDialog
          jobId={dialog.jobId}
          title={dialog.title}
          onClose={() => {
            setDialog(null)
            refresh()
          }}
        />
      )}
      {dialog?.kind === "search" && (
        <SearchDialog
          serverId={serverId}
          root={path}
          initial={dialog.q}
          onClose={() => setDialog(null)}
          onReveal={(h) => {
            setDialog(null)
            if (h.isDir) navigate(h.path)
            else {
              navigate(P.dirname(h.path))
              setTimeout(() => {
                setSelected(new Set([h.path]))
                setReveal(h.path)
              }, 300)
            }
          }}
        />
      )}
      {dialog?.kind === "relay" && (
        <RelayDialog
          fromServer={serverId}
          paths={dialog.paths}
          onClose={() => setDialog(null)}
          onSend={(target, dir) => {
            setDialog(null)
            useFileClipboard.getState().set({ serverId, paths: dialog.paths, mode: "copy" })
            void pasteInto(target, dir)
          }}
        />
      )}
    </div>
  )
}
