import * as React from "react"

/**
 * The signature surface carried over from the reference project: a
 * dot-matrix LED board. Unlit dots form a visible grid, the brand is
 * rasterized from Vazirmatn Bold into lit dots, the pointer casts a soft
 * light, a click sends a ring pulse. It boots once with a sweep, pauses
 * when hidden and renders statically under reduced motion. No colored
 * dots, no glow.
 */
export function DotBoard({ text, className }: { text: string; className?: string }) {
  const canvasRef = React.useRef<HTMLCanvasElement>(null)

  React.useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext("2d")
    if (!ctx) return
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches
    let raf = 0
    let w = 0
    let h = 0
    let pitch = 10
    let cols = 0
    let rows = 0
    let mask: Float32Array = new Float32Array(0)
    const pointer = { x: -1e4, y: -1e4, active: false }
    const pulses: { x: number; y: number; t: number }[] = []
    const start = performance.now()
    let visible = true

    const css = getComputedStyle(document.documentElement)
    const off = css.getPropertyValue("--dot-off").trim() || "#2e2e2e"
    const ink = css.getPropertyValue("--ink").trim() || "#f4f4f4"
    const parse = (c: string) => {
      const m = c.replace("#", "")
      const v = m.length === 3 ? m.split("").map((x) => x + x).join("") : m
      return [parseInt(v.slice(0, 2), 16), parseInt(v.slice(2, 4), 16), parseInt(v.slice(4, 6), 16)]
    }
    const offRGB = parse(off)
    const inkRGB = parse(ink)
    const ramp: string[] = []
    for (let i = 0; i < 14; i++) {
      const k = i / 13
      ramp.push(`rgb(${Math.round(offRGB[0] + (inkRGB[0] - offRGB[0]) * k)},${Math.round(offRGB[1] + (inkRGB[1] - offRGB[1]) * k)},${Math.round(offRGB[2] + (inkRGB[2] - offRGB[2]) * k)})`)
    }

    const layout = () => {
      const dpr = window.devicePixelRatio || 1
      const rect = canvas.getBoundingClientRect()
      w = rect.width
      h = rect.height
      canvas.width = Math.round(w * dpr)
      canvas.height = Math.round(h * dpr)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      pitch = w > 900 ? 10 : w > 520 ? 8 : 7
      cols = Math.floor(w / pitch)
      rows = Math.floor(h / pitch)
      // Rasterize the text into a low-res mask.
      const off = document.createElement("canvas")
      off.width = cols
      off.height = rows
      const o = off.getContext("2d")
      if (!o) return
      o.fillStyle = "#000"
      o.fillRect(0, 0, cols, rows)
      o.fillStyle = "#fff"
      o.textAlign = "center"
      o.textBaseline = "middle"
      let size = Math.floor(rows * 0.72)
      o.font = `800 ${size}px Vazirmatn, Tahoma, sans-serif`
      while (o.measureText(text).width > cols * 0.86 && size > 6) {
        size--
        o.font = `800 ${size}px Vazirmatn, Tahoma, sans-serif`
      }
      o.fillText(text, cols / 2, rows / 2 + 1)
      const data = o.getImageData(0, 0, cols, rows).data
      mask = new Float32Array(cols * rows)
      for (let i = 0; i < cols * rows; i++) mask[i] = data[i * 4] / 255
    }

    const draw = (now: number) => {
      ctx.clearRect(0, 0, w, h)
      const boot = reduced ? 1 : Math.min(1, (now - start) / 900)
      const sweep = 1 - Math.pow(1 - boot, 3)
      const r = pitch * 0.36
      const lightR = pitch * 4.2
      for (let y = 0; y < rows; y++) {
        for (let x = 0; x < cols; x++) {
          const cx = x * pitch + pitch / 2
          const cy = y * pitch + pitch / 2
          let level = mask[y * cols + x] ?? 0
          // boot sweep from the inline-start edge (right in RTL)
          const rtl = document.documentElement.dir === "rtl"
          const pos = rtl ? 1 - x / cols : x / cols
          if (pos > sweep) level = 0
          if (pointer.active) {
            const d = Math.hypot(cx - pointer.x, cy - pointer.y)
            level = Math.max(level, 0.62 * Math.exp(-(d * d) / (2 * lightR * lightR)))
          }
          for (const p of pulses) {
            const age = (now - p.t) / 1000
            const ring = age * pitch * 30
            const d = Math.abs(Math.hypot(cx - p.x, cy - p.y) - ring)
            if (d < pitch * 1.5) level = Math.max(level, (1 - d / (pitch * 1.5)) * (1 - age))
          }
          const idx = Math.max(0, Math.min(13, Math.round(level * 13)))
          ctx.fillStyle = ramp[idx]
          ctx.beginPath()
          ctx.arc(cx, cy, r, 0, Math.PI * 2)
          ctx.fill()
        }
      }
      for (let i = pulses.length - 1; i >= 0; i--) if (now - pulses[i].t > 1000) pulses.splice(i, 1)
    }

    const loop = (now: number) => {
      draw(now)
      const animating = !reduced && (now - start < 950 || pointer.active || pulses.length > 0)
      if (animating && visible) raf = requestAnimationFrame(loop)
      else raf = 0
    }
    const kick = () => {
      if (!raf && visible) raf = requestAnimationFrame(loop)
    }

    void document.fonts.ready.then(() => {
      layout()
      kick()
    })
    const ro = new ResizeObserver(() => {
      layout()
      draw(performance.now())
    })
    ro.observe(canvas)
    const io = new IntersectionObserver(([e]) => {
      visible = e.isIntersecting && !document.hidden
      kick()
    })
    io.observe(canvas)
    const onMove = (e: PointerEvent) => {
      if (e.pointerType === "touch") return
      const rect = canvas.getBoundingClientRect()
      pointer.x = e.clientX - rect.left
      pointer.y = e.clientY - rect.top
      pointer.active = true
      kick()
    }
    const onLeave = () => {
      pointer.active = false
      draw(performance.now())
    }
    const onDown = (e: PointerEvent) => {
      const rect = canvas.getBoundingClientRect()
      pulses.push({ x: e.clientX - rect.left, y: e.clientY - rect.top, t: performance.now() })
      kick()
    }
    canvas.addEventListener("pointermove", onMove)
    canvas.addEventListener("pointerleave", onLeave)
    canvas.addEventListener("pointerdown", onDown)
    return () => {
      cancelAnimationFrame(raf)
      ro.disconnect()
      io.disconnect()
      canvas.removeEventListener("pointermove", onMove)
      canvas.removeEventListener("pointerleave", onLeave)
      canvas.removeEventListener("pointerdown", onDown)
    }
  }, [text])

  return <canvas ref={canvasRef} className={className} aria-label={text} role="img" />
}
