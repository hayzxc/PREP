import type { Message, MessageFile } from '@/api/schemas'
import { bodyToPlainText } from './mention'

export const REVOKED_FILE_TEXT = 'File ini telah dicabut'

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

export function hideLostFiles(
  messages: readonly Message[],
  lostFiles: Readonly<Record<string, boolean | undefined>>,
  selfId: string,
): Message[] {
  return messages.map((message) => {
    if (message.sender_id === selfId) {
      return message
    }
    const files = message.files.filter((file) => lostFiles[file.id] !== true)
    const lost = message.files.length - files.length
    return lost === 0 ? message : { ...message, files, revoked_files: message.revoked_files + lost }
  })
}

export function revokedFileCount(message: Message): number {
  const empty = message.body === '' && message.files.length === 0
  return empty ? Math.max(1, message.revoked_files) : message.revoked_files
}

export function messagePreview(message: Message, nameOf: (userId: string) => string): string {
  if (message.body === '') {
    return message.files.length > 0 ? 'Lampiran' : REVOKED_FILE_TEXT
  }
  return bodyToPlainText(message.body, nameOf).slice(0, 120)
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
