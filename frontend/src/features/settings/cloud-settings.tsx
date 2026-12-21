import { useEffect, useState } from "react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Field, Input } from "@/components/ui/field"
import { toastError } from "@/components/toast"
import { reloadServers } from "@/features/servers/actions"
import { call, rt } from "@/lib/wails"

interface Status {
  email: string
  unlocked: boolean
  projectUrl: string
  publishableKey: string
}

interface Result {
  profiles: number
  conflicts?: string[]
}

export function CloudSettings() {
  const { t } = useTranslation()
  const [status, setStatus] = useState<Status>()
  const [project, setProject] = useState("")
  const [key, setKey] = useState("")
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [phrase, setPhrase] = useState("")
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState("")
  const [conflicts, setConflicts] = useState<string[]>([])

  useEffect(() => {
    void call<Status>("Cloud", "Status").then((s) => {
      setStatus(s)
      setProject(s.projectUrl)
      setKey(s.publishableKey)
    }).catch((e) => {
      setStatus({ email: "", unlocked: false, projectUrl: "", publishableKey: "" })
      toastError(e)
    })
  }, [])

  const run = async (action: () => Promise<void>) => {
    setBusy(true)
    setMessage("")
    try {
      await action()
    } catch (e) {
      toastError(e)
    } finally {
      setBusy(false)
    }
  }

  const sync = (resolution = "") => run(async () => {
    const result = await call<Result>("Cloud", "SyncNow", phrase, resolution)
    setConflicts(result.conflicts ?? [])
    if (result.conflicts?.length) return
    setStatus((s) => s && { ...s, unlocked: true })
    setPhrase("")
    await reloadServers()
    setMessage(t("cloud.complete", { count: result.profiles }))
  })
  const configured = !!status?.projectUrl && status.projectUrl === project && status.publishableKey === key

  return (
    <div className="space-y-4">
      <p className="text-sm text-ink-3">{t("cloud.help")}</p>
      {status && !status.email && (
        <form className="space-y-3" onSubmit={(event) => {
          event.preventDefault()
          void run(async () => {
            const s = await call<Status>("Cloud", "Configure", project, key)
            setStatus(s)
            setProject(s.projectUrl)
            setKey(s.publishableKey)
            setMessage(t("cloud.configSaved"))
          })
        }}>
          <Field label={t("cloud.projectUrl")} help={t("cloud.projectHelp")}><Input ltr type="url" required disabled={busy} placeholder="https://project.supabase.co" value={project} onChange={(e) => setProject(e.target.value)} /></Field>
          <Field label={t("cloud.key")}><Input ltr required autoComplete="off" disabled={busy} placeholder="sb_publishable_…" value={key} onChange={(e) => setKey(e.target.value)} /></Field>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={busy || configured || !project.trim() || !key.trim()}>{t("cloud.saveProject")}</Button>
            <Button type="button" variant="outline" disabled={busy} onClick={() => void run(async () => {
              await rt.clipboardSet(await call<string>("Cloud", "SetupSQL"))
              setMessage(t("cloud.sqlCopied"))
            })}>{t("cloud.copySQL")}</Button>
          </div>
        </form>
      )}
      {status && !status.email && configured && (
        <form className="space-y-4" onSubmit={(event) => {
          event.preventDefault()
          void run(async () => {
            setStatus(await call<Status>("Cloud", "SignIn", email, password))
            setPassword("")
          })
        }}>
          <Field label={t("cloud.email")}><Input ltr type="email" autoComplete="email" required disabled={busy} value={email} onChange={(e) => setEmail(e.target.value)} /></Field>
          <Field label={t("cloud.password")}><Input ltr type="password" autoComplete="current-password" required disabled={busy} value={password} onChange={(e) => setPassword(e.target.value)} /></Field>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={busy || !email || !password}>{t("cloud.signIn")}</Button>
            <Button type="button" variant="outline" disabled={busy || !email || !password} onClick={() => void run(async () => {
              await call("Cloud", "SignUp", email, password)
              setMessage(t("cloud.confirmEmail"))
            })}>{t("cloud.signUp")}</Button>
          </div>
        </form>
      )}
      {status?.email && (
        <>
          <p dir="ltr" className="text-start text-sm">{status.email}<br />{status.projectUrl}</p>
          {!status.unlocked && (
            <Field label={t("cloud.phrase")} help={t("cloud.phraseHelp")}>
              <Input ltr type="password" autoComplete="off" disabled={busy} value={phrase} onChange={(e) => { setPhrase(e.target.value); setConflicts([]) }} />
            </Field>
          )}
          {conflicts.length > 0 && (
            <div className="space-y-2" role="alert">
              <p>{t("cloud.conflicts")}</p>
              <ul className="list-inside list-disc">{conflicts.map((name, i) => <li key={i}>{name}</li>)}</ul>
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" disabled={busy} onClick={() => void sync("local")}>{t("cloud.keepLocal")}</Button>
                <Button variant="outline" disabled={busy} onClick={() => void sync("cloud")}>{t("cloud.keepCloud")}</Button>
              </div>
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            <Button disabled={busy || (!status.unlocked && Array.from(phrase).length < 12)} onClick={() => void sync()}>{t("cloud.sync")}</Button>
            <Button variant="outline" disabled={busy} onClick={() => void run(async () => {
              await call("Cloud", "SignOut")
              setStatus({ ...status, email: "", unlocked: false })
              setPhrase("")
              setConflicts([])
            })}>{t("cloud.signOut")}</Button>
          </div>
        </>
      )}
      {busy && <p role="status">{t("cloud.working")}</p>}
      {message && <p role="status">{message}</p>}
    </div>
  )
}
