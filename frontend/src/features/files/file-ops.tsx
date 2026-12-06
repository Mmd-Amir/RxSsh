import * as React from "react"
import { useTranslation } from "react-i18next"
import i18n from "@/i18n"
import { FilesAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import { num } from "@/lib/format"
import type { FileOpProgress, FileOpRequest } from "@/lib/types"
import { cn } from "@/lib/utils"
import { on } from "@/lib/wails"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Ltr, Progress } from "@/components/ui/misc"
import { toast, toastError } from "@/components/toast"

/*
 * Background delete / copy / move / permission changes (Files.StartOp).
 *
 * An operation that is still running after SHOW_AFTER ms gets a progress
 * window ("12 of 38 items", the item being worked on, stop); quick ones never
 * flash a window. The window can be closed: the operation keeps going and its
 * result arrives as a toast. Open file lists reload when any operation ends.
 */

const SHOW_AFTER = 600

interface OpMeta {
  okKey: string
  /** Shown as the window title. */
  title: string
}

const progress = new Map<string, FileOpProgress>()
const metas = new Map<string, OpMeta>()
const reported = new Set<string>()
const listeners = new Set<() => void>()
let visible: string | null = null
let stopping = new Set<string>()
let doneCount = 0
let version = 0
let off: (() => void) | null = null

function notify() {
  version++
  listeners.forEach((l) => l())
}

function subscribe(cb: () => void) {
  listeners.add(cb)
  return () => {
    listeners.delete(cb)
  }
}

function ensureEvents() {
  if (!off) off = on<FileOpProgress>("fileop:progress", apply)
}

function apply(ev: FileOpProgress) {
  progress.set(ev.id, ev)
  if (ev.finished) finish(ev.id)
  notify()
}

/** Reports the result once both the final event and the caller's meta are known. */
function finish(id: string) {
  const p = progress.get(id)
  const meta = metas.get(id)
  if (!p?.finished || !meta || reported.has(id)) return
  reported.add(id)
  doneCount++
  if (visible === id) visible = null
  stopping.delete(id)
  const t = i18n.t.bind(i18n)
  if (p.failed > 0) {
    const errors = p.errors ?? []
    toast({
      kind: "error",
      title: t("files.partialFailure", { n: p.failed, total: p.done }),
      description: errors.length ? errorMessage(new Error(errors[0].error ?? "")) : undefined,
      detail: errors.length ? errors.map((e) => `${e.path}: ${e.error}`).join("\n") : undefined,
    })
  } else if (p.cancelled) {
    toast({ kind: "info", title: t("fileop.stopped", { done: num(p.done), total: num(p.total) }) })
  } else if (p.done > 0) {
    toast({ kind: "success", title: t(meta.okKey, { n: p.done }) })
  }
  // Forget old operations.
  if (reported.size > 50) {
    const old = [...reported].slice(0, reported.size - 50)
    old.forEach((o) => {
      reported.delete(o)
      progress.delete(o)
      metas.delete(o)
    })
  }
}

/**
 * Starts a background file operation. Returns its id, or null when it could
 * not start (the error is shown as a toast).
 */
export async function startFileOp(req: FileOpRequest, meta: OpMeta): Promise<string | null> {
  ensureEvents()
  let id: string
  try {
    id = await FilesAPI.startOp(req)
  } catch (e) {
    toastError(e)
    return null
  }
  metas.set(id, meta)
  finish(id) // it may already have ended
  if (!reported.has(id)) {
    setTimeout(() => {
      if (!reported.has(id) && metas.has(id)) {
        visible = id
        notify()
      }
    }, SHOW_AFTER)
  }
  notify()
  return id
}

/** Grows by one each time an operation ends, so open file lists can reload. */
export function useFileOpsDoneCount(): number {
  return React.useSyncExternalStore(subscribe, () => doneCount)
}

/** The progress window; mounted once at the app root. */
export function FileOpsHost() {
  const { t } = useTranslation()
  React.useSyncExternalStore(subscribe, () => version)
  const id = visible
  if (!id) return null
  const meta = metas.get(id)
  const p = progress.get(id)
  if (!meta) return null
  const total = p?.total ?? 0
  const done = p?.done ?? 0
  const isStopping = stopping.has(id)
  // One big folder has no item count to move the bar: pulse instead.
  const indeterminate = total <= 1 || !p
  const hide = () => {
    visible = null
    notify()
  }
  return (
    <Dialog open onOpenChange={(o) => !o && hide()}>
      <DialogContent size="md">
        <DialogHeader title={meta.title} description={isStopping ? t("fileop.stopping") : t("fileop.progress", { done: num(done), total: num(total) })} />
        <DialogBody className="grid gap-3">
          <Progress value={indeterminate ? 30 : (done / total) * 100} tone={p && p.failed > 0 ? "warn" : "ink"} className={cn(indeterminate && "animate-pulse")} />
          {p?.current && (
            <div className="flex items-center gap-2 rounded-[10px] border border-line px-3 py-2 text-xs">
              <span className="shrink-0 text-ink-3">{t("fileop.current")}</span>
              <Ltr mono className="min-w-0 flex-1 truncate text-ink-2">
                {p.current}
              </Ltr>
            </div>
          )}
          {p && p.failed > 0 && <p className="text-[0.8125rem] text-warn">{t("fileop.failed", { n: num(p.failed) })}</p>}
          <p className="text-xs text-ink-3">{isStopping ? t("fileop.stopNote") : t("fileop.background")}</p>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={hide}>
            {t("fileop.hide")}
          </Button>
          <Button
            variant="danger"
            disabled={isStopping}
            onClick={() => {
              stopping = new Set(stopping).add(id)
              notify()
              void FilesAPI.cancelOp(id)
            }}
          >
            {isStopping ? t("fileop.stopping") : t("fileop.stop")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
