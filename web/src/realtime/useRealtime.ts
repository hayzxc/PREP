import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { mockEnabled } from '@/api/config'
import { queryKeys } from '@/api/queries'
import { catchUpLoaded } from '@/features/chat/sync'
import { useChatStore } from '@/stores/chat'
import { RealtimeConnection, websocketUrl, type SocketLike } from './connection'
import { handleServerEvent } from './events'

let current: RealtimeConnection | null = null

export function sendTyping(conversationId: string): boolean {
  return current?.send({ type: 'typing', data: { conversation_id: conversationId } }) ?? false
}

async function socketFactory(): Promise<() => SocketLike> {
  if (import.meta.env.VITE_API_MOCK === 'true' && mockEnabled) {
    const { MockSocket } = await import('@/api/mock/server')
    return () => new MockSocket()
  }
  return () => new WebSocket(websocketUrl(window.location))
}

export function useRealtime(selfId: string): void {
  const client = useQueryClient()

  useEffect(() => {
    let cancelled = false
    let connection: RealtimeConnection | null = null
    const chat = useChatStore.getState()

    void socketFactory().then((createSocket) => {
      if (cancelled) {
        return
      }
      connection = new RealtimeConnection({
        createSocket,
        onEvent: (event) => {
          handleServerEvent(event, client, selfId)
        },
        onOpen: (reconnected) => {
          void catchUpLoaded(selfId)
          if (reconnected) {
            void client.invalidateQueries({ queryKey: queryKeys.conversations })
            void client.invalidateQueries({ queryKey: queryKeys.tasks })
            void client.invalidateQueries({ queryKey: queryKeys.notifications })
          }
        },
        onStatus: (status) => {
          chat.setConnection(status)
        },
        onDisconnect: () => {
          void client.invalidateQueries({ queryKey: queryKeys.me })
        },
      })
      current = connection
      connection.start()
    })

    return () => {
      cancelled = true
      connection?.stop()
      if (current === connection) {
        current = null
      }
    }
  }, [client, selfId])
}
