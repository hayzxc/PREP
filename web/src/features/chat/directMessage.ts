import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createDirectMessage } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import type { Conversation } from '@/api/schemas'

export function upsertConversation(list: Conversation[] | undefined, conversation: Conversation): Conversation[] {
  return [conversation, ...(list ?? []).filter((item) => item.id !== conversation.id)]
}

export function useOpenDirectMessage(onOpened: (conversation: Conversation) => void, onError?: (error: Error) => void) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: createDirectMessage,
    onSuccess: (conversation) => {
      client.setQueryData<Conversation[]>(queryKeys.conversations, (list) => upsertConversation(list, conversation))
      onOpened(conversation)
    },
    onError: (error) => {
      onError?.(error)
    },
  })
}
