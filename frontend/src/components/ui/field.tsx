import * as React from "react"
import * as SwitchPrimitive from "@radix-ui/react-switch"
import * as CheckboxPrimitive from "@radix-ui/react-checkbox"
import { CheckIcon, ChevronDownIcon } from "lucide-react"
import { cn } from "@/lib/utils"

const fieldBase =
  "w-full min-w-0 rounded-[10px] border border-line-2 bg-panel px-3 text-sm text-ink transition-[border-color,background-color] duration-150 placeholder:text-ink-4 hover:border-ink-4 focus:border-ink focus:outline-none disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-danger selectable"

export const Input = React.forwardRef<HTMLInputElement, React.ComponentProps<"input"> & { ltr?: boolean }>(function Input(
  { className, ltr, ...props },
  ref,
) {
  return <input ref={ref} dir={ltr ? "ltr" : undefined} spellCheck={false} className={cn(fieldBase, "h-8", ltr && "ltr-field", className)} {...props} />
})

export const Textarea = React.forwardRef<HTMLTextAreaElement, React.ComponentProps<"textarea"> & { ltr?: boolean }>(function Textarea(
  { className, ltr, ...props },
  ref,
) {
  return <textarea ref={ref} dir={ltr ? "ltr" : undefined} spellCheck={false} className={cn(fieldBase, "min-h-20 py-2 leading-relaxed", ltr && "ltr-field font-mono text-[13px]", className)} {...props} />
})

export function Select({ className, children, ...props }: React.ComponentProps<"select">) {
  return (
    <div className={cn("relative", className)}>
      <select className={cn(fieldBase, "h-8 appearance-none pe-8")} {...props}>
        {children}
      </select>
      <ChevronDownIcon className="pointer-events-none absolute end-2.5 top-1/2 size-4 -translate-y-1/2 text-ink-3" aria-hidden />
    </div>
  )
}

export function Label({ className, ...props }: React.ComponentProps<"label">) {
  return <label className={cn("text-[0.8125rem] font-medium text-ink-2", className)} {...props} />
}

export function Field({ label, help, error, children, className, htmlFor }: { label?: React.ReactNode; help?: React.ReactNode; error?: React.ReactNode; children: React.ReactNode; className?: string; htmlFor?: string }) {
  return (
    <div className={cn("grid gap-1.5", className)}>
      {label && <Label htmlFor={htmlFor}>{label}</Label>}
      {children}
      {error ? <p className="text-xs text-danger">{error}</p> : help ? <p className="text-xs leading-relaxed text-ink-3">{help}</p> : null}
    </div>
  )
}

export function Switch({ className, ...props }: React.ComponentProps<typeof SwitchPrimitive.Root>) {
  return (
    <SwitchPrimitive.Root
      className={cn(
        "peer inline-flex h-[18px] w-8 shrink-0 cursor-pointer items-center rounded-full border border-line-2 transition-colors data-[state=checked]:border-accent-fill data-[state=checked]:bg-accent-fill data-[state=unchecked]:bg-panel-3 disabled:cursor-not-allowed disabled:opacity-45 no-drag",
        className,
      )}
      {...props}
    >
      <SwitchPrimitive.Thumb className="pointer-events-none block size-3.5 rounded-full bg-ink-3 transition-transform data-[state=checked]:bg-accent-ink ltr:data-[state=checked]:translate-x-[15px] ltr:data-[state=unchecked]:translate-x-px rtl:data-[state=checked]:-translate-x-[15px] rtl:data-[state=unchecked]:-translate-x-px" />
    </SwitchPrimitive.Root>
  )
}

export function Checkbox({ className, ...props }: React.ComponentProps<typeof CheckboxPrimitive.Root>) {
  return (
    <CheckboxPrimitive.Root
      className={cn(
        "peer inline-flex size-4 shrink-0 items-center justify-center rounded-[5px] border border-line-2 bg-panel transition-colors data-[state=checked]:border-accent-fill data-[state=checked]:bg-accent-fill data-[state=checked]:text-accent-ink disabled:opacity-45",
        className,
      )}
      {...props}
    >
      <CheckboxPrimitive.Indicator>
        <CheckIcon className="size-3" strokeWidth={3} />
      </CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  )
}

/** A labelled switch row used throughout settings and dialogs. */
export function SwitchRow({ label, help, checked, onCheckedChange, disabled }: { label: React.ReactNode; help?: React.ReactNode; checked: boolean; onCheckedChange: (v: boolean) => void; disabled?: boolean }) {
  const id = React.useId()
  return (
    <div className="flex items-start justify-between gap-4 py-2">
      <label htmlFor={id} className="grid cursor-pointer gap-0.5">
        <span className="text-sm text-ink">{label}</span>
        {help && <span className="text-xs leading-relaxed text-ink-3">{help}</span>}
      </label>
      <Switch id={id} checked={checked} onCheckedChange={onCheckedChange} disabled={disabled} className="mt-1" />
    </div>
  )
}

/** Segmented control (pill group) for a few mutually exclusive options. */
export function Segmented<T extends string>({ value, onChange, options, className }: { value: T; onChange: (v: T) => void; options: { value: T; label: React.ReactNode }[]; className?: string }) {
  return (
    <div role="radiogroup" className={cn("inline-flex rounded-full border border-line-2 bg-panel p-0.5", className)}>
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={value === o.value}
          onClick={() => onChange(o.value)}
          className={cn(
            "h-6 rounded-full px-3 text-xs font-medium transition-colors",
            value === o.value ? "bg-accent-fill text-accent-ink" : "text-ink-2 hover:text-ink",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  )
}
