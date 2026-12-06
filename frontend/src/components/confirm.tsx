import * as React from "react"
import { useSyncExternalStore } from "react"
import { TriangleAlertIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { Button } from "@/components/ui/button"
import { Dialog, DialogBody, DialogContent, DialogFooter, DialogHeader } from "@/components/ui/dialog"
import { Checkbox, Input } from "@/components/ui/field"
import { Ltr } from "@/components/ui/misc"

// Promise-based confirmation and text prompts, so any code path can ask
// the user before a destructive action: `if (await confirm({...})) ...`

export interface ConfirmOptions {
  title: string
  description?: React.ReactNode
  confirmLabel?: string
  cancelLabel?: string
  danger?: boolean
  /** user must type this exact text to enable the button */
  requireText?: string
  /** optional checkbox (returned in result.checked) */
  checkbox?: string
  /** extra choices rendered as buttons; result.choice is the value */
  choices?: { value: string; label: string; variant?: "default" | "primary" | "danger" }[]
  detail?: string
}

export interface ConfirmResult {
  ok: boolean
  checked: boolean
  choice?: string
}

interface PromptOptions {
  title: string
  description?: React.ReactNode
  label?: string
  initial?: string
  placeholder?: string
  ltr?: boolean
  password?: boolean
  confirmLabel?: string
  validate?: (v: string) => string | null
  selectStem?: boolean
}

type Req =
  | { id: number; kind: "confirm"; opts: ConfirmOptions; resolve: (r: ConfirmResult) => void }
  | { id: number; kind: "prompt"; opts: PromptOptions; resolve: (r: string | null) => void }

let queue: Req[] = []
let seq = 1
const subs = new Set<() => void>()
const emit = () => subs.forEach((s) => s())

export function confirmEx(opts: ConfirmOptions): Promise<ConfirmResult> {
  return new Promise((resolve) => {
    queue = [...queue, { id: seq++, kind: "confirm", opts, resolve }]
    emit()
  })
}

export async function confirm(opts: ConfirmOptions): Promise<boolean> {
  return (await confirmEx(opts)).ok
}

export function promptText(opts: PromptOptions): Promise<string | null> {
  return new Promise((resolve) => {
    queue = [...queue, { id: seq++, kind: "prompt", opts, resolve }]
    emit()
  })
}

function pop() {
  queue = queue.slice(1)
  emit()
}

export function ConfirmHost() {
  const current = useSyncExternalStore(
    (l) => {
      subs.add(l)
      return () => subs.delete(l)
    },
    () => queue[0],
  )
  if (!current) return null
  return current.kind === "confirm" ? <ConfirmView key={current.id} req={current} /> : <PromptView key={current.id} req={current} />
}

function ConfirmView({ req }: { req: Extract<Req, { kind: "confirm" }> }) {
  const { t } = useTranslation()
  const { opts } = req
  const [typed, setTyped] = React.useState("")
  const [checked, setChecked] = React.useState(false)
  const done = (r: ConfirmResult) => {
    req.resolve(r)
    pop()
  }
  const blocked = opts.requireText !== undefined && typed.trim() !== opts.requireText
  return (
    <Dialog open onOpenChange={(o) => !o && done({ ok: false, checked })}>
      <DialogContent size="sm">
        <DialogHeader title={<span className="inline-flex items-center gap-2">{opts.danger && <TriangleAlertIcon className="size-4 text-danger" />}{opts.title}</span>} />
        <DialogBody className="grid gap-3 text-[0.8125rem] leading-relaxed text-ink-2">
          {opts.description && <div className="grid gap-2">{opts.description}</div>}
          {opts.detail && (
            <pre dir="ltr" className="max-h-48 overflow-auto rounded-[10px] border border-line bg-panel-2 p-2.5 font-mono text-[12px] whitespace-pre-wrap text-ink selectable">
              {opts.detail}
            </pre>
          )}
          {opts.requireText !== undefined && (
            <div className="grid gap-1.5">
              <span>
                {t("confirm.typeToConfirm")} <Ltr mono className="text-ink">{opts.requireText}</Ltr>
              </span>
              <Input ltr autoFocus value={typed} onChange={(e) => setTyped(e.target.value)} />
            </div>
          )}
          {opts.checkbox && (
            <label className="flex cursor-pointer items-center gap-2 text-ink">
              <Checkbox checked={checked} onCheckedChange={(v) => setChecked(v === true)} />
              {opts.checkbox}
            </label>
          )}
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => done({ ok: false, checked })}>
            {opts.cancelLabel ?? t("common.cancel")}
          </Button>
          {opts.choices?.map((c) => (
            <Button key={c.value} variant={c.variant === "danger" ? "danger" : c.variant === "primary" ? "primary" : "default"} onClick={() => done({ ok: true, checked, choice: c.value })}>
              {c.label}
            </Button>
          ))}
          {!opts.choices && (
            <Button autoFocus={opts.requireText === undefined} variant={opts.danger ? "danger-solid" : "primary"} disabled={blocked} onClick={() => done({ ok: true, checked })}>
              {opts.confirmLabel ?? t("common.confirm")}
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function PromptView({ req }: { req: Extract<Req, { kind: "prompt" }> }) {
  const { t } = useTranslation()
  const { opts } = req
  const [value, setValue] = React.useState(opts.initial ?? "")
  const [error, setError] = React.useState<string | null>(null)
  const ref = React.useRef<HTMLInputElement>(null)
  React.useEffect(() => {
    const el = ref.current
    if (!el) return
    el.focus()
    if (opts.selectStem && opts.initial) {
      const dot = opts.initial.lastIndexOf(".")
      el.setSelectionRange(0, dot > 0 ? dot : opts.initial.length)
    } else el.select()
  }, [opts.initial, opts.selectStem])
  const done = (v: string | null) => {
    req.resolve(v)
    pop()
  }
  const submit = () => {
    const err = opts.validate?.(value) ?? null
    if (err) return setError(err)
    done(value)
  }
  return (
    <Dialog open onOpenChange={(o) => !o && done(null)}>
      <DialogContent size="sm">
        <DialogHeader title={opts.title} description={opts.description} />
        <DialogBody>
          <form
            className="grid gap-1.5"
            onSubmit={(e) => {
              e.preventDefault()
              submit()
            }}
          >
            {opts.label && <label className="text-[0.8125rem] text-ink-2">{opts.label}</label>}
            <Input ref={ref} ltr={opts.ltr} type={opts.password ? "password" : "text"} value={value} placeholder={opts.placeholder} aria-invalid={!!error} onChange={(e) => { setValue(e.target.value); setError(null) }} />
            {error && <p className="text-xs text-danger">{error}</p>}
          </form>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => done(null)}>
            {t("common.cancel")}
          </Button>
          <Button variant="primary" onClick={submit}>
            {opts.confirmLabel ?? t("common.ok")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
