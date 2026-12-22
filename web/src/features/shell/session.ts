import type { QueryClient } from '@tanstack/react-query'
import { queryKeys } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { useToastStore } from '@/stores/toast'

export type SessionCheck = () => boolean

export function trackSession(client: QueryClient): SessionCheck {
  const currentUserId = () => client.getQueryData<Profile | null>(queryKeys.me)?.id
  const startedBy = currentUserId()
  return () => currentUserId() === startedBy
}

export function endSession(client: QueryClient): void {
  void client.cancelQueries()
  client.setQueryData(queryKeys.me, null)
}

export function discardSessionData(client: QueryClient): void {
  useChatStore.getState().reset()
  useNavStore.getState().reset()
  useToastStore.getState().clear()
  client.removeQueries({ predicate: (query) => query.queryKey[0] !== queryKeys.me[0] })
}
