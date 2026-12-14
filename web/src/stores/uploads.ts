import { create } from 'zustand'
import type { FileInfo } from '@/api/schemas'

interface UploadsState {
  sent: FileInfo[]
  remember: (file: FileInfo) => void
  reset: () => void
}

export const useUploadsStore = create<UploadsState>()((set) => ({
  sent: [],
  remember: (file) => {
    set((state) => ({ sent: [file, ...state.sent.filter((item) => item.id !== file.id)] }))
  },
  reset: () => {
    set({ sent: [] })
  },
}))
