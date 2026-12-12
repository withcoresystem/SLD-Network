import { writable } from 'svelte/store'

export type ToastKind = 'error' | 'success' | 'info' | 'warning'

export interface ToastItem {
  id: number
  kind: ToastKind
  title: string
  message: string
}

export const toasts = writable<ToastItem[]>([])

let nextId = 1

export function dismissToast(id: number) {
  toasts.update((items) => items.filter((item) => item.id !== id))
}

export function pushToast(kind: ToastKind, title: string, message: string, ttl = 7000) {
  const text = String(message || '').trim()
  if (!text) return
  const id = nextId++
  let added = false
  toasts.update((items) => {
    if (items.some((item) => item.kind === kind && item.message === text)) return items
    added = true
    return [...items, { id, kind, title, message: text }].slice(-4)
  })
  if (added && typeof window !== 'undefined') {
    window.setTimeout(() => dismissToast(id), ttl)
  }
}
