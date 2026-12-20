import type { Approval, ApprovalScope, Profile, Role, User } from '@/api/schemas'

type Viewer = Pick<Profile, 'id' | 'role'>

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

export function canDecide(viewer: Viewer, approval: Approval): boolean {
  if (approval.status !== 'pending' || approval.requester_id === viewer.id) {
    return false
  }
  if (approval.approver_id === null) {
    return viewer.role === 'admin'
  }
  return approval.approver_id === viewer.id && approves(viewer.role)
}

export function canCancel(viewer: Viewer, approval: Approval): boolean {
  return approval.status === 'pending' && approval.requester_id === viewer.id
}
