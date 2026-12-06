import * as React from "react"
import type { ArchiveProgress } from "@/lib/types"
import { on } from "@/lib/wails"

/**
 * Last known state of each archive job, fed by "archive:progress".
 *
 * The job dialog mounts only after Extract/Compress has returned the job id,
 * and a small archive can be checked, written and finished before that. The
 * store listens from before the job starts, so the dialog always sees every
 * event, the final one included.
 */
export interface JobSnapshot {
  p: ArchiveProgress
  lines: string[]
}

const MAX_JOBS = 30
const MAX_LINES = 300

const jobs = new Map<string, JobSnapshot>()
const listeners = new Set<() => void>()
let off: (() => void) | null = null
let doneCount = 0

function apply(ev: ArchiveProgress) {
  const prev = jobs.get(ev.jobId)
  if (ev.done && !prev?.p.done) doneCount++
  // Log-line events carry no percentage or current file: keep the last known ones.
  const keep = !ev.done && ev.phase === "running" && ev.percent < 0
  const p: ArchiveProgress = {
    ...ev,
    percent: keep && prev && prev.p.percent >= 0 ? prev.p.percent : ev.percent,
    current: ev.current ?? (keep ? prev?.p.current : undefined),
    currentPct: ev.currentPct ?? (keep ? prev?.p.currentPct : undefined),
  }
  let lines = prev?.lines ?? []
  if (ev.output) lines = ev.output.split("\n")
  else if (ev.line) lines = [...lines.slice(-(MAX_LINES - 1)), ev.line]
  jobs.delete(ev.jobId)
  jobs.set(ev.jobId, { p, lines })
  while (jobs.size > MAX_JOBS) jobs.delete(jobs.keys().next().value as string)
  listeners.forEach((l) => l())
}

/** Starts listening (once). Call before starting a job. */
export function ensureArchiveEvents() {
  if (!off) off = on<ArchiveProgress>("archive:progress", apply)
}

function subscribe(cb: () => void) {
  listeners.add(cb)
  return () => {
    listeners.delete(cb)
  }
}

/** The live state of one job; "checking" until its first event arrives. */
export function useArchiveJob(jobId: string): JobSnapshot {
  const snap = React.useSyncExternalStore(subscribe, () => jobs.get(jobId))
  return React.useMemo(() => snap ?? { p: { jobId, percent: -1, phase: "checking" }, lines: [] }, [snap, jobId])
}

/** Grows by one each time a job ends, so open file lists can reload. */
export function useArchiveDoneCount(): number {
  return React.useSyncExternalStore(subscribe, () => doneCount)
}
