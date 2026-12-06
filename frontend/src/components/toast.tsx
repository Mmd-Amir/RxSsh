import * as React from "react"
import { useSyncExternalStore } from "react"
import { CheckCircle2Icon, ChevronDownIcon, CopyIcon, InfoIcon, TriangleAlertIcon, XCircleIcon, XIcon } from "lucide-react"
import { useTranslation } from "react-i18next"
import { errorMessage, parseError } from "@/lib/errors"
import { rt } from "@/lib/wails"
import { cn } from "@/lib/utils"

export type ToastKind = "info" | "success" | "warning" | "error"

export interface ToastItem {
  id: number
  kind: ToastKind
  title: string
  description?: string
  detail?: string
  action?: { label: string; onClick: () => void }
  duration: number
}

let items: ToastItem[] = []
let nextId = 1
const listeners = new Set<() => void>()
const emit = () => listeners.forEach((l) => l())

export function toast(t: Omit<ToastItem, "id" | "duration"> & { duration?: number }) {
  const item: ToastItem = { duration: t.kind === "error" ? 9000 : 4500, ...t, id: nextId++ }
  items = [...items, item].slice(-5)
  emit()
  return item.id
}

export function dismiss(id: number) {
  items = items.filter((i) => i.id !== id)
  emit()
}

/** Shows a translated error toast with the raw technical detail attached. */
export function toastError(err: unknown, title?: string) {
  const e = parseError(err)
  if (e.code === "cancelled") return
  toast({ kind: "error", title: title ?? errorMessage(err), description: title ? errorMessage(err) : undefined, detail: e.detail || undefined })
}

function useToasts() {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => items,
  )
}

const ICON = { info: InfoIcon, success: CheckCircle2Icon, warning: TriangleAlertIcon, error: XCircleIcon }
const TONE = { info: "text-ink-2", success: "text-ok", warning: "text-warn", error: "text-danger" }

function ToastView({ item }: { item: ToastItem }) {
  const { t } = useTranslation()
  const [open, setOpen] = React.useState(false)
  const [hover, setHover] = React.useState(false)
  const Icon = ICON[item.kind]
  React.useEffect(() => {
    if (hover || open) return
    const h = setTimeout(() => dismiss(item.id), item.duration)
    return () => clearTimeout(h)
  }, [hover, open, item.id, item.duration])
  return (
    <div
      role={item.kind === "error" ? "alert" : "status"}
      onMouseEnter={() => setHover(true)}
      onMouseLeave={() => setHover(false)}
      className="pointer-events-auto w-[360px] overflow-hidden rounded-[12px] border border-line-2 bg-panel animate-in fade-in-0 slide-in-from-bottom-2"
    >
      <div className="flex items-start gap-2.5 px-3.5 py-3">
        <Icon className={cn("mt-0.5 size-4 shrink-0", TONE[item.kind])} />
        <div className="grid min-w-0 flex-1 gap-0.5">
          <p className="text-[0.8125rem] font-semibold leading-snug">{item.title}</p>
          {item.description && <p className="text-xs leading-relaxed text-ink-2">{item.description}</p>}
          <div className="mt-1 flex flex-wrap items-center gap-3 empty:hidden">
            {item.action && (
              <button type="button" className="text-xs font-medium text-ink underline-offset-4 hover:underline" onClick={() => { item.action?.onClick(); dismiss(item.id) }}>
                {item.action.label}
              </button>
            )}
            {item.detail && (
              <button type="button" className="inline-flex items-center gap-1 text-xs text-ink-3 hover:text-ink" onClick={() => setOpen((v) => !v)}>
                {t("errors.technicalDetails")}
                <ChevronDownIcon className={cn("size-3.5 transition-transform", open && "rotate-180")} />
              </button>
            )}
          </div>
        </div>
        <button type="button" aria-label={t("common.close")} onClick={() => dismiss(item.id)} className="rounded-full p-0.5 text-ink-4 hover:text-ink">
          <XIcon className="size-3.5" />
        </button>
      </div>
      {open && item.detail && (
        <div className="border-t border-line bg-panel-2 px-3.5 py-2.5">
          <pre dir="ltr" className="max-h-40 overflow-auto font-mono text-[11px] leading-relaxed whitespace-pre-wrap text-ink-2 selectable">{item.detail}</pre>
          <button type="button" className="mt-2 inline-flex items-center gap-1 text-xs text-ink-3 hover:text-ink" onClick={() => void rt.clipboardSet(item.detail ?? "")}>
            <CopyIcon className="size-3.5" /> {t("common.copy")}
          </button>
        </div>
      )}
    </div>
  )
}

export function Toaster() {
  const list = useToasts()
  return (
    <div aria-live="polite" className="pointer-events-none fixed bottom-[calc(var(--statusbar-h)+12px)] end-3 z-[70] flex flex-col items-end gap-2">
      {list.map((i) => (
        <ToastView key={i.id} item={i} />
      ))}
    </div>
  )
}
