import { create } from 'zustand'

export interface Toast {
  id: number
  tone: 'info' | 'error'
  text: string
}

interface ToastState {
  toasts: Toast[]
  push: (tone: Toast['tone'], text: string) => void
  dismiss: (id: number) => void
  clear: () => void
}

let nextId = 1

export const useToastStore = create<ToastState>()((set) => ({
  toasts: [],
  push: (tone, text) => {
    const id = nextId++
    set((state) => ({ toasts: [...state.toasts.slice(-3), { id, tone, text }] }))
    window.setTimeout(() => {
      set((state) => ({ toasts: state.toasts.filter((toast) => toast.id !== id) }))
    }, 6000)
  },
  dismiss: (id) => {
    set((state) => ({ toasts: state.toasts.filter((toast) => toast.id !== id) }))
  },
  clear: () => {
    set({ toasts: [] })
  },
}))

export function toastError(text: string): void {
  useToastStore.getState().push('error', text)
}

export function toastInfo(text: string): void {
  useToastStore.getState().push('info', text)
}
