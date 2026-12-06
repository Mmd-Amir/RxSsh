import { create } from "zustand"
import i18n from "@/i18n"
import { AppAPI, FilesAPI, LocalAPI, TransfersAPI } from "@/lib/api"
import { errorMessage } from "@/lib/errors"
import * as P from "@/lib/path"
import type { EnqueueOptions, ItemResult } from "@/lib/types"
import { useApp } from "@/store/app"
import { confirmEx } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { startFileOp } from "./file-ops"

// ---------------------------------------------------------------- clipboard

export interface FileClip {
  serverId: number
  paths: string[]
  mode: "copy" | "cut"
}

export const useFileClipboard = create<{ clip: FileClip | null; set(c: FileClip | null): void }>((set) => ({
  clip: null,
  set: (clip) => set({ clip }),
}))

// ---------------------------------------------------------------- helpers

type Policy = "overwrite" | "rename" | "skip"

/** Resolves the conflict policy, asking the user if names already exist. */
export async function resolvePolicy(serverId: number, destDir: string, names: string[]): Promise<Policy | null> {
  const s = useApp.getState().settings
  const setting = s?.transfer.conflictPolicy ?? "ask"
  if (setting !== "ask") return setting
  let existing: string[] = []
  try {
    const targets = names.map((n) => P.join(destDir, n))
    const res = await FilesAPI.exists(serverId, targets)
    existing = targets.filter((p) => res[p])
  } catch {
    return "rename"
  }
  if (existing.length === 0) return "rename"
  const r = await confirmEx({
    title: i18n.t("conflict.title"),
    description: <p>{i18n.t("conflict.body", { n: existing.length })}</p>,
    detail: existing.slice(0, 30).join("\n") + (existing.length > 30 ? "\n…" : ""),
    choices: [
      { value: "skip", label: i18n.t("conflict.skip") },
      { value: "rename", label: i18n.t("conflict.rename") },
      { value: "overwrite", label: i18n.t("conflict.overwrite"), variant: "danger" },
    ],
  })
  if (!r.ok) return null
  return r.choice as Policy
}

function defaultOpts(policy: Policy): EnqueueOptions {
  const s = useApp.getState().settings
  return { conflict: policy, verify: s?.transfer.verifySha256 ?? false, priority: 0 }
}

export function reportResults(results: ItemResult[], okKey: string) {
  const failed = results.filter((r) => !r.ok)
  if (failed.length === 0) {
    if (results.length) toast({ kind: "success", title: i18n.t(okKey, { n: results.length }) })
    return
  }
  toast({
    kind: "error",
    title: i18n.t("files.partialFailure", { n: failed.length, total: results.length }),
    description: errorMessage(new Error(failed[0].error ?? "")),
    detail: failed.map((f) => `${f.path}: ${f.error}`).join("\n"),
  })
}

function openTransfersDock() {
  useApp.getState().setLayout({ dockOpen: true, dockTab: "transfers" })
}

/** Uploads local paths into a remote folder. */
export async function uploadLocal(serverId: number, localPaths: string[], remoteDir: string) {
  if (!localPaths.length) return
  const names = localPaths.map((p) => P.winBase(p))
  const policy = await resolvePolicy(serverId, remoteDir, names)
  if (!policy) return
  try {
    const r = await TransfersAPI.upload(serverId, localPaths, remoteDir, defaultOpts(policy))
    toast({ kind: "info", title: i18n.t("transfers.queuedUpload", { files: r.files, folders: r.folders }) })
    openTransfersDock()
  } catch (e) {
    toastError(e)
  }
}

const LAST_DOWNLOAD_DIR = "rx.lastDownloadDir"

/**
 * Downloads remote paths after asking for the local folder. The picker opens
 * in the folder used last time (or the default download folder), and the
 * confirmation names the destination with a button to open it.
 */
export async function downloadRemote(serverId: number, paths: string[]) {
  if (!paths.length) return
  let localDir = ""
  try {
    const start = localStorage.getItem(LAST_DOWNLOAD_DIR) || (await TransfersAPI.defaultDownloadDir())
    localDir = await AppAPI.pickFolderFrom(i18n.t("files.downloadTo"), start)
  } catch (e) {
    toastError(e)
    return
  }
  if (!localDir) return
  localStorage.setItem(LAST_DOWNLOAD_DIR, localDir)
  const s = useApp.getState().settings
  const setting = s?.transfer.conflictPolicy ?? "ask"
  // Local existence is resolved by the engine; "ask" falls back to the safe
  // non-destructive choice of renaming.
  const policy: Policy = setting === "ask" ? "rename" : setting
  try {
    const r = await TransfersAPI.download(serverId, paths, localDir, defaultOpts(policy))
    toast({
      kind: "info",
      title: i18n.t("transfers.queuedDownload", { files: r.files, folders: r.folders }),
      description: i18n.t("transfers.downloadingTo", { dir: localDir }),
      action: { label: i18n.t("transfers.openFolder"), onClick: () => void LocalAPI.open(localDir).catch(toastError) },
    })
    openTransfersDock()
  } catch (e) {
    toastError(e)
  }
}

/** Pastes the clipboard into destDir (same server: copy/move; other server: relay). */
export async function pasteInto(serverId: number, destDir: string) {
  const { clip, set } = useFileClipboard.getState()
  if (!clip || !clip.paths.length) return
  const names = clip.paths.map((p) => P.basename(p))
  if (clip.serverId === serverId) {
    const sameDir = clip.paths.every((p) => P.dirname(p) === destDir)
    const policy = sameDir && clip.mode === "copy" ? "rename" : await resolvePolicy(serverId, destDir, names)
    if (!policy) return
    const copy = clip.mode === "copy"
    // Runs in the background with a progress window; open lists reload when it ends.
    const id = await startFileOp(
      { serverId, op: copy ? "copy" : "move", paths: clip.paths, destDir, policy },
      { okKey: copy ? "files.copied" : "files.moved", title: i18n.t(copy ? "fileop.title.copy" : "fileop.title.move", { n: clip.paths.length }) },
    )
    if (id && !copy) set(null)
    return
  }
  // Different server: stream through this computer.
  const policy = await resolvePolicy(serverId, destDir, names)
  if (!policy) return
  try {
    const r = await TransfersAPI.relay(clip.serverId, clip.paths, serverId, destDir, defaultOpts(policy))
    toast({ kind: "info", title: i18n.t("transfers.queuedRelay", { files: r.files, folders: r.folders }) })
    openTransfersDock()
  } catch (e) {
    toastError(e)
  }
}
