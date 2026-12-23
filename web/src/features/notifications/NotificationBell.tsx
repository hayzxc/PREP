import { useMutation, useQueryClient } from '@tanstack/react-query'
import { BellIcon } from 'lucide-react'
import { useState } from 'react'
import { markNotificationsRead } from '@/api/endpoints'
import { queryKeys, useConversations, useNotifications, useUserDirectory } from '@/api/queries'
import type { AppNotification, Conversation } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { approvalActions, formatDateTime, statusLabels } from '@/lib/format'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { browserNotificationPermission, requestBrowserNotifications } from './browser'

export function notificationText(
  notification: AppNotification,
  nameOf: (userId: string) => string,
  conversationName: (conversationId: string) => string,
): string {
  switch (notification.type) {
    case 'mention':
      return `${nameOf(notification.payload.sender_id)} menyebut Anda di ${conversationName(notification.payload.conversation_id)}`
    case 'file.received':
      return 'revoked' in notification.payload
        ? `${nameOf(notification.payload.sender_id)} mengirim file. File ini telah dicabut.`
        : `${nameOf(notification.payload.sender_id)} mengirim file ${notification.payload.original_name}`
    case 'task.assigned':
      return 'Anda mendapat tugas baru'
    case 'task.updated':
      return `Status tugas ${nameOf(notification.payload.user_id)} menjadi ${statusLabels[notification.payload.status]}`
    case 'approval.requested':
      return `${nameOf(notification.payload.requester_id)} meminta persetujuan Anda`
    case 'approval.updated':
      return `${nameOf(notification.payload.actor_id)} ${approvalActions[notification.payload.status]}`
  }
}

function conversationNamer(conversations: Conversation[] | undefined) {
  return (conversationId: string) => {
    const conversation = conversations?.find((item) => item.id === conversationId)
    if (!conversation) {
      return 'percakapan'
    }
    if (conversation.type === 'dm') {
      return 'pesan langsung'
    }
    return conversation.name ?? 'channel'
  }
}

export function NotificationBell() {
  const client = useQueryClient()
  const notifications = useNotifications()
  const conversations = useConversations()
  const { nameOf } = useUserDirectory()
  const setView = useNavStore((state) => state.setView)
  const openTask = useNavStore((state) => state.openTask)
  const openApproval = useNavStore((state) => state.openApproval)
  const openFile = useNavStore((state) => state.openFile)
  const setActiveConversation = useChatStore((state) => state.setActiveConversation)
  const [open, setOpen] = useState(false)
  const [permission, setPermission] = useState(browserNotificationPermission)

  const items = notifications.data?.pages.flatMap((page) => page.items) ?? []
  const unread = items.filter((item) => item.read_at === null)
  const conversationName = conversationNamer(conversations.data)

  const markRead = useMutation({
    mutationFn: (ids: string[]) => markNotificationsRead(ids),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: queryKeys.notifications })
    },
  })

  function follow(notification: AppNotification) {
    if (notification.read_at === null) {
      markRead.mutate([notification.id])
    }
    if (notification.type === 'file.received') {
      if ('revoked' in notification.payload) {
        return
      }
      setOpen(false)
      openFile(notification.payload.file_id)
      return
    }
    setOpen(false)
    switch (notification.type) {
      case 'mention':
        setView('chat')
        setActiveConversation(notification.payload.conversation_id)
        return
      case 'task.assigned':
      case 'task.updated':
        openTask(notification.payload.task_id)
        return
      case 'approval.requested':
      case 'approval.updated':
        openApproval(notification.payload.approval_id)
        return
    }
  }

  return (
    <>
      <Button
        variant="ghost"
        size="icon"
        className="relative"
        aria-label={`Notifikasi, ${String(unread.length)} belum dibaca`}
        onClick={() => {
          setOpen(true)
        }}
      >
        <BellIcon />
        {unread.length > 0 ? (
          <span className="absolute top-0.5 right-0 min-w-4 rounded-full bg-alert px-1 text-[0.6875rem] leading-4 font-semibold text-alert-foreground">
            {unread.length > 9 ? '9+' : unread.length}
          </span>
        ) : null}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Notifikasi</DialogTitle>
            <DialogDescription>
              {permission === 'default' ? (
                <button
                  type="button"
                  className="underline"
                  onClick={() => {
                    void requestBrowserNotifications().then(setPermission)
                  }}
                >
                  Aktifkan notifikasi browser
                </button>
              ) : permission === 'denied' ? (
                'Notifikasi browser diblokir. Ubah izin di pengaturan browser.'
              ) : permission === 'granted' ? (
                'Notifikasi browser aktif selama aplikasi terbuka.'
              ) : (
                'Browser ini tidak mendukung notifikasi.'
              )}
            </DialogDescription>
          </DialogHeader>
          {unread.length > 0 ? (
            <Button
              size="sm"
              variant="outline"
              className="self-start"
              disabled={markRead.isPending}
              onClick={() => {
                markRead.mutate(unread.map((item) => item.id))
              }}
            >
              Tandai semua dibaca
            </Button>
          ) : null}
          {notifications.isError && items.length === 0 ? <ErrorNotice error={notifications.error} /> : null}
          <ul className="max-h-96 divide-y overflow-y-auto rounded-lg border">
            {items.length === 0 && !notifications.isPending ? (
              <li className="p-3 text-sm text-muted-foreground">Belum ada notifikasi.</li>
            ) : null}
            {items.map((item) => (
              <li key={item.id}>
                <button
                  type="button"
                  className={`w-full px-3 py-2 text-left text-sm hover:bg-secondary ${item.read_at === null ? 'font-medium' : 'text-muted-foreground'}`}
                  onClick={() => {
                    follow(item)
                  }}
                >
                  <span className="block">{notificationText(item, nameOf, conversationName)}</span>
                  <span className="text-xs font-normal text-muted-foreground">{formatDateTime(item.created_at)}</span>
                </button>
              </li>
            ))}
          </ul>
          {notifications.hasNextPage ? (
            <Button
              size="sm"
              variant="outline"
              disabled={notifications.isFetchingNextPage}
              onClick={() => void notifications.fetchNextPage()}
            >
              Muat lebih lama
            </Button>
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  )
}
