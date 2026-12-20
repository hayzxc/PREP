import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { ApiError } from '@/api/client'
import { fetchMe } from '@/api/endpoints'
import { hrisQueryKeys, queryKeys } from '@/api/queries'
import { catchUpLoaded } from '@/features/chat/sync'
import { useChatStore } from '@/stores/chat'
import { RealtimeConnection, websocketUrl } from './connection'
import { handleServerEvent } from './events'

let current: RealtimeConnection | null = null

export function sendTyping(conversationId: string): boolean {
  return current?.send({ type: 'typing', data: { conversation_id: conversationId } }) ?? false
}

export function stopRealtime(): void {
  current?.stop()
}

export function resumeRealtime(): void {
  current?.start()
}

export async function sessionStillValid(): Promise<boolean> {
  try {
    await fetchMe()
    return true
  } catch (error) {
    return !(error instanceof ApiError && error.status === 401)
  }
}

export function useRealtime(selfId: string): void {
  const client = useQueryClient()

  useEffect(() => {
    const chat = useChatStore.getState()
    const connection = new RealtimeConnection({
      createSocket: () => new WebSocket(websocketUrl(window.location)),
      onEvent: (event) => {
        handleServerEvent(event, client, selfId)
      },
      onOpen: (reconnected) => {
        chat.resetPresence()
        void catchUpLoaded(selfId)
        if (reconnected) {
          void client.invalidateQueries({ queryKey: queryKeys.conversations })
          void client.invalidateQueries({ queryKey: queryKeys.tasks })
          void client.invalidateQueries({ queryKey: queryKeys.approvals })
          void client.invalidateQueries({ queryKey: hrisQueryKeys.allLeaves })
          void client.invalidateQueries({ queryKey: hrisQueryKeys.summary })
          void client.invalidateQueries({ queryKey: queryKeys.notifications })
        }
      },
      onStatus: (status) => {
        chat.setConnection(status)
      },
      checkSession: sessionStillValid,
    })
    current = connection
    const timer = window.setTimeout(() => {
      connection.start()
    }, 0)

    return () => {
      window.clearTimeout(timer)
      connection.stop()
      if (current === connection) {
        current = null
      }
    }
  }, [client, selfId])
}
