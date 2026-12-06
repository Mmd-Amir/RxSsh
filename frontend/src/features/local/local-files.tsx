import * as React from "react"
import { ArrowUpIcon, ExternalLinkIcon, FolderIcon, FolderPlusIcon, HardDriveIcon, HomeIcon, RefreshCwIcon, Trash2Icon, UploadIcon, EditIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { FilesAPI, LocalAPI } from "@/lib/api"
import { bytes, dateTime } from "@/lib/format"
import type { LocalListing } from "@/lib/types"
import { cn } from "@/lib/utils"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Input, Select } from "@/components/ui/field"
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger } from "@/components/ui/menu"
import { EmptyState, Tip } from "@/components/ui/misc"
import { confirm, promptText } from "@/components/confirm"
import { toastError } from "@/components/toast"
import { EntryIcon } from "@/features/files/file-table"
import { uploadLocal } from "@/features/files/ops"

/** Optional local (Windows) file manager with "upload to server". */
export function LocalFiles() {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const [listing, setListing] = React.useState<LocalListing | null>(null)
  const [drives, setDrives] = React.useState<string[]>([])
  const [sel, setSel] = React.useState<Set<string>>(new Set())
  const [error, setError] = React.useState<unknown>(null)
  const [target, setTarget] = React.useState<number>(servers[0]?.id ?? 0)
  const [remoteDir, setRemoteDir] = React.useState("")

  const load = React.useCallback(async (p: string) => {
    try {
      setListing(await LocalAPI.list(p, false))
      setSel(new Set())
      setError(null)
    } catch (e) {
      setError(e)
    }
  }, [])
  React.useEffect(() => {
    LocalAPI.drives().then(setDrives).catch(() => {})
    LocalAPI.home().then((h) => void load(h))
  }, [load])
  React.useEffect(() => {
    if (!target) return
    FilesAPI.home(target).then(setRemoteDir).catch(() => setRemoteDir("/"))
  }, [target])

  const selected = [...sel]
  const remove = async () => {
    if (!selected.length) return
    if (!(await confirm({ title: t("local.deleteTitle", { n: selected.length }), description: t("local.deleteBody"), detail: selected.join("\n"), danger: true, confirmLabel: t("common.delete") }))) return
    try {
      await LocalAPI.remove(selected)
      if (listing) void load(listing.path)
    } catch (e) {
      toastError(e)
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-panel">
      <div className="flex h-10 shrink-0 items-center gap-1 border-b border-line px-2">
        <Button size="icon-sm" variant="ghost" disabled={!listing?.parent} onClick={() => listing?.parent && void load(listing.parent)} aria-label={t("files.up")}>
          <ArrowUpIcon />
        </Button>
        <Button size="icon-sm" variant="ghost" onClick={() => void LocalAPI.home().then(load)} aria-label={t("files.home")}>
          <HomeIcon />
        </Button>
        <Button size="icon-sm" variant="ghost" onClick={() => listing && void load(listing.path)} aria-label={t("files.refresh")}>
          <RefreshCwIcon />
        </Button>
        <Select value="" onChange={(e) => e.target.value && void load(e.target.value)} className="w-24" aria-label={t("local.drives")}>
          <option value="">{t("local.drives")}</option>
          {drives.map((d) => (
            <option key={d} value={d}>
              {d}
            </option>
          ))}
        </Select>
        <Input ltr className="mx-1 h-7 flex-1 font-mono text-xs" value={listing?.path ?? ""} onChange={(e) => setListing((l) => (l ? { ...l, path: e.target.value } : l))} onKeyDown={(e) => e.key === "Enter" && listing && void load(listing.path)} />
        <Tip content={t("files.newFolder")}>
          <Button
            size="icon-sm"
            variant="ghost"
            onClick={async () => {
              const n = await promptText({ title: t("files.newFolder"), ltr: true })
              if (n && listing) await LocalAPI.mkdir(listing.path, n).then(() => load(listing.path)).catch(toastError)
            }}
          >
            <FolderPlusIcon />
          </Button>
        </Tip>
      </div>
      <div className="flex shrink-0 items-center gap-2 border-b border-line bg-panel-2 px-3 py-1.5 text-xs">
        <span className="text-ink-3">{t("local.uploadTo")}</span>
        <Select value={target} onChange={(e) => setTarget(Number(e.target.value))} className="w-44">
          {servers.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </Select>
        <Input ltr className="h-7 flex-1 font-mono text-xs" value={remoteDir} onChange={(e) => setRemoteDir(e.target.value)} />
        <Button size="sm" variant="primary" disabled={!selected.length || !target || !remoteDir.startsWith("/")} onClick={() => void uploadLocal(target, selected, remoteDir)}>
          <UploadIcon /> {t("files.upload")}
        </Button>
      </div>
      <ContextMenu>
        <ContextMenuTrigger asChild>
          <div className="min-h-0 flex-1 overflow-auto">
            {error ? (
              <EmptyState title={String((error as Error)?.message ?? error)} />
            ) : (
              <ul>
                {listing?.entries.map((e) => (
                  <li
                    key={e.path}
                    onMouseDown={(ev) => {
                      const next = ev.ctrlKey ? new Set(sel) : new Set<string>()
                      if (ev.ctrlKey && next.has(e.path)) next.delete(e.path)
                      else next.add(e.path)
                      setSel(next)
                    }}
                    onDoubleClick={() => (e.isDir ? void load(e.path) : void LocalAPI.open(e.path))}
                    className={cn("grid h-7 cursor-default grid-cols-[minmax(0,1fr)_90px_140px] items-center gap-3 px-3 text-[0.8125rem]", sel.has(e.path) ? "bg-panel-3" : "hover:bg-panel-2")}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      {e.isDir ? <FolderIcon className="size-4 text-ink-2" /> : <EntryIcon e={{ name: e.name, isDir: false, isLink: false }} />}
                      <bdi className="truncate">{e.name}</bdi>
                    </span>
                    <span className="text-end text-xs text-ink-2 num">{e.isDir ? "—" : bytes(e.size)}</span>
                    <span className="text-xs text-ink-3 num">{dateTime(e.modTime)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuItem disabled={selected.length !== 1} onSelect={() => void LocalAPI.reveal(selected[0])}>
            <ExternalLinkIcon /> {t("local.reveal")}
          </ContextMenuItem>
          <ContextMenuItem
            disabled={selected.length !== 1}
            onSelect={async () => {
              const cur = listing?.entries.find((x) => x.path === selected[0])
              const n = await promptText({ title: t("files.rename"), initial: cur?.name, ltr: true, selectStem: true })
              if (n && listing) await LocalAPI.rename(selected[0], n).then(() => load(listing.path)).catch(toastError)
            }}
          >
            <EditIcon /> {t("files.rename")}
          </ContextMenuItem>
          <ContextMenuSeparator />
          <ContextMenuItem variant="danger" disabled={!selected.length} onSelect={() => void remove()}>
            <Trash2Icon /> {t("common.delete")}
          </ContextMenuItem>
        </ContextMenuContent>
      </ContextMenu>
      <div className="flex h-7 items-center gap-2 border-t border-line bg-panel-2 px-3 text-[11px] text-ink-3">
        <HardDriveIcon className="size-3" /> {t("local.footer")}
      </div>
    </div>
  )
}
