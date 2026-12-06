import i18n from "@/i18n"

export interface WireError {
  code: string
  detail: string
  params: Record<string, string>
  temporary: boolean
}

/** Parses an error coming from a Go binding (JSON produced by errs.Wire). */
export function parseError(err: unknown): WireError {
  const raw = err instanceof Error ? err.message : typeof err === "string" ? err : JSON.stringify(err)
  try {
    const obj = JSON.parse(raw)
    if (obj && typeof obj === "object" && typeof obj.code === "string") {
      return { code: obj.code, detail: obj.detail ?? "", params: obj.params ?? {}, temporary: !!obj.temporary }
    }
  } catch {
    /* not JSON */
  }
  return { code: "internal", detail: raw ?? "", params: {}, temporary: false }
}

/** Translated, user-facing message for an error. */
export function errorMessage(err: unknown): string {
  const e = parseError(err)
  const key = `errors.${e.code}`
  if (i18n.exists(key)) return i18n.t(key, e.params)
  return i18n.t("errors.internal")
}

export function errorCode(err: unknown): string {
  return parseError(err).code
}
