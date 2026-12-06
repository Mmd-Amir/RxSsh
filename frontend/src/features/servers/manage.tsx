import * as React from "react"
import { FileInputIcon, FileOutputIcon, Trash2Icon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI, ServersAPI } from "@/lib/api"
import { errorCode } from "@/lib/errors"
import { dateTime, ms, relative } from "@/lib/format"
import type { HistoryEntry, KnownHost } from "@/lib/types"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Field, Input, SwitchRow } from "@/components/ui/field"
import { Badge, EmptyState, Ltr, Tabs } from "@/components/ui/misc"
import { confirm, promptText } from "@/components/confirm"
import { toast, toastError } from "@/components/toast"
import { reloadServers } from "./actions"

export function KnownHostsDialog({ onClose }: { onClose(): void }) {
  const { t } = useTranslation()
  const [list, setList] = React.useState<KnownHost[]>([])
  const [q, setQ] = React.useState("")
  const load = React.useCallback(() => {
    ServersAPI.knownHosts().then(setList).catch(toastError)
  }, [])
  React.useEffect(load, [load])
  const filtered = list.filter((h) => !q || h.host.includes(q) || h.fingerprint.includes(q))
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="xl" className="h-[70vh]">
        <DialogHeader title={t("known.title")} description={t("known.description")} />
        <div className="flex items-center gap-2 border-b border-line px-5 py-2">
          <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("known.search")} className="h-7 w-64 text-xs" ltr />
          <Button
            size="sm"
            className="ms-auto"
            onClick={async () => {
              const p = await AppAPI.pickFile(t("known.importTitle"))
              try {
                const n = await ServersAPI.importKnownHosts(p || "")
                toast({ kind: "success", title: t("known.imported", { n }) })
                load()
              } catch (e) {
                toastError(e)
              }
            }}
          >
            <FileInputIcon /> {t("known.importOpenSSH")}
          </Button>
        </div>
        <DialogBody className="p-0">
          {filtered.length === 0 ? (
            <EmptyState title={t("known.empty")} />
          ) : (
            <table className="w-full text-[0.8125rem]">
              <thead className="sticky top-0 bg-panel">
                <tr className="border-b border-line text-xs text-ink-3">
                  <th className="py-2 ps-5 text-start font-normal">{t("known.host")}</th>
                  <th className="text-start font-normal">{t("known.type")}</th>
                  <th className="text-start font-normal">{t("known.fingerprint")}</th>
                  <th className="text-start font-normal">{t("known.lastSeen")}</th>
                  <th className="w-12" />
                </tr>
              </thead>
              <tbody>
                {filtered.map((h) => (
                  <tr key={h.id} className="border-b border-line hover:bg-panel-2">
                    <td className="py-2 ps-5"><Ltr mono className="text-xs">{h.host}:{h.port}</Ltr></td>
                    <td><Ltr mono className="text-xs">{h.keyType}</Ltr></td>
                    <td className="max-w-80 truncate"><Ltr mono className="text-[11px] text-ink-2 selectable">{h.fingerprint}</Ltr></td>
                    <td className="text-xs text-ink-3">{h.lastSeenAt ? relative(h.lastSeenAt) : dateTime(h.addedAt)}</td>
                    <td className="pe-3 text-end">
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-label={t("common.delete")}
                        onClick={async () => {
                          if (await confirm({ title: t("known.deleteTitle"), description: t("known.deleteBody", { host: `${h.host}:${h.port}` }), danger: true, confirmLabel: t("common.delete") })) {
                            await ServersAPI.deleteKnownHost(h.id).catch(toastError)
                            load()
                          }
                        }}
                      >
                        <Trash2Icon />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </DialogBody>
      </DialogContent>
    </Dialog>
  )
}

export function ImportExportDialog({ onClose }: { onClose(): void }) {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const [tab, setTab] = React.useState<"export" | "import">("export")
  const [withSecrets, setWithSecrets] = React.useState(false)
  const [pass, setPass] = React.useState("")
  const [busy, setBusy] = React.useState(false)
  const doExport = async () => {
    const path = await AppAPI.pickSaveFile(t("io.exportTitle"), "rxssh-servers.json", [{ name: "JSON", pattern: "*.json" }])
    if (!path) return
    setBusy(true)
    try {
      const n = await ServersAPI.exportTo(path, [], withSecrets, pass)
      toast({ kind: "success", title: t("io.exported", { n }) })
      onClose()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }
  const doImport = async (kind: "rx" | "ssh") => {
    const path = kind === "rx" ? await AppAPI.pickFile(t("io.importTitle"), [{ name: "JSON", pattern: "*.json" }]) : await AppAPI.pickFile(t("io.sshConfigTitle"))
    if (kind === "rx" && !path) return
    setBusy(true)
    try {
      let n: number
      if (kind === "ssh") n = await ServersAPI.importSSHConfig(path || "")
      else {
        try {
          n = await ServersAPI.importFrom(path, "")
        } catch (e) {
          if (errorCode(e) !== "secret_missing") throw e
          const p = await promptText({ title: t("io.passTitle"), description: t("io.passBody"), password: true, ltr: true })
          if (!p) return
          n = await ServersAPI.importFrom(path, p)
        }
      }
      toast({ kind: "success", title: t("io.imported", { n }) })
      await reloadServers()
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
        <DialogHeader title={t("io.title")} />
        <Tabs value={tab} onChange={setTab} items={[{ value: "export", label: t("io.export") }, { value: "import", label: t("io.import") }]} className="px-4" />
        <DialogBody className="grid gap-3">
          {tab === "export" ? (
            <>
              <p className="text-[0.8125rem] text-ink-2">{t("io.exportBody", { n: servers.length })}</p>
              <SwitchRow label={t("io.includeSecrets")} help={t("io.includeSecretsHelp")} checked={withSecrets} onCheckedChange={setWithSecrets} />
              {withSecrets && (
                <Field label={t("io.passphrase")} help={t("io.passphraseHelp")}>
                  <Input type="password" ltr value={pass} onChange={(e) => setPass(e.target.value)} />
                </Field>
              )}
            </>
          ) : (
            <div className="grid gap-2">
              <Button disabled={busy} onClick={() => void doImport("rx")}>
                <FileInputIcon /> {t("io.importRx")}
              </Button>
              <Button disabled={busy} onClick={() => void doImport("ssh")}>
                <FileInputIcon /> {t("io.importSSH")}
              </Button>
              <p className="text-xs text-ink-3">{t("io.importNote")}</p>
            </div>
          )}
        </DialogBody>
        {tab === "export" && (
          <DialogFooter>
            <Button variant="ghost" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button variant="primary" disabled={busy || (withSecrets && pass.length < 8)} onClick={() => void doExport()}>
              <FileOutputIcon /> {t("io.export")}
            </Button>
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function HistoryDialog({ onClose }: { onClose(): void }) {
  const { t } = useTranslation()
  const [list, setList] = React.useState<HistoryEntry[]>([])
  const load = React.useCallback(() => {
    ServersAPI.history(300).then(setList).catch(toastError)
  }, [])
  React.useEffect(load, [load])
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="lg" className="h-[70vh]">
        <DialogHeader title={t("history.title")} />
        <DialogBody className="p-0">
          {list.length === 0 ? (
            <EmptyState title={t("history.empty")} />
          ) : (
            <ul className="divide-y divide-line">
              {list.map((h) => (
                <li key={h.id} className="flex items-center gap-3 px-5 py-2 text-[0.8125rem]">
                  <Badge tone={h.status === "connected" ? "ok" : "danger"}>{t(`history.status.${h.status}`)}</Badge>
                  <span className="w-40 truncate">{h.serverName || `#${h.serverId}`}</span>
                  <span className="text-xs text-ink-3">{dateTime(h.startedAt)}</span>
                  {h.latencyMs > 0 && <span className="text-xs text-ink-3 num">{ms(h.latencyMs)}</span>}
                  {h.error && <Ltr className="min-w-0 flex-1 truncate text-xs text-danger">{h.error}</Ltr>}
                </li>
              ))}
            </ul>
          )}
        </DialogBody>
        <DialogFooter>
          <Button
            variant="ghost"
            className="me-auto"
            onClick={async () => {
              if (await confirm({ title: t("history.clear"), danger: true, confirmLabel: t("common.clear") })) {
                await ServersAPI.clearHistory().catch(toastError)
                load()
              }
            }}
          >
            <Trash2Icon /> {t("history.clear")}
          </Button>
          <Button variant="primary" onClick={onClose}>
            {t("common.close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
