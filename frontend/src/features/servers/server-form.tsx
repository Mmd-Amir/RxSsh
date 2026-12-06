import * as React from "react"
import { CopyIcon, FileKeyIcon, LoaderIcon, PlugIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI, ServersAPI } from "@/lib/api"
import { errorMessage, parseError } from "@/lib/errors"
import { ms } from "@/lib/format"
import type { AuthMethod, Server, ServerInput } from "@/lib/types"
import { cn } from "@/lib/utils"
import { rt } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Field, Input, Select, SwitchRow, Textarea } from "@/components/ui/field"
import { Tabs } from "@/components/ui/misc"
import { toast, toastError } from "@/components/toast"
import { SERVER_ICONS, ServerGlyph } from "./server-icons"

export const COLORS = ["", "#f4f4f4", "#8a8a8a", "#4ec27a", "#e8b04a", "#f0604d", "#6aa4f0", "#c08ae8", "#4cc5c2"]

function blank(): ServerInput {
  return {
    id: 0,
    name: "",
    host: "",
    port: 22,
    username: "root",
    authMethod: "auto",
    hasPassword: false,
    keyPath: "",
    hasPrivateKey: false,
    hasPassphrase: false,
    groupId: 0,
    jumpServerId: 0,
    favorite: false,
    color: "",
    icon: "server",
    notes: "",
    keepAliveSec: 0,
    persistSession: "",
    startupDir: "",
    termType: "",
    sort: 0,
    connectCount: 0,
    lastConnectedAt: 0,
    createdAt: 0,
    updatedAt: 0,
    password: { action: "keep", value: "" },
    privateKey: { action: "keep", value: "" },
    passphrase: { action: "keep", value: "" },
  }
}

export function ServerForm({ server, onClose }: { server: Server | null; onClose(saved?: Server): void }) {
  const { t } = useTranslation()
  const servers = useApp((s) => s.servers)
  const groups = useApp((s) => s.groups)
  const upsert = useApp((s) => s.upsertServer)
  const [v, setV] = React.useState<ServerInput>(() => (server ? { ...blank(), ...server, password: { action: "keep", value: "" }, privateKey: { action: "keep", value: "" }, passphrase: { action: "keep", value: "" } } : blank()))
  const [section, setSection] = React.useState<"conn" | "auth" | "advanced" | "notes">("conn")
  const [busy, setBusy] = React.useState(false)
  const [testing, setTesting] = React.useState(false)
  const [fieldErr, setFieldErr] = React.useState<{ field: string; msg: string } | null>(null)
  const set = (p: Partial<ServerInput>) => setV((x) => ({ ...x, ...p }))

  const save = async (): Promise<Server | null> => {
    setBusy(true)
    setFieldErr(null)
    try {
      const saved = await ServersAPI.save(v)
      upsert(saved)
      setV((x) => ({ ...x, ...saved, password: { action: "keep", value: "" }, privateKey: { action: "keep", value: "" }, passphrase: { action: "keep", value: "" } }))
      return saved
    } catch (e) {
      const pe = parseError(e)
      if (pe.params.field) {
        setFieldErr({ field: pe.params.field, msg: errorMessage(e) })
        setSection(["host", "port", "startupDir", "jumpServerId"].includes(pe.params.field) ? "conn" : "auth")
      } else toastError(e)
      return null
    } finally {
      setBusy(false)
    }
  }

  const test = async () => {
    const saved = await save()
    if (!saved) return
    setTesting(true)
    try {
      const r = await ServersAPI.connect(saved.id)
      toast({ kind: "success", title: t("server.testOk"), description: t("server.testLatency", { handshake: ms(r.latencyMs), rtt: ms(r.rttMs) }) })
    } catch (e) {
      toastError(e, t("server.testFailed"))
    } finally {
      setTesting(false)
    }
  }

  const pickKey = async () => {
    const p = await AppAPI.pickFile(t("server.pickKey"), [{ name: "Key", pattern: "*.pem;*.key;id_*;*.ppk;*" }])
    if (p) set({ keyPath: p })
  }

  const err = (f: string) => (fieldErr?.field === f ? fieldErr.msg : undefined)
  const secretField = (key: "password" | "privateKey" | "passphrase", has: boolean, label: string, multiline = false) => {
    const s = v[key]
    return (
      <Field label={label} help={has && s.action === "keep" ? t("server.secretStored") : undefined} error={err(key)}>
        {has && s.action === "keep" ? (
          <div className="flex gap-2">
            <Input disabled value="••••••••" ltr />
            <Button size="sm" onClick={() => set({ [key]: { action: "set", value: "" } } as Partial<ServerInput>)}>
              {t("server.replace")}
            </Button>
            <Button size="sm" variant="danger" onClick={() => set({ [key]: { action: "clear", value: "" } } as Partial<ServerInput>)}>
              {t("server.clear")}
            </Button>
          </div>
        ) : s.action === "clear" ? (
          <div className="flex items-center gap-2 text-xs text-ink-3">
            {t("server.willClear")}
            <Button size="xs" variant="ghost" onClick={() => set({ [key]: { action: "keep", value: "" } } as Partial<ServerInput>)}>
              {t("common.undo")}
            </Button>
          </div>
        ) : multiline ? (
          <Textarea ltr rows={5} placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" value={s.value} onChange={(e) => set({ [key]: { action: "set", value: e.target.value } } as Partial<ServerInput>)} />
        ) : (
          <Input ltr type="password" autoComplete="new-password" value={s.value} onChange={(e) => set({ [key]: { action: e.target.value ? "set" : "keep", value: e.target.value } } as Partial<ServerInput>)} />
        )}
      </Field>
    )
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent size="lg" className="h-[min(640px,calc(100vh-64px))]">
        <DialogHeader title={server ? t("server.editTitle", { name: server.name }) : t("server.newTitle")} description={t("server.vaultNote")} />
        <Tabs
          value={section}
          onChange={setSection}
          items={[
            { value: "conn", label: t("server.tab.connection") },
            { value: "auth", label: t("server.tab.auth") },
            { value: "advanced", label: t("server.tab.advanced") },
            { value: "notes", label: t("server.tab.notes") },
          ]}
          className="px-4"
        />
        <DialogBody className="grid content-start gap-3.5">
          {section === "conn" && (
            <>
              <Field label={t("server.name")}>
                <Input autoFocus value={v.name} placeholder={t("server.namePlaceholder")} onChange={(e) => set({ name: e.target.value })} />
              </Field>
              <div className="grid grid-cols-[1fr_110px] gap-3">
                <Field label={t("server.host")} error={err("host")}>
                  <Input ltr value={v.host} placeholder="192.168.1.10 / example.com" onChange={(e) => set({ host: e.target.value })} />
                </Field>
                <Field label={t("server.port")} error={err("port")}>
                  <Input ltr type="number" min={1} max={65535} value={v.port} onChange={(e) => set({ port: Number(e.target.value) })} />
                </Field>
              </div>
              <Field label={t("server.username")}>
                <Input ltr value={v.username} onChange={(e) => set({ username: e.target.value })} />
              </Field>
              <div className="grid grid-cols-2 gap-3">
                <Field label={t("server.group")}>
                  <Select value={v.groupId} onChange={(e) => set({ groupId: Number(e.target.value) })}>
                    <option value={0}>{t("server.noGroup")}</option>
                    {groups.map((g) => (
                      <option key={g.id} value={g.id}>
                        {g.name}
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field label={t("server.jump")} help={t("server.jumpHelp")} error={err("jumpServerId")}>
                  <Select value={v.jumpServerId} onChange={(e) => set({ jumpServerId: Number(e.target.value) })}>
                    <option value={0}>{t("server.noJump")}</option>
                    {servers
                      .filter((s) => s.id !== v.id)
                      .map((s) => (
                        <option key={s.id} value={s.id}>
                          {s.name}
                        </option>
                      ))}
                  </Select>
                </Field>
              </div>
              <Field label={t("server.appearance")}>
                <div className="flex flex-wrap items-center gap-3">
                  <div className="flex gap-1.5">
                    {COLORS.map((c) => (
                      <button
                        key={c || "none"}
                        type="button"
                        aria-label={c || t("server.noColor")}
                        onClick={() => set({ color: c })}
                        className={cn("size-6 rounded-full border border-line-2", v.color === c && "ring-2 ring-ink ring-offset-2 ring-offset-panel")}
                        style={{ background: c || "transparent" }}
                      />
                    ))}
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {SERVER_ICONS.map((i) => (
                      <button key={i} type="button" onClick={() => set({ icon: i })} className={cn("inline-flex size-7 items-center justify-center rounded-[8px] text-ink-2 hover:bg-panel-2", v.icon === i && "bg-panel-3 text-ink")} aria-label={i}>
                        <ServerGlyph icon={i} className="size-4" />
                      </button>
                    ))}
                  </div>
                </div>
              </Field>
              <SwitchRow label={t("server.favorite")} checked={v.favorite} onCheckedChange={(x) => set({ favorite: x })} />
            </>
          )}
          {section === "auth" && (
            <>
              <Field label={t("server.authMethod")} help={t(`server.authHelp.${v.authMethod}`)}>
                <Select value={v.authMethod} onChange={(e) => set({ authMethod: e.target.value as AuthMethod })}>
                  {(["auto", "password", "key", "agent", "keyboard"] as const).map((m) => (
                    <option key={m} value={m}>
                      {t(`server.auth.${m}`)}
                    </option>
                  ))}
                </Select>
              </Field>
              {(v.authMethod === "auto" || v.authMethod === "password" || v.authMethod === "keyboard") && secretField("password", v.hasPassword, t("server.password"))}
              {(v.authMethod === "auto" || v.authMethod === "key") && (
                <>
                  <Field label={t("server.keyPath")} help={t("server.keyPathHelp")}>
                    <div className="flex gap-2">
                      <Input ltr value={v.keyPath} placeholder="C:\\Users\\me\\.ssh\\id_ed25519" onChange={(e) => set({ keyPath: e.target.value })} />
                      <Button size="sm" onClick={() => void pickKey()}>
                        <FileKeyIcon /> {t("common.browse")}
                      </Button>
                    </div>
                  </Field>
                  {secretField("privateKey", v.hasPrivateKey, t("server.privateKey"), true)}
                  {secretField("passphrase", v.hasPassphrase, t("server.passphrase"))}
                  {v.id > 0 && (v.hasPrivateKey || v.keyPath) && (
                    <Button
                      size="sm"
                      className="justify-self-start"
                      onClick={() =>
                        void ServersAPI.publicKey(v.id)
                          .then(async (k) => {
                            await rt.clipboardSet(k)
                            toast({ kind: "success", title: t("server.publicKeyCopied") })
                          })
                          .catch(toastError)
                      }
                    >
                      <CopyIcon /> {t("server.copyPublicKey")}
                    </Button>
                  )}
                </>
              )}
            </>
          )}
          {section === "advanced" && (
            <>
              <Field label={t("server.persist")} help={t("server.persistHelp")}>
                <Select value={v.persistSession} onChange={(e) => set({ persistSession: e.target.value as ServerInput["persistSession"] })}>
                  <option value="">{t("server.persistDefault")}</option>
                  <option value="tmux">tmux</option>
                  <option value="screen">screen</option>
                </Select>
              </Field>
              <Field label={t("server.startupDir")} help={t("server.startupDirHelp")} error={err("startupDir")}>
                <Input ltr value={v.startupDir} placeholder="/var/www" onChange={(e) => set({ startupDir: e.target.value })} />
              </Field>
              <Field label={t("server.keepAlive")} help={t("server.keepAliveHelp")}>
                <Input ltr type="number" min={0} max={3600} value={v.keepAliveSec} onChange={(e) => set({ keepAliveSec: Number(e.target.value) })} />
              </Field>
            </>
          )}
          {section === "notes" && (
            <Field label={t("server.notes")}>
              <Textarea rows={12} dir="auto" value={v.notes} onChange={(e) => set({ notes: e.target.value })} className="selectable" />
            </Field>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" className="me-auto" disabled={busy || testing || !v.host.trim()} onClick={() => void test()}>
            {testing ? <LoaderIcon className="animate-spin" /> : <PlugIcon />}
            {t("server.test")}
          </Button>
          <Button variant="ghost" onClick={() => onClose()}>
            {t("common.cancel")}
          </Button>
          <Button
            variant="primary"
            disabled={busy || !v.host.trim()}
            onClick={async () => {
              const s = await save()
              if (s) onClose(s)
            }}
          >
            {busy && <LoaderIcon className="animate-spin" />}
            {t("common.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
