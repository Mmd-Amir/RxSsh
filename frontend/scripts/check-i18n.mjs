// Verifies that every static translation key used in src/ exists in both
// locale files, and that fa.json and en.json have the same key set.
// Usage: node scripts/check-i18n.mjs [--list]
import { readFileSync, readdirSync, statSync } from "node:fs"
import { join, dirname } from "node:path"
import { fileURLToPath } from "node:url"

const root = join(dirname(fileURLToPath(import.meta.url)), "..", "src")
const files = []
const walk = (d) => {
  for (const f of readdirSync(d)) {
    const p = join(d, f)
    if (statSync(p).isDirectory()) walk(p)
    else if (/\.(tsx?|mts)$/.test(f)) files.push(p)
  }
}
walk(root)

const used = new Set()
const re = /\b(?:t|i18n\.t)\(\s*"([a-zA-Z0-9_.]+)"/g
for (const f of files) {
  const s = readFileSync(f, "utf8")
  for (const m of s.matchAll(re)) used.add(m[1])
}

const flatten = (obj, prefix = "", out = new Set()) => {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === "object") flatten(v, key, out)
    else out.add(key)
  }
  return out
}
const fa = flatten(JSON.parse(readFileSync(join(root, "i18n/locales/fa.json"), "utf8")))
const en = flatten(JSON.parse(readFileSync(join(root, "i18n/locales/en.json"), "utf8")))

if (process.argv.includes("--list")) {
  console.log([...used].sort().join("\n"))
  process.exit(0)
}

let bad = 0
for (const k of [...used].sort()) {
  if (!fa.has(k)) (bad++, console.log("missing in fa:", k))
  if (!en.has(k)) (bad++, console.log("missing in en:", k))
}
for (const k of fa) if (!en.has(k)) (bad++, console.log("only in fa:", k))
for (const k of en) if (!fa.has(k)) (bad++, console.log("only in en:", k))
console.log(bad ? `${bad} problem(s)` : `ok: ${used.size} keys used, ${fa.size} defined`)
process.exit(bad ? 1 : 0)
