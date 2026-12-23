import { useApprovalList, useConversations } from '@/api/queries'
import type { Role } from '@/api/schemas'
import { canOpen, type View } from './nav'

export interface NavCount {
  text: string
  unit: string
}

export type NavCounts = Partial<Record<View, NavCount>>

export function useNavCounts(role: Role): NavCounts {
  const conversations = useConversations()
  const inbox = useApprovalList('inbox', canOpen(role, 'approvals'))
  const unread = (conversations.data ?? []).reduce((total, item) => total + item.unread_count, 0)
  const waiting = inbox.data?.pages.flatMap((page) => page.items).length ?? 0

  const counts: NavCounts = {}
  if (unread > 0) {
    counts.chat = { text: unread > 99 ? '99+' : String(unread), unit: 'belum dibaca' }
  }
  if (waiting > 0) {
    counts.approvals = { text: inbox.hasNextPage ? `${String(waiting)}+` : String(waiting), unit: 'menunggu' }
  }
  return counts
}
