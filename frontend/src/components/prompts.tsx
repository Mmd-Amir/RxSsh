import * as React from "react"
import { KeyRoundIcon, ShieldAlertIcon, ShieldQuestionIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { AppAPI } from "@/lib/api"
import type { HostKeyPrompt, SecretPrompt } from "@/lib/types"
import { on } from "@/lib/wails"
import { useApp } from "@/store/app"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Checkbox, Input } from "@/components/ui/field"
import { Ltr } from "@/components/ui/misc"

// Host-key and credential prompts raised by the Go SSH layer during a
// handshake. Answers are sent straight back and never stored here.

type Pending = { kind: "hostkey"; p: HostKeyPrompt } | { kind: "secret"; p: SecretPrompt }

export function PromptHost() {
  const [queue, setQueue] = React.useState<Pending[]>([])
  React.useEffect(() => {
    const offs = [
      on<HostKeyPrompt>("prompt:hostkey", (p) => setQueue((q) => [...q, { kind: "hostkey", p }])),
      on<SecretPrompt>("prompt:secret", (p) => setQueue((q) => [...q, { kind: "secret", p }])),
      on<{ id: string }>("prompt:closed", ({ id }) => setQueue((q) => q.filter((x) => x.p.id !== id))),
    ]
    return () => offs.forEach((o) => o())
  }, [])
  const current = queue[0]
  if (!current) return null
  const finish = (payload: string) => {
    void AppAPI.resolvePrompt(current.p.id, payload)
    setQueue((q) => q.slice(1))
  }
  return current.kind === "hostkey" ? <HostKeyDialog key={current.p.id} p={current.p} finish={finish} /> : <SecretDialog key={current.p.id} p={current.p} finish={finish} />
}

function serverName(id: number, fallback: string) {
  return useApp.getState().servers.find((s) => s.id === id)?.name ?? fallback
}

function HostKeyDialog({ p, finish }: { p: HostKeyPrompt; finish: (payload: string) => void }) {
  const { t } = useTranslation()
  const answer = (accept: boolean, save: boolean) => finish(JSON.stringify({ accept, save }))
  return (
    <Dialog open onOpenChange={(o) => !o && answer(false, false)}>
      <DialogContent size="md">
        <DialogHeader
          title={
            <span className="inline-flex items-center gap-2">
              {p.otherKnown ? <ShieldAlertIcon className="size-4 text-warn" /> : <ShieldQuestionIcon className="size-4 text-ink-2" />}
              {t("hostkey.title")}
            </span>
          }
          description={t(p.otherKnown ? "hostkey.otherKnown" : "hostkey.description", { name: serverName(p.serverId, p.host) })}
        />
        <DialogBody className="grid gap-3">
          <dl className="grid grid-cols-[120px_1fr] gap-x-4 gap-y-2 rounded-[10px] border border-line px-3.5 py-3 text-[0.8125rem]">
            <dt className="text-ink-3">{t("hostkey.host")}</dt>
            <dd>
              <Ltr mono>
                {p.host}:{p.port}
              </Ltr>
            </dd>
            <dt className="text-ink-3">{t("hostkey.keyType")}</dt>
            <dd>
              <Ltr mono>{p.keyType}</Ltr>
            </dd>
            <dt className="text-ink-3">SHA256</dt>
            <dd className="break-all">
              <Ltr mono className="selectable">{p.fingerprint.replace(/^SHA256:/, "")}</Ltr>
            </dd>
            <dt className="text-ink-3">MD5</dt>
            <dd className="break-all text-ink-3">
              <Ltr mono className="selectable">{p.md5}</Ltr>
            </dd>
          </dl>
          <p className="text-xs leading-relaxed text-ink-3">{t("hostkey.verifyHint")}</p>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => answer(false, false)}>
            {t("hostkey.reject")}
          </Button>
          <Button onClick={() => answer(true, false)}>{t("hostkey.acceptOnce")}</Button>
          <Button variant="primary" autoFocus onClick={() => answer(true, true)}>
            {t("hostkey.acceptSave")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function SecretDialog({ p, finish }: { p: SecretPrompt; finish: (payload: string) => void }) {
  const { t } = useTranslation()
  const questions = p.kind === "keyboard" ? (p.questions ?? []) : [t(p.kind === "password" ? "secret.password" : "secret.passphrase")]
  const echo = p.kind === "keyboard" ? (p.echo ?? []) : [false]
  const [answers, setAnswers] = React.useState<string[]>(() => questions.map(() => ""))
  const [save, setSave] = React.useState(false)
  const submit = () => finish(JSON.stringify({ answers, save }))
  const title = p.kind === "password" ? t("secret.titlePassword") : p.kind === "passphrase" ? t("secret.titlePassphrase") : p.name || t("secret.titleKeyboard")
  return (
    <Dialog open onOpenChange={(o) => !o && finish("")}>
      <DialogContent size="sm">
        <DialogHeader
          title={
            <span className="inline-flex items-center gap-2">
              <KeyRoundIcon className="size-4 text-ink-2" />
              {title}
            </span>
          }
          description={
            <span>
              {serverName(p.serverId, p.host)} · <Ltr mono>{p.user ? `${p.user}@${p.host}` : p.host}</Ltr>
            </span>
          }
        />
        <DialogBody>
          <form
            className="grid gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              submit()
            }}
          >
            {p.instruction && <p className="text-[0.8125rem] whitespace-pre-wrap text-ink-2">{p.instruction}</p>}
            {questions.map((q, i) => (
              <label key={i} className="grid gap-1.5">
                <span dir="auto" className="text-[0.8125rem] text-ink-2">
                  {q}
                </span>
                <Input
                  ltr
                  autoFocus={i === 0}
                  type={echo[i] ? "text" : "password"}
                  autoComplete="off"
                  value={answers[i] ?? ""}
                  onChange={(e) => setAnswers((a) => a.map((x, j) => (j === i ? e.target.value : x)))}
                />
              </label>
            ))}
            {p.kind !== "keyboard" && (
              <label className="flex cursor-pointer items-center gap-2 text-[0.8125rem]">
                <Checkbox checked={save} onCheckedChange={(v) => setSave(v === true)} />
                {t("secret.save")}
              </label>
            )}
            <button type="submit" className="hidden" />
          </form>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => finish("")}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={submit}>
            {t("secret.submit")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
