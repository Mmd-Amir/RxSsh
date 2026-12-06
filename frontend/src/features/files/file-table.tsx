import * as React from "react"
import { useVirtualizer } from "@tanstack/react-virtual"
import { ArrowDownIcon, ArrowUpIcon, FileArchiveIcon, FileCodeIcon, FileIcon, FileImageIcon, FileTextIcon, FolderIcon, LinkIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { bytes, dateTime } from "@/lib/format"
import { ext, isArchive, isImage } from "@/lib/path"
import type { FileEntry } from "@/lib/types"
import { cn } from "@/lib/utils"

export type SortKey = "name" | "size" | "modTime" | "perm" | "owner" | "type"

export function sortEntries(list: FileEntry[], key: SortKey, asc: boolean): FileEntry[] {
  const dir = asc ? 1 : -1
  const out = [...list]
  out.sort((a, b) => {
    if (a.isDir !== b.isDir) return a.isDir ? -1 : 1
    let r = 0
    switch (key) {
      case "size":
        r = a.size - b.size
        break
      case "modTime":
        r = a.modTime - b.modTime
        break
      case "perm":
        r = a.perm.localeCompare(b.perm)
        break
      case "owner":
        r = a.owner.localeCompare(b.owner)
        break
      case "type":
        r = ext(a.name).localeCompare(ext(b.name))
        break
    }
    if (r === 0) r = a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" })
    return r * dir
  })
  return out
}

const CODE_EXT = ["js", "ts", "tsx", "jsx", "go", "py", "sh", "json", "yaml", "yml", "toml", "xml", "html", "css", "conf", "ini", "env", "php", "rb", "rs", "java", "c", "h", "cpp", "sql", "lua"]

export function EntryIcon({ e, className }: { e: Pick<FileEntry, "name" | "isDir" | "isLink">; className?: string }) {
  const cls = cn("size-4 shrink-0", className)
  if (e.isDir) return <FolderIcon className={cn(cls, "text-ink-2")} />
  if (isArchive(e.name)) return <FileArchiveIcon className={cn(cls, "text-ink-3")} />
  if (isImage(e.name)) return <FileImageIcon className={cn(cls, "text-ink-3")} />
  const x = ext(e.name)
  if (CODE_EXT.includes(x)) return <FileCodeIcon className={cn(cls, "text-ink-3")} />
  if (["txt", "md", "log", "csv"].includes(x)) return <FileTextIcon className={cn(cls, "text-ink-3")} />
  return <FileIcon className={cn(cls, "text-ink-3")} />
}

interface Props {
  entries: FileEntry[]
  selected: Set<string>
  cursor: string | null
  sort: { key: SortKey; asc: boolean }
  onSort(key: SortKey): void
  onRowMouseDown(e: React.MouseEvent, entry: FileEntry, index: number): void
  onOpen(entry: FileEntry): void
  onContext(entry: FileEntry | null): void
  onDragStartRows(e: React.DragEvent, entry: FileEntry): void
  onDropOnFolder(e: React.DragEvent, entry: FileEntry): void
  compact?: boolean
  scrollToPath?: string | null
}

const ROW = 30

export function FileTable({ entries, selected, cursor, sort, onSort, onRowMouseDown, onOpen, onContext, onDragStartRows, onDropOnFolder, compact, scrollToPath }: Props) {
  const { t } = useTranslation()
  const parentRef = React.useRef<HTMLDivElement>(null)
  const [dragOver, setDragOver] = React.useState<string | null>(null)
  const virt = useVirtualizer({ count: entries.length, getScrollElement: () => parentRef.current, estimateSize: () => ROW, overscan: 12 })

  React.useEffect(() => {
    if (!scrollToPath) return
    const i = entries.findIndex((e) => e.path === scrollToPath)
    if (i >= 0) virt.scrollToIndex(i, { align: "auto" })
  }, [scrollToPath, entries, virt])

  const cols = compact ? "grid-cols-[minmax(0,1fr)_84px_120px]" : "grid-cols-[minmax(0,1fr)_92px_140px_96px_120px]"
  const Head = ({ k, label, className }: { k: SortKey; label: string; className?: string }) => (
    <button type="button" onClick={() => onSort(k)} className={cn("flex items-center gap-1 truncate text-start text-xs text-ink-3 hover:text-ink", className)}>
      {label}
      {sort.key === k && (sort.asc ? <ArrowUpIcon className="size-3" /> : <ArrowDownIcon className="size-3" />)}
    </button>
  )

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className={cn("grid h-8 shrink-0 items-center gap-3 border-b border-line px-3", cols)}>
        <Head k="name" label={t("files.col.name")} />
        <Head k="size" label={t("files.col.size")} className="justify-end" />
        <Head k="modTime" label={t("files.col.modified")} />
        {!compact && <Head k="perm" label={t("files.col.perm")} />}
        {!compact && <Head k="owner" label={t("files.col.owner")} />}
      </div>
      <div
        ref={parentRef}
        className="relative min-h-0 flex-1 overflow-auto"
        onContextMenu={(e) => {
          if ((e.target as HTMLElement).closest("[data-row]")) return
          onContext(null)
        }}
      >
        <div style={{ height: virt.getTotalSize(), position: "relative" }}>
          {virt.getVirtualItems().map((vi) => {
            const e = entries[vi.index]
            const isSel = selected.has(e.path)
            return (
              <div
                key={e.path}
                data-row
                data-path={e.path}
                data-drop-dir={e.isDir ? e.path : undefined}
                style={{ position: "absolute", top: 0, insetInlineStart: 0, width: "100%", height: ROW, transform: `translateY(${vi.start}px)`, ...(e.isDir ? ({ "--wails-drop-target": "drop" } as React.CSSProperties) : {}) }}
                className={cn(
                  "grid cursor-default items-center gap-3 px-3 text-[0.8125rem]",
                  cols,
                  isSel ? "bg-panel-3" : "hover:bg-panel-2",
                  cursor === e.path && "outline outline-1 -outline-offset-1 outline-line-2",
                  dragOver === e.path && "bg-panel-3 outline outline-1 -outline-offset-1 outline-ink-3",
                  e.hidden && "text-ink-3",
                )}
                draggable
                onMouseDown={(ev) => onRowMouseDown(ev, e, vi.index)}
                onDoubleClick={() => onOpen(e)}
                onContextMenu={() => onContext(e)}
                onDragStart={(ev) => onDragStartRows(ev, e)}
                onDragOver={(ev) => {
                  if (!e.isDir || !ev.dataTransfer.types.includes("application/x-rx-files")) return
                  ev.preventDefault()
                  ev.dataTransfer.dropEffect = ev.ctrlKey ? "copy" : "move"
                  setDragOver(e.path)
                }}
                onDragLeave={() => setDragOver((p) => (p === e.path ? null : p))}
                onDrop={(ev) => {
                  setDragOver(null)
                  if (e.isDir) onDropOnFolder(ev, e)
                }}
              >
                <span className="flex min-w-0 items-center gap-2">
                  <EntryIcon e={e} />
                  <bdi className="truncate" title={e.name}>
                    {e.name}
                  </bdi>
                  {e.isLink && (
                    <span className={cn("inline-flex shrink-0 items-center gap-1 text-[11px]", e.linkBroken ? "text-danger" : "text-ink-4")} title={e.linkTarget}>
                      <LinkIcon className="size-3" />
                      <bdi dir="ltr" className="max-w-40 truncate">
                        {e.linkTarget}
                      </bdi>
                    </span>
                  )}
                </span>
                <span className="truncate text-end text-xs text-ink-2 num">{e.isDir ? "—" : bytes(e.size)}</span>
                <span className="truncate text-xs text-ink-3 num">{dateTime(e.modTime)}</span>
                {!compact && (
                  <span dir="ltr" className="truncate text-start font-mono text-[11px] text-ink-3" title={e.modeString}>
                    {e.perm} {e.modeString.slice(-9)}
                  </span>
                )}
                {!compact && (
                  <span dir="ltr" className="truncate text-start text-xs text-ink-3">
                    {e.owner}:{e.group}
                  </span>
                )}
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}
