import type { QueryClient } from '@tanstack/react-query'
import { describeError } from '@/api/errors'
import { sendMessage } from '@/api/endpoints'
import { conversationMessages, useChatStore } from '@/stores/chat'
import { lastMessageId, type PendingMessage } from './messages'
import { applyIncomingToList, fetchMissed, loadLatest, updateConversationCache } from './sync'

export async function deliverPending(pending: PendingMessage, selfId: string, client: QueryClient): Promise<void> {
  const store = useChatStore.getState()
  store.updatePending(pending.conversationId, pending.clientMsgId, { status: 'sending', error: null })
  try {
    const message = await sendMessage(pending.conversationId, {
      client_msg_id: pending.clientMsgId,
      body: pending.body,
      reply_to: pending.replyTo,
    })
    useChatStore.getState().receiveMessage(message, selfId)
    updateConversationCache(client, (list) => applyIncomingToList(list, message, selfId, true))
  } catch (error) {
    useChatStore.getState().updatePending(pending.conversationId, pending.clientMsgId, {
      status: 'failed',
      error: describeError(error),
    })
  }
}

export async function refreshConversation(conversationId: string, selfId: string): Promise<void> {
  const entry = conversationMessages(useChatStore.getState(), conversationId)
  if (!entry.loaded) {
    return
  }
  const after = lastMessageId(entry.messages)
  if (after === null) {
    await loadLatest(conversationId, selfId)
    return
  }
  const missed = await fetchMissed(conversationId, after)
  useChatStore.getState().receivePage(conversationId, missed, null, 'after', selfId)
}
