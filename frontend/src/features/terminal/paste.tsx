import i18n from "@/i18n"
import { CommandsAPI } from "@/lib/api"
import { useApp } from "@/store/app"
import { confirmEx } from "@/components/confirm"

/**
 * Guards pastes into a terminal: multi-line text (which a shell would run
 * line by line) and text matching destructive patterns ask first.
 * Returns the text to send, or null if the user cancelled.
 */
export async function guardPaste(text: string): Promise<string | null> {
  if (!text) return null
  const s = useApp.getState().settings
  const multiline = /\r|\n/.test(text.replace(/[\r\n]+$/, ""))
  let dangerous: string[] = []
  try {
    dangerous = (await CommandsAPI.check(text)) ?? []
  } catch {
    dangerous = []
  }
  const needMulti = multiline && (s?.terminal.multilinePasteWarn ?? true)
  const needDanger = dangerous.length > 0 && (s?.security.confirmDestructive ?? true)
  if (!needMulti && !needDanger) return text
  const lines = text.split(/\r?\n/).length
  const res = await confirmEx({
    title: needDanger ? i18n.t("paste.dangerTitle") : i18n.t("paste.multiTitle"),
    description: (
      <>
        {needMulti && <p>{i18n.t("paste.multiBody", { n: lines })}</p>}
        {needDanger && <p className="text-danger">{i18n.t("paste.dangerBody", { reasons: dangerous.map((d) => i18n.t(`danger.${d}`)).join("، ") })}</p>}
      </>
    ),
    detail: text.length > 4000 ? text.slice(0, 4000) + "\n…" : text,
    danger: needDanger,
    choices: multiline
      ? [
          { value: "single", label: i18n.t("paste.asSingleLine") },
          { value: "paste", label: i18n.t("paste.pasteAll"), variant: needDanger ? "danger" : "primary" },
        ]
      : [{ value: "paste", label: i18n.t("paste.pasteAll"), variant: "danger" }],
  })
  if (!res.ok) return null
  if (res.choice === "single") return text.replace(/[\r\n]+/g, " ").trim()
  return text
}
