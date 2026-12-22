import type { QueryClient } from '@tanstack/react-query'
import { hrisQueryKeys, queryKeys } from '@/api/queries'
import type { Conversation, ServerEvent, User } from '@/api/schemas'
import { bodyToPlainText, mentionsUser } from '@/features/chat/mention'
import { applyIncomingToList, updateConversationCache } from '@/features/chat/sync'
import { showBrowserNotification } from '@/features/notifications/browser'
import { approvalActions, statusLabels } from '@/lib/format'
import { useChatStore } from '@/stores/chat'

export const TYPING_TTL_MS = 6000

function userName(client: QueryClient, userId: string): string {
  const users = client.getQueryData<User[]>(queryKeys.users)
  return users?.find((user) => user.id === userId)?.name ?? 'Seseorang'
}

function invalidate(client: QueryClient, queryKey: readonly unknown[]): void {
  void client.invalidateQueries({ queryKey })
}

export function handleServerEvent(event: ServerEvent, client: QueryClient, selfId: string): void {
  const chat = useChatStore.getState()
  switch (event.type) {
    case 'message.new': {
      const message = event.data
      chat.receiveMessage(message, selfId)
      const viewing = chat.activeConversationId === message.conversation_id && document.visibilityState === 'visible'
      const known = updateConversationCache(client, (list) => applyIncomingToList(list, message, selfId, viewing))
      if (!known) {
        invalidate(client, queryKeys.conversations)
      }
      if (message.sender_id === selfId) {
        return
      }
      const mentioned = mentionsUser(message.body, selfId)
      if (mentioned) {
        invalidate(client, queryKeys.notifications)
      }
      const conversation = client
        .getQueryData<Conversation[]>(queryKeys.conversations)
        ?.find((item) => item.id === message.conversation_id)
      if (mentioned || conversation?.type === 'dm') {
        const sender = userName(client, message.sender_id)
        const text = bodyToPlainText(message.body, (id) => userName(client, id))
        const title = mentioned ? `${sender} menyebut Anda` : `Pesan dari ${sender}`
        showBrowserNotification(title, text.slice(0, 140), `message-${String(message.id)}`)
      }
      return
    }
    case 'message.read':
      if (event.data.user_id === selfId) {
        invalidate(client, queryKeys.conversations)
      }
      return
    case 'typing':
      if (event.data.user_id !== selfId) {
        chat.setTyping(event.data.conversation_id, event.data.user_id, Date.now() + TYPING_TTL_MS)
      }
      return
    case 'presence':
      chat.setPresence(event.data.user_id, event.data.online)
      return
    case 'conversation.updated':
      invalidate(client, queryKeys.conversations)
      invalidate(client, queryKeys.adminChannels)
      return
    case 'file.received':
      invalidate(client, queryKeys.notifications)
      showBrowserNotification(
        'File baru',
        `${userName(client, event.data.sender_id)} mengirim ${event.data.original_name}`,
        `file-${event.data.file_id}`,
      )
      return
    case 'file.revoked':
      chat.loseFile(event.data.file_id, selfId)
      invalidate(client, queryKeys.notifications)
      invalidate(client, queryKeys.file(event.data.file_id))
      return
    case 'task.assigned':
      invalidate(client, queryKeys.tasks)
      invalidate(client, queryKeys.notifications)
      showBrowserNotification('Tugas baru', 'Anda mendapat tugas baru.', `task-${event.data.task_id}`)
      return
    case 'task.updated':
      invalidate(client, queryKeys.tasks)
      invalidate(client, queryKeys.notifications)
      showBrowserNotification(
        'Status tugas berubah',
        `${userName(client, event.data.user_id)}: ${statusLabels[event.data.status]}`,
        `task-${event.data.task_id}-${event.data.user_id}`,
      )
      return
    case 'approval.requested':
      invalidate(client, queryKeys.approvals)
      invalidate(client, hrisQueryKeys.allLeaves)
      invalidate(client, queryKeys.notifications)
      showBrowserNotification(
        'Pengajuan baru',
        `${userName(client, event.data.requester_id)} meminta persetujuan Anda.`,
        `approval-${event.data.approval_id}`,
      )
      return
    case 'approval.updated': {
      invalidate(client, queryKeys.approvals)
      invalidate(client, hrisQueryKeys.allLeaves)
      invalidate(client, hrisQueryKeys.summary)
      const { actor_id: actorId, approval_id: approvalId, requester_id: requesterId, status } = event.data
      if (status === 'pending' || actorId === selfId || (requesterId !== selfId && status !== 'cancelled')) {
        return
      }
      invalidate(client, queryKeys.notifications)
      showBrowserNotification('Pengajuan diperbarui', `${userName(client, actorId)} ${approvalActions[status]}.`, `approval-${approvalId}`)
      return
    }
  }
}
