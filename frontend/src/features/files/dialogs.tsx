import * as React from "react"
import { FileArchiveIcon, FolderIcon, LoaderIcon, SearchIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { ArchiveAPI, FilesAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import { bytes, dateTime, num } from "@/lib/format"
import * as P from "@/lib/path"
import type { ArchiveEntry, ArchivePreview, ArchiveProgress, ArchiveTools, Properties, SearchHit } from "@/lib/types"
import { cn } from "@/lib/utils"
import { on, rt } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Checkbox, Field, Input, Select, SwitchRow } from "@/components/ui/field"
import { EmptyState, Ltr, Progress, Skeleton } from "@/components/ui/misc"
import { toast, toastError } from "@/components/toast"
import { reportResults } from "./ops"
import { EntryIcon } from "./file-table"

// ---------------------------------------------------------------- chmod / chown

const BITS = [
  ["owner", 0o400, 0o200, 0o100],
  ["group", 0o040, 0o020, 0o010],
  ["others", 0o004, 0o002, 0o001],
] as const

export function PermissionsDialog({ serverId, paths, initialMode, initialOwner, isDir, onClose, onDone }: { serverId: number; paths: string[]; initialMode: string; initialOwner: string; isDir: boolean; onClose(): void; onDone(): void }) {
  const { t } = useTranslation()
  const [mode, setMode] = React.useState(parseInt(initialMode || "0644", 8) & 0o7777)
  const [text, setText] = React.useState((initialMode || "0644").padStart(4, "0"))
  const [recursive, setRecursive] = React.useState(false)
  const [owner, setOwner] = React.useState(initialOwner)
  const [busy, setBusy] = React.useState(false)
  const setFromBits = (m: number) => {
    setMode(m)
    setText(m.toString(8).padStart(4, "0"))
  }
  const apply = async () => {
    setBusy(true)
    try {
      if (!/^[0-7]{3,4}$/.test(text)) throw new Error(JSON.stringify({ code: "invalid_input", detail: "mode" }))
      const res = await FilesAPI.chmod(serverId, paths, text, recursive)
      reportResults(res, "files.permChanged")
      if (owner.trim() && owner.trim() !== initialOwner) {
        const r2 = await FilesAPI.chown(serverId, paths, owner.trim(), recursive)
        reportResults(r2, "files.ownerChanged")
      }
      onDone()
      onClose()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="sm">
        <DialogHeader title={t("perm.title")} description={paths.length === 1 ? <Ltr mono>{paths[0]}</Ltr> : t("files.nSelected", { n: paths.length })} />
        <DialogBody className="grid gap-4">
          <table className="w-full text-[0.8125rem]">
            <thead>
              <tr className="text-xs text-ink-3">
                <th className="py-1 text-start font-normal" />
                <th className="font-normal">{t("perm.read")}</th>
                <th className="font-normal">{t("perm.write")}</th>
                <th className="font-normal">{t("perm.exec")}</th>
              </tr>
            </thead>
            <tbody>
              {BITS.map(([who, r, w, x]) => (
                <tr key={who} className="border-t border-line">
                  <td className="py-2">{t(`perm.${who}`)}</td>
                  {[r, w, x].map((bit) => (
                    <td key={bit} className="text-center">
                      <Checkbox checked={(mode & bit) !== 0} onCheckedChange={(v) => setFromBits(v ? mode | bit : mode & ~bit)} />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("perm.octal")}>
              <Input
                ltr
                value={text}
                maxLength={4}
                onChange={(e) => {
                  setText(e.target.value)
                  if (/^[0-7]{3,4}$/.test(e.target.value)) setMode(parseInt(e.target.value, 8))
                }}
              />
            </Field>
            <Field label={t("perm.owner")} help={t("perm.ownerHelp")}>
              <Input ltr value={owner} placeholder="user:group" onChange={(e) => setOwner(e.target.value)} />
            </Field>
          </div>
          {isDir && <SwitchRow label={t("perm.recursive")} help={t("perm.recursiveHelp")} checked={recursive} onCheckedChange={setRecursive} />}
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={() => void apply()} disabled={busy}>
            {busy && <LoaderIcon className="animate-spin" />}
            {t("common.apply")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---------------------------------------------------------------- properties

export function PropertiesDialog({ serverId, path, onClose }: { serverId: number; path: string; onClose(): void }) {
  const { t } = useTranslation()
  const [p, setP] = React.useState<Properties | null>(null)
  const [size, setSize] = React.useState<number | null>(null)
  const [sizing, setSizing] = React.useState(false)
  React.useEffect(() => {
    FilesAPI.properties(serverId, path).then(setP).catch((e) => {
      toastError(e)
      onClose()
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serverId, path])
  const calc = async () => {
    setSizing(true)
    try {
      setSize(await FilesAPI.dirSize(serverId, path))
    } catch (e) {
      toastError(e)
    } finally {
      setSizing(false)
    }
  }
  const rows: [string, React.ReactNode][] = p
    ? [
        [t("props.path"), <Ltr mono className="break-all selectable">{p.path}</Ltr>],
        [t("props.realPath"), <Ltr mono className="break-all selectable">{p.realPath}</Ltr>],
        [t("props.type"), p.isDir ? t("props.folder") : p.description || p.mime || t("props.file")],
        [t("props.mime"), <Ltr mono>{p.mime || "—"}</Ltr>],
        [
          t("props.size"),
          p.isDir ? (
            size !== null ? (
              <span className="num">{bytes(size)} ({num(size)} B)</span>
            ) : (
              <Button size="xs" onClick={() => void calc()} disabled={sizing}>
                {sizing && <LoaderIcon className="animate-spin" />}
                {t("files.calcSize")}
              </Button>
            )
          ) : (
            <span className="num">{bytes(p.size)} ({num(p.size)} B)</span>
          ),
        ],
        [t("props.modified"), <span className="num">{dateTime(p.modTime)}</span>],
        [t("props.perm"), <Ltr mono>{p.perm} {p.modeString}</Ltr>],
        [t("props.owner"), <Ltr mono>{p.owner} ({p.uid}) : {p.group} ({p.gid})</Ltr>],
        ...(p.isLink ? ([[t("props.link"), <Ltr mono className="break-all">{p.linkTarget}</Ltr>]] as [string, React.ReactNode][]) : []),
      ]
    : []
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="md">
        <DialogHeader title={<span className="inline-flex items-center gap-2">{p && <EntryIcon e={p} />}{P.basename(path)}</span>} description={t("props.title")} />
        <DialogBody>
          {!p ? (
            <div className="grid gap-3">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-4" />
              ))}
            </div>
          ) : (
            <dl className="grid grid-cols-[140px_1fr] gap-x-4 gap-y-2.5 text-[0.8125rem]">
              {rows.map(([k, v], i) => (
                <React.Fragment key={i}>
                  <dt className="text-ink-3">{k}</dt>
                  <dd className="min-w-0">{v}</dd>
                </React.Fragment>
              ))}
            </dl>
          )}
        </DialogBody>
        <DialogFooter>
          <Button onClick={() => void rt.clipboardSet(path)}>{t("files.copyPath")}</Button>
          <Button variant="primary" onClick={onClose}>
            {t("common.close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---------------------------------------------------------------- archives

function useTools(serverId: number) {
  const [tools, setTools] = React.useState<ArchiveTools | null>(null)
  const [error, setError] = React.useState<unknown>(null)
  React.useEffect(() => {
    ArchiveAPI.tools(serverId, false).then(setTools).catch(setError)
  }, [serverId])
  return { tools, error }
}

export function ExtractDialog({ serverId, path, onClose, onStarted }: { serverId: number; path: string; onClose(): void; onStarted(jobId: string, dest: string): void }) {
  const { t } = useTranslation()
  const [mode, setMode] = React.useState<"here" | "folder" | "custom">("folder")
  const [dest, setDest] = React.useState(P.dirname(path))
  const [overwrite, setOverwrite] = React.useState(false)
  const [preview, setPreview] = React.useState<ArchivePreview | null>(null)
  const [listErr, setListErr] = React.useState<unknown>(null)
  const [busy, setBusy] = React.useState(false)
  const { tools, error } = useTools(serverId)
  React.useEffect(() => {
    if (P.ext(path) === "gz") return setPreview({ entries: [], count: 0, size: 0, sizeKnown: false, truncated: false })
    ArchiveAPI.list(serverId, path).then(setPreview).catch(setListErr)
  }, [serverId, path])
  const entries: ArchiveEntry[] | null = preview?.entries ?? null
  const start = async () => {
    setBusy(true)
    try {
      const id = await ArchiveAPI.extract({ serverId, archive: path, dest, mode, overwrite })
      onStarted(id, mode === "custom" ? dest : P.dirname(path))
      onClose()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  const fmt = P.ext(path)
  const supported = tools?.extract?.some((f) => f === fmt || (fmt === "tbz2" && f === "tar.bz2") || (fmt === "txz" && f === "tar.xz"))
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="lg">
        <DialogHeader title={t("archive.extractTitle")} description={<Ltr mono>{path}</Ltr>} />
        <DialogBody className="grid gap-4">
          {error ? <p className="text-[0.8125rem] text-danger">{errorMessage(error)}</p> : null}
          {tools && !supported && <p className="rounded-[10px] border border-warn/40 px-3 py-2 text-[0.8125rem] text-warn">{t("archive.toolMissing", { format: fmt })}</p>}
          <div className="grid gap-2">
            {(["folder", "here", "custom"] as const).map((m) => (
              <label key={m} className="flex cursor-pointer items-center gap-2 text-[0.8125rem]">
                <input type="radio" name="mode" checked={mode === m} onChange={() => setMode(m)} className="accent-[var(--ink)]" />
                {t(`archive.mode.${m}`)}
              </label>
            ))}
            {mode === "custom" && <Input ltr value={dest} onChange={(e) => setDest(e.target.value)} />}
          </div>
          <SwitchRow label={t("archive.overwrite")} help={t("archive.overwriteHelp")} checked={overwrite} onCheckedChange={setOverwrite} />
          <div className="grid gap-1.5">
            <p className="text-xs text-ink-3">{t("archive.contents")}</p>
            <div className="max-h-56 overflow-auto rounded-[10px] border border-line">
              {listErr ? (
                <p className="px-3 py-3 text-[0.8125rem] text-danger">{errorMessage(listErr)}</p>
              ) : !entries ? (
                <div className="grid gap-2 p-3">
                  <Skeleton />
                  <Skeleton />
                  <Skeleton />
                </div>
              ) : entries.length === 0 ? (
                <p className="px-3 py-3 text-[0.8125rem] text-ink-3">{t("archive.singleFile")}</p>
              ) : (
                <ul dir="ltr" className="divide-y divide-line text-xs">
                  {entries.map((e, i) => (
                    <li key={i} className="flex items-center gap-2 px-3 py-1.5">
                      {e.isDir ? <FolderIcon className="size-3.5 text-ink-3" /> : <FileArchiveIcon className="size-3.5 text-ink-4" />}
                      <span className="flex-1 truncate font-mono">{e.name}</span>
                      {!e.isDir && <span className="text-ink-3 num">{bytes(e.size)}</span>}
                    </li>
                  ))}
                </ul>
              )}
            </div>
            {preview && preview.count > 0 && (
              <p className="text-xs text-ink-3">
                {preview.truncated
                  ? t("archive.entriesFirst", { n: num(preview.count) })
                  : preview.sizeKnown
                    ? t("archive.entriesSize", { n: num(preview.count), size: bytes(preview.size) })
                    : t("archive.entries", { n: num(preview.count) })}
              </p>
            )}
          </div>
          <p className="text-xs leading-relaxed text-ink-3">{t("archive.extractNote")}</p>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={() => void start()} disabled={busy || !supported || !!listErr}>
            {busy && <LoaderIcon className="animate-spin" />}
            {t("archive.extract")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

export function CompressDialog({ serverId, paths, onClose, onStarted }: { serverId: number; paths: string[]; onClose(): void; onStarted(jobId: string): void }) {
  const { t } = useTranslation()
  const { tools, error } = useTools(serverId)
  const base = paths.length === 1 ? P.basename(paths[0]) : P.basename(P.dirname(paths[0])) || "archive"
  const [format, setFormat] = React.useState("tar.gz")
  const [name, setName] = React.useState(base)
  const [level, setLevel] = React.useState(6)
  const [busy, setBusy] = React.useState(false)
  const formats = tools?.create ?? []
  React.useEffect(() => {
    if (formats.length && !formats.includes(format)) setFormat(formats[0])
  }, [formats, format])
  const out = P.join(P.dirname(paths[0]), `${name}.${format}`)
  const start = async () => {
    setBusy(true)
    try {
      const id = await ArchiveAPI.compress({ serverId, paths, output: out, format, level })
      onStarted(id)
      onClose()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="md">
        <DialogHeader title={t("archive.compressTitle")} description={t("files.nSelected", { n: paths.length })} />
        <DialogBody className="grid gap-4">
          {error ? <p className="text-[0.8125rem] text-danger">{errorMessage(error)}</p> : null}
          {tools && formats.length === 0 && <p className="text-[0.8125rem] text-warn">{t("archive.noCreateTools")}</p>}
          <div className="grid grid-cols-[1fr_140px] gap-3">
            <Field label={t("archive.name")}>
              <Input ltr value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <Field label={t("archive.format")}>
              <Select value={format} onChange={(e) => setFormat(e.target.value)}>
                {formats.map((f) => (
                  <option key={f} value={f}>
                    {f.toUpperCase()}
                  </option>
                ))}
              </Select>
            </Field>
          </div>
          <Field label={t("archive.level", { n: level })} help={t("archive.levelHelp")}>
            <input type="range" min={1} max={9} value={level} onChange={(e) => setLevel(Number(e.target.value))} className="accent-[var(--ink)]" />
          </Field>
          <p className="text-xs text-ink-3">
            {t("archive.output")}: <Ltr mono>{out}</Ltr>
          </p>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={() => void start()} disabled={busy || !formats.includes(format) || !name.trim()}>
            {busy && <LoaderIcon className="animate-spin" />}
            {t("archive.compress")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** Live progress/output of an archive job, with cancel. */
export function ArchiveJobDialog({ jobId, title, onClose }: { jobId: string; title: string; onClose(done: boolean): void }) {
  const { t } = useTranslation()
  const [p, setP] = React.useState<ArchiveProgress>({ jobId, percent: -1 })
  const [lines, setLines] = React.useState<string[]>([])
  const [stopping, setStopping] = React.useState(false)
  React.useEffect(() => {
    return on<ArchiveProgress>("archive:progress", (ev) => {
      if (ev.jobId !== jobId) return
      // Log-line events carry no percentage or current file: keep the last known ones.
      setP((prev) => {
        const keep = !ev.done && ev.phase === "running" && ev.percent < 0
        return {
          ...ev,
          percent: keep && prev.percent >= 0 ? prev.percent : ev.percent,
          current: ev.current ?? (keep ? prev.current : undefined),
          currentPct: ev.currentPct ?? (keep ? prev.currentPct : undefined),
        }
      })
      if (ev.line) setLines((l) => [...l.slice(-300), ev.line as string])
      if (ev.output) setLines(ev.output.split("\n"))
    })
  }, [jobId])
  React.useEffect(() => {
    if (p.done && !p.error && !p.cancelled) toast({ kind: "success", title: t("archive.done") })
  }, [p.done, p.error, p.cancelled, t])
  // While running, the last known phase decides the status line.
  const status = p.done
    ? p.error
      ? t("archive.failed")
      : p.cancelled
        ? t("archive.cancelled")
        : t("archive.done")
    : p.phase === "checking"
      ? p.checked
        ? t("archive.phase.checkingN", { n: num(p.checked) })
        : t("archive.phase.checking")
      : p.phase === "finishing"
        ? t("archive.phase.finishing")
      : p.phase === "reconnecting"
        ? t("archive.phase.reconnecting")
        : p.phase === "retrying"
          ? t("archive.phase.retrying")
          : p.percent >= 0
            ? t("archive.phase.runningPct", { n: p.percent })
            : t("archive.running")
  return (
    <Dialog open onOpenChange={(o) => !o && onClose(!!p.done)}>
      <DialogContent size="lg">
        <DialogHeader title={title} description={status} />
        <DialogBody className="grid gap-3">
          <Progress
            value={p.percent < 0 ? (p.done ? 100 : 30) : p.percent}
            tone={p.error ? "danger" : p.done ? "ok" : p.phase === "reconnecting" ? "warn" : "ink"}
            className={cn(p.percent < 0 && !p.done && "animate-pulse")}
          />
          {p.error && <p className="text-[0.8125rem] text-danger">{errorMessage(new Error(p.error))}</p>}
          {!p.done && p.phase === "running" && p.current && (
            <div className="grid gap-1.5 rounded-[10px] border border-line px-3 py-2">
              <div className="flex items-center gap-2 text-xs">
                <span className="shrink-0 text-ink-3">{t("archive.currentFile")}</span>
                <Ltr mono className="min-w-0 flex-1 truncate text-ink-2">
                  {p.current}
                </Ltr>
                {p.currentPct !== undefined && p.currentPct >= 0 && <span className="shrink-0 text-ink-2 num">{p.currentPct}%</span>}
              </div>
              {p.currentPct !== undefined && p.currentPct >= 0 && <Progress value={p.currentPct} />}
            </div>
          )}
          {p.done && (p.cancelled || p.error) && p.cleaned && <p className="text-[0.8125rem] text-ink-2">{t("archive.cleaned")}</p>}
          {!p.done && <p className="text-xs text-ink-3">{t("archive.background")}</p>}
          <pre dir="ltr" className="h-64 overflow-auto rounded-[10px] border border-line bg-panel-2 p-2.5 font-mono text-[11px] leading-relaxed whitespace-pre-wrap text-ink-2 selectable">
            {lines.join("\n")}
          </pre>
        </DialogBody>
        <DialogFooter>
          {!p.done ? (
            <>
              <Button variant="ghost" onClick={() => onClose(false)}>
                {t("archive.hide")}
              </Button>
              <Button
                variant="danger"
                disabled={stopping}
                onClick={() => {
                  setStopping(true)
                  void ArchiveAPI.cancel(jobId)
                }}
              >
                {stopping && <LoaderIcon className="animate-spin" />}
                {stopping ? t("archive.stopping") : t("common.cancel")}
              </Button>
            </>
          ) : (
            <Button variant="primary" onClick={() => onClose(true)}>
              {t("common.close")}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

// ---------------------------------------------------------------- search

export function SearchDialog({ serverId, root, initial, onClose, onReveal }: { serverId: number; root: string; initial: string; onClose(): void; onReveal(hit: SearchHit): void }) {
  const { t } = useTranslation()
  const [q, setQ] = React.useState(initial)
  const [recursive, setRecursive] = React.useState(true)
  const [hits, setHits] = React.useState<SearchHit[] | null>(null)
  const [busy, setBusy] = React.useState(false)
  const run = async () => {
    if (!q.trim()) return
    setBusy(true)
    try {
      setHits(await FilesAPI.search(serverId, root, q.trim(), recursive))
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  React.useEffect(() => {
    if (initial) void run()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="lg">
        <DialogHeader title={t("files.searchTitle")} description={<span>{t("files.searchIn")} <Ltr mono>{root}</Ltr></span>} />
        <DialogBody className="grid gap-3">
          <form
            className="flex items-center gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              void run()
            }}
          >
            <Input ltr autoFocus value={q} placeholder="*.log" onChange={(e) => setQ(e.target.value)} />
            <label className="flex shrink-0 items-center gap-1.5 text-xs text-ink-2">
              <Checkbox checked={recursive} onCheckedChange={(v) => setRecursive(v === true)} />
              {t("files.recursive")}
            </label>
            <Button type="submit" variant="primary" disabled={busy}>
              {busy ? <LoaderIcon className="animate-spin" /> : <SearchIcon />}
              {t("common.search")}
            </Button>
          </form>
          <div className="h-80 overflow-auto rounded-[10px] border border-line">
            {hits === null ? (
              <EmptyState icon={<SearchIcon />} title={t("files.searchHint")} />
            ) : hits.length === 0 ? (
              <EmptyState title={t("files.noResults")} />
            ) : (
              <ul className="divide-y divide-line">
                {hits.map((h) => (
                  <li key={h.path}>
                    <button type="button" onDoubleClick={() => onReveal(h)} onClick={() => onReveal(h)} className="flex w-full items-center gap-2 px-3 py-1.5 text-start text-[0.8125rem] hover:bg-panel-2">
                      <EntryIcon e={{ name: h.name, isDir: h.isDir, isLink: false }} />
                      <Ltr mono className="min-w-0 flex-1 truncate text-xs">
                        {h.path}
                      </Ltr>
                      {!h.isDir && <span className="text-xs text-ink-3 num">{bytes(h.size)}</span>}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
          {hits && <p className="text-xs text-ink-3">{t("files.resultsCount", { n: num(hits.length) })}</p>}
        </DialogBody>
      </DialogContent>
    </Dialog>
  )
}

// ---------------------------------------------------------------- send to other server

export function RelayDialog({ fromServer, paths, onClose, onSend }: { fromServer: number; paths: string[]; onClose(): void; onSend(serverId: number, dir: string): void }) {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers.filter((x) => x.id !== fromServer))
  const [target, setTarget] = React.useState(servers[0]?.id ?? 0)
  const [dir, setDir] = React.useState("/tmp")
  React.useEffect(() => {
    if (!target) return
    FilesAPI.home(target)
      .then((h) => setDir(h))
      .catch(() => {})
  }, [target])
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="md">
        <DialogHeader title={t("relay.title")} description={t("relay.description", { n: paths.length })} />
        <DialogBody className="grid gap-3">
          <Field label={t("relay.target")}>
            <Select value={target} onChange={(e) => setTarget(Number(e.target.value))}>
              {servers.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name} ({s.host})
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("relay.folder")} help={t("relay.help")}>
            <Input ltr value={dir} onChange={(e) => setDir(e.target.value)} />
          </Field>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" disabled={!target || !dir.startsWith("/")} onClick={() => onSend(target, dir)}>
            {t("relay.send")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
