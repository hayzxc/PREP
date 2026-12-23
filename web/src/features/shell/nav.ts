import {
  CalendarDaysIcon,
  HouseIcon,
  ListChecksIcon,
  MessageCircleIcon,
  ShieldCheckIcon,
  StampIcon,
  UserRoundIcon,
  UsersRoundIcon,
  type LucideIcon,
} from 'lucide-react'
import type { Role } from '@/api/schemas'

export type View = 'home' | 'chat' | 'leave' | 'tasks' | 'approvals' | 'hris' | 'profile' | 'admin'

export interface NavItem {
  view: View
  label: string
  icon: LucideIcon
}

const chat: NavItem = { view: 'chat', label: 'Chat', icon: MessageCircleIcon }
const home: NavItem = { view: 'home', label: 'Beranda', icon: HouseIcon }
const leave: NavItem = { view: 'leave', label: 'Cuti & Izin', icon: CalendarDaysIcon }
const tasks: NavItem = { view: 'tasks', label: 'Tugas', icon: ListChecksIcon }
const approvals: NavItem = { view: 'approvals', label: 'Persetujuan', icon: StampIcon }
const hris: NavItem = { view: 'hris', label: 'HRIS', icon: UsersRoundIcon }
const admin: NavItem = { view: 'admin', label: 'Admin', icon: ShieldCheckIcon }

export const profileItem: NavItem = { view: 'profile', label: 'Profil', icon: UserRoundIcon }

export function navItemsFor(role: Role): NavItem[] {
  switch (role) {
    case 'admin':
      return [chat, home, tasks, approvals, hris, admin]
    case 'hr':
      return [chat, home, leave, hris]
    case 'head':
      return [chat, home, leave, tasks, approvals, hris]
    case 'staff':
      return [chat, home, leave, tasks]
  }
}

export function canOpen(role: Role, view: View): boolean {
  return view === 'profile' || navItemsFor(role).some((item) => item.view === view)
}

export function resolveView(role: Role, view: View): View {
  if (canOpen(role, view)) {
    return view
  }
  return view === 'approvals' && canOpen(role, 'leave') ? 'leave' : 'home'
}
