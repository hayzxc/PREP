import type { LeaveRequest, Profile, Role, User } from '@/api/schemas'
import { approverCandidates } from '@/features/approvals/permissions'

export function managesHr(role: Role): boolean {
  return role === 'hr' || role === 'admin'
}

export function canRequestLeave(role: Role): boolean {
  return role !== 'admin'
}

export function canCancelLeave(me: Pick<Profile, 'id'>, leave: LeaveRequest): boolean {
  return leave.user_id === me.id && leave.status === 'pending' && leave.approval_id !== null
}

export function leaveApproverCandidates(users: User[], me: Pick<Profile, 'id' | 'role' | 'division_id'>): User[] {
  return approverCandidates(users, me).filter((user) => user.role === 'admin' || user.division_id === me.division_id)
}
