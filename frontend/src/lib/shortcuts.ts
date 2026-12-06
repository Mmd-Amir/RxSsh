// Keyboard shortcut parsing/matching ("Ctrl+Shift+C", "F2", "Delete").

export interface Combo {
  ctrl: boolean
  shift: boolean
  alt: boolean
  key: string
}

export function parse(spec: string): Combo | null {
  if (!spec) return null
  const parts = spec.split("+").map((p) => p.trim())
  const c: Combo = { ctrl: false, shift: false, alt: false, key: "" }
  for (const p of parts) {
    const l = p.toLowerCase()
    if (l === "ctrl" || l === "control") c.ctrl = true
    else if (l === "shift") c.shift = true
    else if (l === "alt") c.alt = true
    else c.key = l === "" ? "+" : l
  }
  if (spec.endsWith("++")) c.key = "+"
  return c.key ? c : null
}

function keyOf(e: KeyboardEvent): string {
  // Use the physical key for letters/digits so shortcuts work with the
  // Persian keyboard layout too.
  if (e.code.startsWith("Key")) return e.code.slice(3).toLowerCase()
  if (e.code.startsWith("Digit")) return e.code.slice(5)
  if (e.code === "Equal") return "="
  if (e.code === "Minus") return "-"
  if (e.code === "Tab") return "tab"
  if (e.code === "Insert") return "insert"
  return e.key.toLowerCase()
}

export function matches(e: KeyboardEvent, spec: string): boolean {
  const c = parse(spec)
  if (!c) return false
  if (c.ctrl !== (e.ctrlKey || e.metaKey) || c.shift !== e.shiftKey || c.alt !== e.altKey) return false
  const k = keyOf(e)
  if (c.key === "=" && (k === "=" || k === "+")) return true
  return k === c.key
}

/** Builds a spec string from a key event (for the shortcut recorder). */
export function fromEvent(e: KeyboardEvent): string {
  const parts: string[] = []
  if (e.ctrlKey || e.metaKey) parts.push("Ctrl")
  if (e.shiftKey) parts.push("Shift")
  if (e.altKey) parts.push("Alt")
  const k = keyOf(e)
  if (["control", "shift", "alt", "meta"].includes(k)) return parts.join("+")
  parts.push(k.length === 1 ? k.toUpperCase() : k.charAt(0).toUpperCase() + k.slice(1))
  return parts.join("+")
}

/**
 * Keys a shell needs (readline/emacs bindings). Inside a terminal these are
 * always sent to the server, never captured by the app.
 */
export const SHELL_RESERVED = ["Ctrl+A", "Ctrl+B", "Ctrl+D", "Ctrl+E", "Ctrl+F", "Ctrl+K", "Ctrl+L", "Ctrl+N", "Ctrl+P", "Ctrl+R", "Ctrl+T", "Ctrl+U", "Ctrl+W", "Ctrl+Z", "Ctrl+X", "Ctrl+S", "Ctrl+Q"]

export function isShellReserved(e: KeyboardEvent): boolean {
  return SHELL_RESERVED.some((s) => matches(e, s))
}
