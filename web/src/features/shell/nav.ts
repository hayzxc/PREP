import type { Role } from '@/api/schemas'

export type View = 'chat' | 'tasks' | 'files' | 'admin'

export interface NavItem {
  view: View
  label: string
}

const chat: NavItem = { view: 'chat', label: 'Chat' }
const tasks: NavItem = { view: 'tasks', label: 'Tugas' }
const files: NavItem = { view: 'files', label: 'File' }
const admin: NavItem = { view: 'admin', label: 'Admin' }

export function navItemsFor(role: Role): NavItem[] {
  switch (role) {
    case 'admin':
      return [chat, files, admin]
    case 'head':
    case 'staff':
      return [chat, tasks, files]
  }
}

export function canOpen(role: Role, view: View): boolean {
  return navItemsFor(role).some((item) => item.view === view)
}
