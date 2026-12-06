import i18n from "@/i18n"

function locale(): string {
  return i18n.resolvedLanguage === "fa" ? "fa-IR" : "en-US"
}

const nfCache = new Map<string, Intl.NumberFormat>()
function nf(digits: number): Intl.NumberFormat {
  const key = `${locale()}:${digits}`
  let f = nfCache.get(key)
  if (!f) {
    f = new Intl.NumberFormat(locale(), { maximumFractionDigits: digits, minimumFractionDigits: 0 })
    nfCache.set(key, f)
  }
  return f
}

export function num(n: number, digits = 0): string {
  if (!Number.isFinite(n)) return "—"
  return nf(digits).format(n)
}

const UNITS_EN = ["B", "KB", "MB", "GB", "TB", "PB"]

/** Bytes are always shown with Latin unit symbols (KB/MB), digits localized. */
export function bytes(n: number, digits = 1): string {
  if (!Number.isFinite(n) || n < 0) return "—"
  let i = 0
  let v = n
  while (v >= 1024 && i < UNITS_EN.length - 1) {
    v /= 1024
    i++
  }
  return `${num(v, i === 0 ? 0 : digits)} ${UNITS_EN[i]}`
}

export function speed(bps: number): string {
  if (!bps || bps <= 0) return `${num(0)} B/s`
  return `${bytes(bps)}/s`
}

export function percent(part: number, total: number): number {
  if (!total || total <= 0) return 0
  return Math.max(0, Math.min(100, (part / total) * 100))
}

export function duration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "—"
  const s = Math.floor(seconds)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  const t = i18n.t.bind(i18n)
  if (h > 24) return t("time.days", { n: num(Math.floor(h / 24)) }) + " " + t("time.hours", { n: num(h % 24) })
  if (h > 0) return t("time.hours", { n: num(h) }) + " " + t("time.minutes", { n: num(m) })
  if (m > 0) return t("time.minutes", { n: num(m) }) + " " + t("time.seconds", { n: num(sec) })
  return t("time.seconds", { n: num(sec) })
}

export function dateTime(unix: number): string {
  if (!unix) return "—"
  const d = new Date(unix * 1000)
  return new Intl.DateTimeFormat(locale(), { dateStyle: "short", timeStyle: "short" }).format(d)
}

export function relative(unix: number): string {
  if (!unix) return "—"
  const diff = Date.now() / 1000 - unix
  const rtf = new Intl.RelativeTimeFormat(locale(), { numeric: "auto" })
  if (diff < 60) return rtf.format(-Math.round(diff), "second")
  if (diff < 3600) return rtf.format(-Math.round(diff / 60), "minute")
  if (diff < 86400) return rtf.format(-Math.round(diff / 3600), "hour")
  return rtf.format(-Math.round(diff / 86400), "day")
}

export function ms(n: number): string {
  return `${num(Math.round(n))} ms`
}
