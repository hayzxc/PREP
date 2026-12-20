import type { LeaveRequest, Profile, Role } from '@/api/schemas'

export function managesHr(role: Role): boolean {
  return role === 'hr' || role === 'admin'
}

export function canRequestLeave(role: Role): boolean {
  return role !== 'admin'
}

export function canCancelLeave(me: Pick<Profile, 'id'>, leave: LeaveRequest): boolean {
  return leave.user_id === me.id && leave.status === 'pending' && leave.approval_id !== null
}
