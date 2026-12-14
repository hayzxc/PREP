import type { Conversation, Profile, Role, User } from '@/api/schemas'

export type ChannelType = 'division' | 'cross'

export function channelTypesFor(role: Role): ChannelType[] {
  switch (role) {
    case 'admin':
      return ['cross']
    case 'head':
      return ['division', 'cross']
    case 'staff':
      return []
  }
}

export function canManageMembers(actor: Pick<Profile, 'role' | 'division_id'>, conversation: Conversation): boolean {
  if (conversation.type === 'dm' || conversation.is_default) {
    return false
  }
  if (actor.role === 'admin') {
    return true
  }
  return (
    actor.role === 'head' &&
    conversation.type === 'division' &&
    actor.division_id !== null &&
    conversation.division_id === actor.division_id
  )
}

export function eligibleMembers(users: User[], type: ChannelType, divisionId: string | null): User[] {
  return users.filter((user) => user.is_active && (type === 'cross' || (divisionId !== null && user.division_id === divisionId)))
}

export function conversationTitle(conversation: Conversation, selfId: string, nameOf: (id: string) => string): string {
  if (conversation.type === 'dm') {
    const other = conversation.member_ids.find((id) => id !== selfId) ?? selfId
    return nameOf(other)
  }
  return conversation.name ?? 'Channel tanpa nama'
}

export function dmPartner(conversation: Conversation, selfId: string): string | null {
  if (conversation.type !== 'dm') {
    return null
  }
  return conversation.member_ids.find((id) => id !== selfId) ?? null
}
