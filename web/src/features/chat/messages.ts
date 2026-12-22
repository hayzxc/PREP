import type { Message, MessageFile } from '@/api/schemas'

export interface PendingMessage {
  clientMsgId: string
  conversationId: string
  body: string
  replyTo: number | null
  createdAt: string
  status: 'sending' | 'failed'
  error: string | null
}

export function mergeMessages(existing: readonly Message[], incoming: readonly Message[]): Message[] {
  if (incoming.length === 0) {
    return [...existing]
  }
  const byId = new Map<number, Message>()
  for (const message of existing) {
    byId.set(message.id, message)
  }
  for (const message of incoming) {
    byId.set(message.id, message)
  }
  return [...byId.values()].sort((a, b) => a.id - b.id)
}

export function settlePending(
  pending: readonly PendingMessage[],
  messages: readonly Message[],
  selfId: string,
): PendingMessage[] {
  const delivered = new Set<string>()
  for (const message of messages) {
    if (message.sender_id === selfId) {
      delivered.add(`${message.conversation_id}:${message.client_msg_id}`)
    }
  }
  return pending.filter((item) => !delivered.has(`${item.conversationId}:${item.clientMsgId}`))
}

export interface SharedFile {
  file: MessageFile
  message: Message
}

export function sharedFiles(messages: readonly Message[]): SharedFile[] {
  return messages.flatMap((message) => message.files.map((file) => ({ file, message }))).reverse()
}

export function lastMessageId(messages: readonly Message[]): number | null {
  const last = messages.at(-1)
  return last ? last.id : null
}
