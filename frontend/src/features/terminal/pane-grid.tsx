import * as React from "react"
import { clamp, cn } from "@/lib/utils"
import type { PaneNode } from "@/store/app"

interface Rect {
  x: number
  y: number
  w: number
  h: number
}

interface Layout {
  panes: { node: Extract<PaneNode, { kind: "term" }>; rect: Rect }[]
  handles: { node: Extract<PaneNode, { kind: "split" }>; rect: Rect }[]
}

function compute(n: PaneNode, r: Rect, out: Layout) {
  if (n.kind === "term") {
    out.panes.push({ node: n, rect: r })
    return
  }
  if (n.dir === "row") {
    const wa = r.w * n.ratio
    compute(n.a, { x: r.x, y: r.y, w: wa, h: r.h }, out)
    compute(n.b, { x: r.x + wa, y: r.y, w: r.w - wa, h: r.h }, out)
  } else {
    const ha = r.h * n.ratio
    compute(n.a, { x: r.x, y: r.y, w: r.w, h: ha }, out)
    compute(n.b, { x: r.x, y: r.y + ha, w: r.w, h: r.h - ha }, out)
  }
  out.handles.push({ node: n, rect: r })
}

const pct = (v: number) => `${(v * 100).toFixed(4)}%`

/**
 * Renders terminal panes as a flat, absolutely positioned list keyed by
 * terminal id, so splitting or resizing never remounts (and never kills)
 * a live terminal. Split handles are drawn on top.
 */
export function PaneGrid({
  tree,
  renderPane,
  onRatio,
}: {
  tree: PaneNode
  renderPane: (node: Extract<PaneNode, { kind: "term" }>) => React.ReactNode
  onRatio: (splitId: string, ratio: number) => void
}) {
  const ref = React.useRef<HTMLDivElement>(null)
  const layout: Layout = { panes: [], handles: [] }
  compute(tree, { x: 0, y: 0, w: 1, h: 1 }, layout)

  const startDrag = (e: React.PointerEvent, node: Extract<PaneNode, { kind: "split" }>, rect: Rect) => {
    e.preventDefault()
    const el = ref.current
    if (!el) return
    const box = el.getBoundingClientRect()
    const move = (ev: PointerEvent) => {
      if (node.dir === "row") {
        const left = box.left + rect.x * box.width
        const width = rect.w * box.width
        if (width <= 0) return
        onRatio(node.id, clamp((ev.clientX - left) / width, 0.08, 0.92))
      } else {
        const top = box.top + rect.y * box.height
        const height = rect.h * box.height
        if (height <= 0) return
        onRatio(node.id, clamp((ev.clientY - top) / height, 0.08, 0.92))
      }
    }
    const up = () => {
      window.removeEventListener("pointermove", move)
      window.removeEventListener("pointerup", up)
      document.body.style.cursor = ""
    }
    document.body.style.cursor = node.dir === "row" ? "col-resize" : "row-resize"
    window.addEventListener("pointermove", move)
    window.addEventListener("pointerup", up)
  }

  return (
    <div ref={ref} dir="ltr" className="absolute inset-0">
      {layout.panes.map(({ node, rect }) => (
        <div key={node.termId} className="absolute overflow-hidden" style={{ left: pct(rect.x), top: pct(rect.y), width: pct(rect.w), height: pct(rect.h) }}>
          {renderPane(node)}
        </div>
      ))}
      {layout.handles.map(({ node, rect }) => {
        const style: React.CSSProperties =
          node.dir === "row"
            ? { left: pct(rect.x + rect.w * node.ratio), top: pct(rect.y), height: pct(rect.h) }
            : { top: pct(rect.y + rect.h * node.ratio), left: pct(rect.x), width: pct(rect.w) }
        return (
          <div
            key={node.id}
            role="separator"
            onPointerDown={(e) => startDrag(e, node, rect)}
            onDoubleClick={() => onRatio(node.id, 0.5)}
            className={cn(
              "absolute z-10 bg-line-2 transition-colors hover:bg-ink-4",
              node.dir === "row" ? "w-px -translate-x-1/2 cursor-col-resize" : "h-px -translate-y-1/2 cursor-row-resize",
            )}
            style={style}
          >
            <span className={cn("absolute", node.dir === "row" ? "inset-y-0 -inset-x-1.5" : "inset-x-0 -inset-y-1.5")} />
          </div>
        )
      })}
    </div>
  )
}
