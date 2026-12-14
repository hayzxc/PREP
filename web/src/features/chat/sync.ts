import type { QueryClient } from '@tanstack/react-query'
import { listMessages, MESSAGE_PAGE_SIZE, type MessageQuery } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import type { Conversation, Message, MessagePage } from '@/api/schemas'
import { conversationMessages, useChatStore } from '@/stores/chat'
import { lastMessageId } from './messages'

export type PageFetcher = (conversationId: string, query: MessageQuery) => Promise<MessagePage>

const MAX_CATCH_UP_PAGES = 40

export async function fetchMissed(
  conversationId: string,
  afterId: number,
  fetchPage: PageFetcher = listMessages,
): Promise<Message[]> {
  const collected: Message[] = []
  let cursor = afterId
  for (let page = 0; page < MAX_CATCH_UP_PAGES; page += 1) {
    const result = await fetchPage(conversationId, { after: cursor, limit: MESSAGE_PAGE_SIZE })
    collected.push(...result.items)
    const highest = result.items.reduce((max, message) => Math.max(max, message.id), cursor)
    if (result.items.length < MESSAGE_PAGE_SIZE || highest === cursor) {
      break
    }
    cursor = highest
  }
  return collected
}

export async function loadLatest(conversationId: string, selfId: string, fetchPage: PageFetcher = listMessages) {
  const page = await fetchPage(conversationId, { limit: MESSAGE_PAGE_SIZE })
  useChatStore.getState().receivePage(conversationId, page.items, page.next_before ?? null, 'latest', selfId)
}

export async function loadOlder(conversationId: string, selfId: string, fetchPage: PageFetcher = listMessages) {
  const current = conversationMessages(useChatStore.getState(), conversationId)
  if (current.nextBefore === null) {
    return
  }
  const page = await fetchPage(conversationId, { before: current.nextBefore, limit: MESSAGE_PAGE_SIZE })
  useChatStore.getState().receivePage(conversationId, page.items, page.next_before ?? null, 'older', selfId)
}

export async function catchUpLoaded(selfId: string, fetchPage: PageFetcher = listMessages): Promise<void> {
  const { byConversation } = useChatStore.getState()
  const jobs = Object.entries(byConversation).map(async ([conversationId, entry]) => {
    if (!entry?.loaded) {
      return
    }
    const after = lastMessageId(entry.messages)
    if (after === null) {
      await loadLatest(conversationId, selfId, fetchPage)
      return
    }
    const missed = await fetchMissed(conversationId, after, fetchPage)
    useChatStore.getState().receivePage(conversationId, missed, null, 'after', selfId)
  })
  await Promise.allSettled(jobs)
}

export function applyIncomingToList(
  conversations: Conversation[],
  message: Message,
  selfId: string,
  viewing: boolean,
): Conversation[] | null {
  const index = conversations.findIndex((conversation) => conversation.id === message.conversation_id)
  const target = conversations[index]
  if (!target) {
    return null
  }
  if (target.last_message_id !== null && target.last_message_id >= message.id) {
    return conversations
  }
  const fromOther = message.sender_id !== selfId
  const updated: Conversation = {
    ...target,
    last_message_id: message.id,
    unread_count: fromOther && !viewing ? target.unread_count + 1 : target.unread_count,
  }
  return [updated, ...conversations.filter((conversation) => conversation.id !== target.id)]
}

export function applyReadToList(conversations: Conversation[], conversationId: string, lastRead: number): Conversation[] {
  return conversations.map((conversation) =>
    conversation.id === conversationId
      ? {
          ...conversation,
          last_read_message_id: Math.max(conversation.last_read_message_id ?? 0, lastRead),
          unread_count: 0,
        }
      : conversation,
  )
}

export function updateConversationCache(
  client: QueryClient,
  update: (conversations: Conversation[]) => Conversation[] | null,
): boolean {
  const current = client.getQueryData<Conversation[]>(queryKeys.conversations)
  if (!current) {
    return false
  }
  const next = update(current)
  if (next === null) {
    return false
  }
  client.setQueryData(queryKeys.conversations, next)
  return true
}
