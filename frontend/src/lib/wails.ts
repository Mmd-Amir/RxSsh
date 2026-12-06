// Thin typed bridge over the Wails runtime that Wails injects into the page
// (window.go for bound Go methods, window.runtime for events/window/clipboard).
// We call bindings by name instead of relying on generated files.

type AnyFn = (...args: unknown[]) => Promise<unknown>

interface WailsRuntime {
  EventsOn(name: string, cb: (...data: any[]) => void): () => void
  EventsOff(name: string, ...more: string[]): void
  WindowMinimise(): void
  WindowToggleMaximise(): void
  WindowIsMaximised(): Promise<boolean>
  WindowFullscreen(): void
  WindowUnfullscreen(): void
  WindowIsFullscreen(): Promise<boolean>
  Quit(): void
  ClipboardGetText(): Promise<string>
  ClipboardSetText(text: string): Promise<boolean>
  OnFileDrop(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void
  OnFileDropOff(): void
  BrowserOpenURL(url: string): void
}

declare global {
  interface Window {
    go?: Record<string, Record<string, Record<string, AnyFn>>>
    runtime?: WailsRuntime
  }
}

export function hasRuntime(): boolean {
  return typeof window !== "undefined" && !!window.runtime && !!window.go
}

/** Calls a bound Go method: package "app", struct, method. */
export function call<T>(struct: string, method: string, ...args: unknown[]): Promise<T> {
  const fn = window.go?.app?.[struct]?.[method]
  if (!fn) return Promise.reject(new Error(JSON.stringify({ code: "internal", detail: `binding ${struct}.${method} unavailable` })))
  return fn(...args) as Promise<T>
}

export function on<T = unknown>(name: string, cb: (data: T) => void): () => void {
  if (!window.runtime) return () => {}
  return window.runtime.EventsOn(name, cb as (...d: unknown[]) => void)
}

export const rt = {
  minimise: () => window.runtime?.WindowMinimise(),
  toggleMaximise: () => window.runtime?.WindowToggleMaximise(),
  isMaximised: () => window.runtime?.WindowIsMaximised() ?? Promise.resolve(false),
  fullscreen: () => window.runtime?.WindowFullscreen(),
  unfullscreen: () => window.runtime?.WindowUnfullscreen(),
  isFullscreen: () => window.runtime?.WindowIsFullscreen() ?? Promise.resolve(false),
  quit: () => window.runtime?.Quit(),
  clipboardGet: async (): Promise<string> => {
    try {
      if (window.runtime) return (await window.runtime.ClipboardGetText()) ?? ""
      return await navigator.clipboard.readText()
    } catch {
      return ""
    }
  },
  clipboardSet: async (text: string): Promise<void> => {
    try {
      if (window.runtime) await window.runtime.ClipboardSetText(text)
      else await navigator.clipboard.writeText(text)
    } catch {
      /* clipboard unavailable */
    }
  },
  onFileDrop: (cb: (x: number, y: number, paths: string[]) => void) => window.runtime?.OnFileDrop(cb, true),
  offFileDrop: () => window.runtime?.OnFileDropOff(),
  openURL: (url: string) => window.runtime?.BrowserOpenURL(url),
}
