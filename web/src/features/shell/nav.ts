import type { Role } from '@/api/schemas'

export type View = 'home' | 'chat' | 'leave' | 'tasks' | 'approvals' | 'hris' | 'profile' | 'admin'

export interface NavItem {
  view: View
  label: string
}

const home: NavItem = { view: 'home', label: 'Beranda' }
const chat: NavItem = { view: 'chat', label: 'Chat' }
const leave: NavItem = { view: 'leave', label: 'Cuti & Izin' }
const tasks: NavItem = { view: 'tasks', label: 'Tugas' }
const approvals: NavItem = { view: 'approvals', label: 'Persetujuan' }
const hris: NavItem = { view: 'hris', label: 'HRIS' }
const profile: NavItem = { view: 'profile', label: 'Profil' }
const admin: NavItem = { view: 'admin', label: 'Admin' }

export function navItemsFor(role: Role): NavItem[] {
  switch (role) {
    case 'admin':
      return [home, chat, tasks, approvals, hris, admin, profile]
    case 'hr':
      return [home, chat, leave, hris, profile]
    case 'head':
      return [home, chat, leave, tasks, approvals, hris, profile]
    case 'staff':
      return [home, chat, leave, tasks, profile]
  }
}

export function canOpen(role: Role, view: View): boolean {
  return navItemsFor(role).some((item) => item.view === view)
}

export function resolveView(role: Role, view: View): View {
  if (canOpen(role, view)) {
    return view
  }
  return view === 'approvals' && canOpen(role, 'leave') ? 'leave' : 'home'
}
