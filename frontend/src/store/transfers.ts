import { create } from "zustand"
import type { TransferItem, TransferProgress } from "@/lib/types"

interface TransfersState {
  items: Record<number, TransferItem>
  order: number[]
  setAll(items: TransferItem[]): void
  upsert(item: TransferItem): void
  progress(list: TransferProgress[]): void
  remove(id: number): void
}

export const useTransfers = create<TransfersState>((set) => ({
  items: {},
  order: [],
  setAll: (list) =>
    set(() => {
      const items: Record<number, TransferItem> = {}
      for (const it of list) items[it.id] = it
      return { items, order: list.map((i) => i.id) }
    }),
  upsert: (it) =>
    set((st) => {
      const exists = !!st.items[it.id]
      return { items: { ...st.items, [it.id]: it }, order: exists ? st.order : [...st.order, it.id] }
    }),
  progress: (list) =>
    set((st) => {
      const items = { ...st.items }
      for (const p of list) {
        const cur = items[p.id]
        if (!cur) continue
        items[p.id] = { ...cur, transferred: p.transferred, size: p.size || cur.size, speed: p.speed, avgSpeed: p.avgSpeed, eta: p.eta, phase: p.phase, status: "running" }
      }
      return { items }
    }),
  remove: (id) =>
    set((st) => {
      const items = { ...st.items }
      delete items[id]
      return { items, order: st.order.filter((x) => x !== id) }
    }),
}))

export function activeCount(items: Record<number, TransferItem>): number {
  let n = 0
  for (const id in items) {
    const s = items[id].status
    if (s === "running" || s === "queued" || s === "waiting") n++
  }
  return n
}
