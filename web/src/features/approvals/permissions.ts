import type { Approval, ApprovalScope, Profile, Role, User } from '@/api/schemas'

type Viewer = Pick<Profile, 'id' | 'role'>

type Decider = Viewer & Pick<Profile, 'division_id'>

function approves(role: Role): boolean {
  return role === 'head' || role === 'admin'
}

export function canRequestApproval(viewer: Viewer): boolean {
  return viewer.role !== 'admin'
}

export function scopesFor(viewer: Viewer): ApprovalScope[] {
  switch (viewer.role) {
    case 'admin':
      return ['inbox', 'decided', 'mine']
    case 'head':
      return ['inbox', 'mine', 'decided']
    case 'hr':
    case 'staff':
      return ['mine', 'decided']
  }
}

export function approverCandidates(users: User[], viewer: Viewer): User[] {
  return users
    .filter((user) => user.is_active && user.id !== viewer.id && approves(user.role))
    .sort((a, b) => a.name.localeCompare(b.name))
}

export function canDecide(viewer: Decider, approval: Approval): boolean {
  if (approval.status !== 'pending' || approval.requester_id === viewer.id) {
    return false
  }
  const divisionId = approval.approver_division_id
  if (approval.approver_id === null) {
    return viewer.role === 'admin' || (viewer.role === 'head' && divisionId !== null && viewer.division_id === divisionId)
  }
  if (approval.approver_id !== viewer.id || !approves(viewer.role)) {
    return false
  }
  return viewer.role !== 'head' || divisionId === null || viewer.division_id === divisionId
}

export function approverLabel(
  request: Pick<Approval, 'approver_id' | 'approver_division_id'>,
  decidedBy: string | null,
  nameOf: (userId: string) => string,
): string {
  const userId = decidedBy ?? request.approver_id
  if (userId !== null) {
    return nameOf(userId)
  }
  return request.approver_division_id === null ? 'Admin' : 'Kepala divisi atau admin'
}

export function canCancel(viewer: Viewer, approval: Approval): boolean {
  return approval.status === 'pending' && approval.requester_id === viewer.id
}
