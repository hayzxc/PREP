import type { QueryClient } from '@tanstack/react-query'
import { mockEnabled } from '@/api/config'
import { queryKeys } from '@/api/queries'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { useUploadsStore } from '@/stores/uploads'

export function endSession(client: QueryClient): void {
  void client.cancelQueries()
  client.setQueryData(queryKeys.me, null)
}

export function discardSessionData(client: QueryClient): void {
  useChatStore.getState().reset()
  useNavStore.getState().reset()
  useUploadsStore.getState().reset()
  client.removeQueries({ predicate: (query) => query.queryKey[0] !== queryKeys.me[0] })
  if (import.meta.env.VITE_API_MOCK === 'true' && mockEnabled) {
    void import('@/api/mock/server').then((mock) => {
      mock.resetMockState()
    })
  }
}
