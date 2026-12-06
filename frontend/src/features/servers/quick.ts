import type { ServerInput } from "@/lib/types"

/** Builds a saved profile for quick connect (auth: auto; password is asked when needed). */
export function quickInput(p: { user: string; host: string; port: number }): ServerInput {
  return {
    id: 0,
    name: `${p.user}@${p.host}`,
    host: p.host,
    port: p.port,
    username: p.user,
    authMethod: "auto",
    hasPassword: false,
    keyPath: "",
    hasPrivateKey: false,
    hasPassphrase: false,
    groupId: 0,
    jumpServerId: 0,
    favorite: false,
    color: "",
    icon: "server",
    notes: "",
    keepAliveSec: 0,
    persistSession: "",
    startupDir: "",
    termType: "",
    sort: 0,
    connectCount: 0,
    lastConnectedAt: 0,
    createdAt: 0,
    updatedAt: 0,
    password: { action: "keep", value: "" },
    privateKey: { action: "keep", value: "" },
    passphrase: { action: "keep", value: "" },
  }
}
