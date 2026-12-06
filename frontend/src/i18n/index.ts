import i18n from "i18next"
import { initReactI18next } from "react-i18next"
import en from "./locales/en.json"
import fa from "./locales/fa.json"
import type { Lang } from "@/lib/types"

export const LANGS: Record<Lang, { label: string; dir: "rtl" | "ltr" }> = {
  fa: { label: "فارسی", dir: "rtl" },
  en: { label: "English", dir: "ltr" },
}

const STORAGE_KEY = "rxssh-lang"

function initial(): Lang {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    if (v === "fa" || v === "en") return v
  } catch {
    /* ignore */
  }
  return "fa"
}

void i18n.use(initReactI18next).init({
  resources: { fa: { translation: fa }, en: { translation: en } },
  lng: initial(),
  fallbackLng: "fa",
  supportedLngs: ["fa", "en"],
  initAsync: false,
  returnNull: false,
  returnEmptyString: false,
  interpolation: { escapeValue: false },
  react: { useSuspense: false },
})

export function applyLanguage(lang: Lang) {
  const root = document.documentElement
  root.lang = lang
  root.dir = LANGS[lang].dir
  try {
    localStorage.setItem(STORAGE_KEY, lang)
  } catch {
    /* ignore */
  }
  if (i18n.resolvedLanguage !== lang) void i18n.changeLanguage(lang)
}

export default i18n
