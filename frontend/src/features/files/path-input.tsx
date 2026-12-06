import * as React from "react"
import { FolderIcon } from "lucide-react"
import { FilesAPI } from "@/lib/api"
import * as P from "@/lib/path"
import { cn } from "@/lib/utils"
import { Input } from "@/components/ui/field"

interface Props {
  serverId: number
  /** Folder that relative input is resolved against. */
  base: string
  hidden: boolean
  value: string
  onChange(v: string): void
  onSubmit(v: string): void
  onCancel(): void
}

const MAX_SHOWN = 80

/**
 * Address-bar input with folder completion: as the user types, the folder
 * named by the text before the last "/" is listed (folders only, cached per
 * folder) and its children matching the rest are suggested. Tab or a click
 * completes; Arrow keys move; Enter opens the typed path unless a suggestion
 * was picked with the arrows.
 */
export const PathInput = React.forwardRef<HTMLInputElement, Props>(function PathInput({ serverId, base, hidden, value, onChange, onSubmit, onCancel }, ref) {
  const cache = React.useRef(new Map<string, string[]>())
  const [names, setNames] = React.useState<{ key: string; list: string[] } | null>(null)
  const [active, setActive] = React.useState(-1)
  const [open, setOpen] = React.useState(true)
  const listRef = React.useRef<HTMLDivElement>(null)

  const cut = value.lastIndexOf("/")
  const head = value.slice(0, cut + 1)
  const tail = value.slice(cut + 1)
  const dir = head.startsWith("/") ? P.clean(head) : P.join(base, head)
  const wantHidden = hidden || tail.startsWith(".")
  const key = `${serverId}\u0000${dir}\u0000${wantHidden ? 1 : 0}`

  React.useEffect(() => {
    const cached = cache.current.get(key)
    if (cached) {
      setNames({ key, list: cached })
      return
    }
    let alive = true
    const h = setTimeout(() => {
      FilesAPI.completeDirs(serverId, dir, wantHidden)
        .then((list) => {
          cache.current.set(key, list)
          if (alive) setNames({ key, list })
        })
        .catch(() => {
          // Missing folder or no permission: just no suggestions (not cached,
          // so a flaky link can recover on the next keystroke).
          if (alive) setNames({ key, list: [] })
        })
    }, 120)
    return () => {
      alive = false
      clearTimeout(h)
    }
  }, [key, serverId, dir, wantHidden])

  React.useEffect(() => {
    setActive(-1)
    setOpen(true)
  }, [value])

  const matches = React.useMemo(() => {
    if (!names || names.key !== key) return []
    const lower = tail.toLowerCase()
    const exact: string[] = []
    const loose: string[] = []
    for (const n of names.list) {
      if (n === tail) continue
      if (n.startsWith(tail)) exact.push(n)
      else if (n.toLowerCase().startsWith(lower)) loose.push(n)
    }
    return [...exact, ...loose].slice(0, MAX_SHOWN)
  }, [names, key, tail])

  const show = open && matches.length > 0

  React.useEffect(() => {
    if (active < 0) return
    listRef.current?.children[active]?.scrollIntoView({ block: "nearest" })
  }, [active])

  const complete = (name: string) => onChange(head + name + "/")

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    switch (e.key) {
      case "ArrowDown":
        if (!show) return
        e.preventDefault()
        setActive((a) => (a + 1) % matches.length)
        return
      case "ArrowUp":
        if (!show) return
        e.preventDefault()
        setActive((a) => (a <= 0 ? matches.length - 1 : a - 1))
        return
      case "Tab":
        e.preventDefault()
        if (show) complete(matches[Math.max(active, 0)])
        return
      case "Enter":
        e.preventDefault()
        if (show && active >= 0) complete(matches[active])
        else onSubmit(value)
        return
      case "Escape":
        e.preventDefault()
        e.stopPropagation()
        if (show) setOpen(false)
        else onCancel()
        return
    }
  }

  return (
    <div className="relative">
      <Input
        ref={ref}
        ltr
        autoFocus
        value={value}
        role="combobox"
        aria-expanded={show}
        aria-autocomplete="list"
        onChange={(e) => onChange(e.target.value)}
        onBlur={onCancel}
        onKeyDown={onKeyDown}
        className="h-7 font-mono text-xs"
      />
      {show && (
        <div ref={listRef} role="listbox" className="absolute inset-x-0 top-full z-50 mt-1 max-h-64 overflow-y-auto rounded-[12px] border border-line-2 bg-panel p-1">
          {matches.map((n, i) => (
            <div
              key={n}
              role="option"
              aria-selected={i === active}
              onMouseDown={(e) => {
                e.preventDefault()
                complete(n)
              }}
              onMouseEnter={() => setActive(i)}
              className={cn("flex h-7 cursor-default items-center gap-2 rounded-[8px] px-2 font-mono text-xs", i === active ? "bg-panel-2 text-ink" : "text-ink-2")}
            >
              <FolderIcon className="size-3.5 shrink-0 text-ink-3" />
              <span className="truncate">
                <span className="text-ink">{n.slice(0, tail.length)}</span>
                {n.slice(tail.length)}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  )
})
