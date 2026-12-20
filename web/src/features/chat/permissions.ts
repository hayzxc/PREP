import type { CreateChannelInput } from '@/api/endpoints'
import type { Conversation, Profile, Role, User } from '@/api/schemas'

export type ChannelType = 'division' | 'cross'

export function channelTypesFor(role: Role): ChannelType[] {
  switch (role) {
    case 'admin':
      return ['division', 'cross']
    case 'head':
      return ['division', 'cross']
    case 'hr':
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
  return users.filter(
    (user) =>
      user.is_active &&
      (type === 'cross' || user.role === 'admin' || (divisionId !== null && user.division_id === divisionId)),
  )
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

export function channelDivisionFor(
  actor: Pick<Profile, 'role' | 'division_id'>,
  type: ChannelType,
  chosenDivisionId: string | null,
): string | null {
  if (type === 'cross') {
    return null
  }
  return actor.role === 'admin' ? chosenDivisionId : actor.division_id
}

export function buildChannelInput(
  actor: Pick<Profile, 'role' | 'division_id'>,
  type: ChannelType,
  name: string,
  memberIds: string[],
  chosenDivisionId: string | null,
): CreateChannelInput | string {
  const trimmed = name.trim()
  if (trimmed === '') {
    return 'Nama channel wajib diisi.'
  }
  const base: CreateChannelInput = { type, name: trimmed, member_ids: memberIds }
  if (type === 'cross' || actor.role !== 'admin') {
    return base
  }
  if (chosenDivisionId === null) {
    return 'Pilih divisi untuk channel divisi.'
  }
  return { ...base, division_id: chosenDivisionId }
}
