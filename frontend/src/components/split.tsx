import * as React from "react"
import { cn, clamp } from "@/lib/utils"

/**
 * Two resizable panes. `ratio` is the share of the first child (0..1).
 * Direction-aware: in RTL a row puts the first child on the right and the
 * handle math follows.
 */
export function Split({
  dir,
  ratio,
  onRatio,
  minPx = 120,
  children,
  className,
  handleClassName,
}: {
  dir: "row" | "col"
  ratio: number
  onRatio: (r: number) => void
  minPx?: number
  children: [React.ReactNode, React.ReactNode]
  className?: string
  handleClassName?: string
}) {
  const ref = React.useRef<HTMLDivElement>(null)
  const [dragging, setDragging] = React.useState(false)

  const onPointerDown = (e: React.PointerEvent) => {
    e.preventDefault()
    const el = ref.current
    if (!el) return
    ;(e.target as HTMLElement).setPointerCapture(e.pointerId)
    setDragging(true)
    const rtl = getComputedStyle(el).direction === "rtl"
    const move = (ev: PointerEvent) => {
      const rect = el.getBoundingClientRect()
      let first: number
      let total: number
      if (dir === "row") {
        total = rect.width
        first = rtl ? rect.right - ev.clientX : ev.clientX - rect.left
      } else {
        total = rect.height
        first = ev.clientY - rect.top
      }
      if (total <= 0) return
      const min = Math.min(minPx, total / 2 - 4)
      onRatio(clamp(first, min, total - min) / total)
    }
    const up = () => {
      setDragging(false)
      window.removeEventListener("pointermove", move)
      window.removeEventListener("pointerup", up)
    }
    window.addEventListener("pointermove", move)
    window.addEventListener("pointerup", up)
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    const step = e.shiftKey ? 0.1 : 0.02
    if (e.key === "ArrowLeft" || e.key === "ArrowUp") onRatio(clamp(ratio - step, 0.1, 0.9))
    if (e.key === "ArrowRight" || e.key === "ArrowDown") onRatio(clamp(ratio + step, 0.1, 0.9))
  }

  const pct = `${(ratio * 100).toFixed(3)}%`
  return (
    <div ref={ref} className={cn("flex min-h-0 min-w-0 flex-1", dir === "row" ? "flex-row" : "flex-col", dragging && "select-none", className)}>
      <div className="relative min-h-0 min-w-0 overflow-hidden" style={{ flex: `0 0 ${pct}` }}>
        {children[0]}
      </div>
      <div
        role="separator"
        tabIndex={0}
        aria-orientation={dir === "row" ? "vertical" : "horizontal"}
        aria-valuenow={Math.round(ratio * 100)}
        onPointerDown={onPointerDown}
        onKeyDown={onKeyDown}
        onDoubleClick={() => onRatio(0.5)}
        className={cn(
          "group relative z-10 shrink-0 bg-line transition-colors hover:bg-ink-4 focus-visible:bg-ink-3 focus-visible:outline-none",
          dir === "row" ? "w-px cursor-col-resize" : "h-px cursor-row-resize",
          dragging && "bg-ink-3",
          handleClassName,
        )}
      >
        <span className={cn("absolute", dir === "row" ? "inset-y-0 -inset-x-1.5" : "inset-x-0 -inset-y-1.5")} />
      </div>
      <div className="relative min-h-0 min-w-0 flex-1 overflow-hidden">{children[1]}</div>
    </div>
  )
}

/** A single drag handle that resizes an adjacent fixed-size panel. */
export function ResizeHandle({ axis, onDelta, onEnd, className }: { axis: "x" | "y"; onDelta: (d: number) => void; onEnd?: () => void; className?: string }) {
  const onPointerDown = (e: React.PointerEvent) => {
    e.preventDefault()
    let last = axis === "x" ? e.clientX : e.clientY
    const rtl = getComputedStyle(document.documentElement).direction === "rtl"
    const move = (ev: PointerEvent) => {
      const cur = axis === "x" ? ev.clientX : ev.clientY
      let d = cur - last
      if (axis === "x" && rtl) d = -d
      last = cur
      onDelta(d)
    }
    const up = () => {
      window.removeEventListener("pointermove", move)
      window.removeEventListener("pointerup", up)
      onEnd?.()
    }
    window.addEventListener("pointermove", move)
    window.addEventListener("pointerup", up)
  }
  return (
    <div
      role="separator"
      onPointerDown={onPointerDown}
      className={cn("relative z-10 shrink-0 bg-line transition-colors hover:bg-ink-4", axis === "x" ? "w-px cursor-col-resize" : "h-px cursor-row-resize", className)}
    >
      <span className={cn("absolute", axis === "x" ? "inset-y-0 -inset-x-1.5" : "inset-x-0 -inset-y-1.5")} />
    </div>
  )
}
