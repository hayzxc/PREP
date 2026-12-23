import { create } from 'zustand'
import type { View } from '@/features/shell/nav'

interface NavState {
  view: View
  taskId: string | null
  approvalId: string | null
  fileId: string | null
  setView: (view: View) => void
  openTask: (taskId: string | null) => void
  openApproval: (approvalId: string | null) => void
  openFile: (fileId: string | null) => void
  reset: () => void
}

export const useNavStore = create<NavState>()((set) => ({
  view: 'chat',
  taskId: null,
  approvalId: null,
  fileId: null,
  setView: (view) => {
    set({ view })
  },
  openTask: (taskId) => {
    set(taskId === null ? { taskId } : { taskId, view: 'tasks' })
  },
  openApproval: (approvalId) => {
    set(approvalId === null ? { approvalId } : { approvalId, view: 'approvals' })
  },
  openFile: (fileId) => {
    set({ fileId })
  },
  reset: () => {
    set({ view: 'chat', taskId: null, approvalId: null, fileId: null })
  },
}))
