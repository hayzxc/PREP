import type { QueryClient } from '@tanstack/react-query'
import { queryKeys } from '@/api/queries'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'

export function endSession(client: QueryClient): void {
  void client.cancelQueries()
  client.setQueryData(queryKeys.me, null)
}

export function discardSessionData(client: QueryClient): void {
  useChatStore.getState().reset()
  useNavStore.getState().reset()
  client.removeQueries({ predicate: (query) => query.queryKey[0] !== queryKeys.me[0] })
}
