import * as React from "react"
import * as TooltipPrimitive from "@radix-ui/react-tooltip"
import * as PopoverPrimitive from "@radix-ui/react-popover"
import { cn } from "@/lib/utils"

// Tooltip

export const TooltipProvider = TooltipPrimitive.Provider

export function Tip({ content, children, side = "bottom" }: { content: React.ReactNode; children: React.ReactElement; side?: "top" | "bottom" | "left" | "right" }) {
  if (!content) return children
  return (
    <TooltipPrimitive.Root delayDuration={350}>
      <TooltipPrimitive.Trigger asChild>{children}</TooltipPrimitive.Trigger>
      <TooltipPrimitive.Portal>
        <TooltipPrimitive.Content
          side={side}
          sideOffset={6}
          className="z-[60] max-w-xs rounded-[8px] border border-line-2 bg-panel-2 px-2.5 py-1.5 text-xs leading-relaxed text-ink animate-in fade-in-0 zoom-in-[0.98]"
        >
          {content}
        </TooltipPrimitive.Content>
      </TooltipPrimitive.Portal>
    </TooltipPrimitive.Root>
  )
}

// Popover

export const Popover = PopoverPrimitive.Root
export const PopoverTrigger = PopoverPrimitive.Trigger
export const PopoverAnchor = PopoverPrimitive.Anchor

export function PopoverContent({ className, sideOffset = 6, ...props }: React.ComponentProps<typeof PopoverPrimitive.Content>) {
  return (
    <PopoverPrimitive.Portal>
      <PopoverPrimitive.Content
        sideOffset={sideOffset}
        className={cn("z-50 rounded-[12px] border border-line-2 bg-panel p-3 text-ink outline-none animate-in fade-in-0 zoom-in-[0.98]", className)}
        {...props}
      />
    </PopoverPrimitive.Portal>
  )
}

// Status light (reference: 8px circles; breathing only for live transitions)

export type LedState = "online" | "connecting" | "lost" | "idle" | "error" | "warn"

export function Led({ state, className, label }: { state: LedState; className?: string; label?: string }) {
  const color = {
    online: "bg-ok",
    connecting: "bg-warn led-breathe",
    lost: "bg-warn led-breathe",
    warn: "bg-warn",
    error: "bg-danger",
    idle: "bg-ink-4/60",
  }[state]
  return <span role={label ? "img" : undefined} aria-label={label} aria-hidden={label ? undefined : true} className={cn("inline-block size-2 shrink-0 rounded-full", color, className)} />
}

// Progress bar (hairline track)

export function Progress({ value, className, tone = "ink" }: { value: number; className?: string; tone?: "ink" | "ok" | "warn" | "danger" }) {
  const fill = { ink: "bg-ink", ok: "bg-ok", warn: "bg-warn", danger: "bg-danger" }[tone]
  return (
    <div className={cn("h-1 w-full overflow-hidden rounded-full bg-panel-3", className)} role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(value)}>
      <div className={cn("h-full rounded-full transition-[width] duration-300", fill)} style={{ width: `${Math.max(0, Math.min(100, value))}%` }} />
    </div>
  )
}

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cn("skeleton h-3", className)} />
}

export function Kbd({ children }: { children: React.ReactNode }) {
  return (
    <kbd dir="ltr" className="inline-flex h-5 items-center rounded-[6px] border border-line-2 bg-panel-2 px-1.5 font-sans text-[11px] text-ink-2">
      {children}
    </kbd>
  )
}

export function Badge({ children, tone = "neutral", className }: { children: React.ReactNode; tone?: "neutral" | "ok" | "warn" | "danger" | "solid"; className?: string }) {
  const tones = {
    neutral: "border-line-2 text-ink-2",
    ok: "border-ok/40 text-ok",
    warn: "border-warn/40 text-warn",
    danger: "border-danger/40 text-danger",
    solid: "border-accent-fill bg-accent-fill text-accent-ink",
  }
  return <span className={cn("inline-flex h-5 items-center gap-1 rounded-full border px-2 text-[11px] font-medium whitespace-nowrap", tones[tone], className)}>{children}</span>
}

/** Bidi isolate for LTR values (paths, IPs, commands) inside Persian text. */
export function Ltr({ children, className, mono, title }: { children: React.ReactNode; className?: string; mono?: boolean; title?: string }) {
  return (
    <bdi dir="ltr" title={title} className={cn("bidi-ltr", mono && "font-mono text-[0.92em]", className)}>
      {children}
    </bdi>
  )
}

export function EmptyState({ icon, title, description, action, className }: { icon?: React.ReactNode; title: React.ReactNode; description?: React.ReactNode; action?: React.ReactNode; className?: string }) {
  return (
    <div className={cn("flex h-full min-h-40 flex-col items-center justify-center gap-3 px-6 py-10 text-center", className)}>
      {icon && <div className="text-ink-4 [&_svg]:size-7">{icon}</div>}
      <div className="grid max-w-sm gap-1">
        <p className="text-sm font-semibold text-ink">{title}</p>
        {description && <p className="text-[0.8125rem] leading-relaxed text-ink-3">{description}</p>}
      </div>
      {action}
    </div>
  )
}

/** Simple underline tabs for panels and settings. */
export function Tabs<T extends string>({ value, onChange, items, className, end }: { value: T; onChange: (v: T) => void; items: { value: T; label: React.ReactNode; badge?: React.ReactNode }[]; className?: string; end?: React.ReactNode }) {
  return (
    <div role="tablist" className={cn("flex h-9 shrink-0 items-stretch gap-1 border-b border-line px-2", className)}>
      {items.map((it) => (
        <button
          key={it.value}
          role="tab"
          type="button"
          aria-selected={value === it.value}
          onClick={() => onChange(it.value)}
          className={cn(
            "relative inline-flex items-center gap-1.5 px-2.5 text-[0.8125rem] transition-colors",
            value === it.value ? "text-ink after:absolute after:inset-x-2 after:-bottom-px after:h-px after:bg-ink" : "text-ink-3 hover:text-ink",
          )}
        >
          {it.label}
          {it.badge}
        </button>
      ))}
      {end && <div className="ms-auto flex items-center gap-1">{end}</div>}
    </div>
  )
}
