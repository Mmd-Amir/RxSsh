// POSIX path helpers for remote paths (never use these for Windows paths).

export function clean(p: string): string {
  if (!p) return "/"
  const abs = p.startsWith("/")
  const out: string[] = []
  for (const part of p.split("/")) {
    if (!part || part === ".") continue
    if (part === "..") {
      if (out.length) out.pop()
      continue
    }
    out.push(part)
  }
  return (abs ? "/" : "") + out.join("/") || "/"
}

export function join(...parts: string[]): string {
  return clean(parts.filter(Boolean).join("/"))
}

export function dirname(p: string): string {
  const c = clean(p)
  if (c === "/") return "/"
  const i = c.lastIndexOf("/")
  return i <= 0 ? "/" : c.slice(0, i)
}

export function basename(p: string): string {
  const c = clean(p)
  if (c === "/") return "/"
  return c.slice(c.lastIndexOf("/") + 1)
}

export function crumbs(p: string): { name: string; path: string }[] {
  const c = clean(p)
  const out = [{ name: "/", path: "/" }]
  let acc = ""
  for (const part of c.split("/").filter(Boolean)) {
    acc += "/" + part
    out.push({ name: part, path: acc })
  }
  return out
}

export function ext(name: string): string {
  const n = name.toLowerCase()
  for (const multi of [".tar.gz", ".tar.bz2", ".tar.xz"]) if (n.endsWith(multi)) return multi.slice(1)
  const i = n.lastIndexOf(".")
  return i > 0 ? n.slice(i + 1) : ""
}

const ARCHIVE_EXT = ["zip", "tar", "tar.gz", "tgz", "tar.bz2", "tbz2", "tar.xz", "txz", "gz", "7z", "rar"]
export function isArchive(name: string): boolean {
  return ARCHIVE_EXT.includes(ext(name))
}

const IMAGE_EXT = ["png", "jpg", "jpeg", "gif", "webp", "bmp", "ico", "svg"]
export function isImage(name: string): boolean {
  return IMAGE_EXT.includes(ext(name))
}

export function isHtml(name: string): boolean {
  const e = ext(name)
  return e === "html" || e === "htm" || e === "xhtml"
}

/** Windows path basename (for local paths). */
export function winBase(p: string): string {
  const parts = p.split(/[\\/]/).filter(Boolean)
  return parts[parts.length - 1] ?? p
}

export function winJoin(a: string, b: string): string {
  if (!a) return b
  return a.endsWith("\\") ? a + b : a + "\\" + b
}
