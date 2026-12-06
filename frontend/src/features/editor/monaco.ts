// Monaco is bundled locally (no CDN). Workers are built by Vite and loaded
// from the embedded assets. Extra languages missing from Monaco (nginx,
// TOML, .env) are registered with small Monarch grammars.
import * as monaco from "monaco-editor"
import EditorWorker from "monaco-editor/esm/vs/editor/editor.worker?worker"
import JsonWorker from "monaco-editor/esm/vs/language/json/json.worker?worker"
import CssWorker from "monaco-editor/esm/vs/language/css/css.worker?worker"
import HtmlWorker from "monaco-editor/esm/vs/language/html/html.worker?worker"
import TsWorker from "monaco-editor/esm/vs/language/typescript/ts.worker?worker"

declare global {
  interface Window {
    MonacoEnvironment?: monaco.Environment
  }
}

self.MonacoEnvironment = {
  getWorker(_id: string, label: string) {
    if (label === "json") return new JsonWorker()
    if (label === "css" || label === "scss" || label === "less") return new CssWorker()
    if (label === "html" || label === "handlebars" || label === "razor") return new HtmlWorker()
    if (label === "typescript" || label === "javascript") return new TsWorker()
    return new EditorWorker()
  },
}

let registered = false

export function setupMonaco(): typeof monaco {
  if (registered) return monaco
  registered = true

  monaco.languages.register({ id: "nginx", extensions: [".nginx"], aliases: ["Nginx"] })
  monaco.languages.setMonarchTokensProvider("nginx", {
    keywords: ["server", "location", "upstream", "http", "events", "listen", "server_name", "root", "index", "proxy_pass", "return", "rewrite", "include", "if", "set", "try_files", "ssl_certificate", "ssl_certificate_key", "add_header", "access_log", "error_log", "worker_processes", "gzip"],
    tokenizer: {
      root: [
        [/#.*$/, "comment"],
        [/"([^"\\]|\\.)*"/, "string"],
        [/'([^'\\]|\\.)*'/, "string"],
        [/\$[A-Za-z_][\w]*/, "variable"],
        [/\b\d+(k|m|g|s|ms|h|d)?\b/i, "number"],
        [/[{};]/, "delimiter"],
        [/[A-Za-z_][\w.-]*/, { cases: { "@keywords": "keyword", "@default": "identifier" } }],
      ],
    },
  })
  monaco.languages.setLanguageConfiguration("nginx", {
    comments: { lineComment: "#" },
    brackets: [["{", "}"]],
    autoClosingPairs: [
      { open: "{", close: "}" },
      { open: '"', close: '"' },
      { open: "'", close: "'" },
    ],
  })

  monaco.languages.register({ id: "toml", extensions: [".toml"], aliases: ["TOML"] })
  monaco.languages.setMonarchTokensProvider("toml", {
    tokenizer: {
      root: [
        [/#.*$/, "comment"],
        [/^\s*\[\[?[^\]]+\]\]?/, "type"],
        [/^\s*[A-Za-z0-9_.-]+(?=\s*=)/, "key"],
        [/"""/, "string", "@mstring"],
        [/"([^"\\]|\\.)*"/, "string"],
        [/'[^']*'/, "string"],
        [/\b(true|false)\b/, "keyword"],
        [/\d{4}-\d{2}-\d{2}([T ][\d:.]+)?(Z|[+-]\d{2}:\d{2})?/, "number"],
        [/[+-]?\d[\d_]*(\.\d+)?([eE][+-]?\d+)?/, "number"],
      ],
      mstring: [
        [/"""/, "string", "@pop"],
        [/./, "string"],
      ],
    },
  })
  monaco.languages.setLanguageConfiguration("toml", { comments: { lineComment: "#" } })

  monaco.languages.register({ id: "dotenv", aliases: ["ENV"] })
  monaco.languages.setMonarchTokensProvider("dotenv", {
    tokenizer: {
      root: [
        [/#.*$/, "comment"],
        [/^\s*(export\s+)?[A-Za-z_][A-Za-z0-9_]*(?==)/, "key"],
        [/"([^"\\]|\\.)*"/, "string"],
        [/'[^']*'/, "string"],
        [/\$\{?[A-Za-z_][A-Za-z0-9_]*\}?/, "variable"],
      ],
    },
  })
  monaco.languages.setLanguageConfiguration("dotenv", { comments: { lineComment: "#" } })

  monaco.editor.defineTheme("rx-dark", {
    base: "vs-dark",
    inherit: true,
    rules: [
      { token: "key", foreground: "8cbcff" },
      { token: "comment", foreground: "6f6f6f" },
    ],
    colors: {
      "editor.background": "#0b0b0b",
      "editor.lineHighlightBackground": "#141414",
      "editorLineNumber.foreground": "#4a4a4a",
      "editorLineNumber.activeForeground": "#b9b9b9",
      "editorGutter.background": "#0b0b0b",
      "editorWidget.background": "#141414",
      "editorWidget.border": "#2e2e2e",
      "minimap.background": "#0b0b0b",
      "scrollbarSlider.background": "#2e2e2e88",
    },
  })
  monaco.editor.defineTheme("rx-light", {
    base: "vs",
    inherit: true,
    rules: [{ token: "key", foreground: "1f5fbf" }],
    colors: {
      "editor.background": "#ffffff",
      "editor.lineHighlightBackground": "#f2f2ef",
      "editorLineNumber.foreground": "#b0b0ab",
      "editorWidget.border": "#d2d2cd",
    },
  })
  return monaco
}

export { monaco }
