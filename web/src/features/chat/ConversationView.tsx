import { useQueryClient } from '@tanstack/react-query'
import { FolderIcon, UsersIcon } from 'lucide-react'
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { describeError } from '@/api/errors'
import { markConversationRead, uploadFile, type UploadTarget } from '@/api/endpoints'
import type { Conversation, Message, Profile, User } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { createClientMsgIds } from '@/features/files/clientMsgId'
import { trackSession } from '@/features/shell/session'
import { sendTyping } from '@/realtime/useRealtime'
import { conversationMessages, useChatStore } from '@/stores/chat'
import { toastError } from '@/stores/toast'
import { ConversationFilesPanel } from './ConversationFilesPanel'
import { Composer, type ReplyTarget } from './Composer'
import { MembersDialog } from './MembersDialog'
import { bodyToPlainText } from './mention'
import { MessageItem, PendingItem } from './MessageItem'
import { lastMessageId, type PendingMessage } from './messages'
import { conversationTitle, dmPartner } from './permissions'
import { deliverPending, refreshConversation } from './send'
import { applyReadToList, loadLatest, loadOlder, updateConversationCache } from './sync'

interface ConversationViewProps {
  conversation: Conversation
  me: Profile
  byId: Map<string, User>
  nameOf: (userId: string) => string
}

function typeLabel(conversation: Conversation): string {
  switch (conversation.type) {
    case 'dm':
      return 'Pesan langsung'
    case 'division':
      return conversation.is_default ? 'Channel divisi (otomatis)' : 'Channel divisi'
    case 'cross':
      return 'Channel antar divisi'
  }
}

function usePageVisible(): boolean {
  const [visible, setVisible] = useState(() => document.visibilityState === 'visible')
  useEffect(() => {
    const update = () => {
      setVisible(document.visibilityState === 'visible')
    }
    document.addEventListener('visibilitychange', update)
    return () => {
      document.removeEventListener('visibilitychange', update)
    }
  }, [])
  return visible
}

export function ConversationView({ conversation, me, byId, nameOf }: ConversationViewProps) {
  const client = useQueryClient()
  const conversationId = conversation.id
  const entry = useChatStore((state) => conversationMessages(state, conversationId))
  const typing = useChatStore((state) => state.typing[conversationId])
  const addPending = useChatStore((state) => state.addPending)
  const dropPending = useChatStore((state) => state.dropPending)
  const [loadError, setLoadError] = useState<unknown>(null)
  const [loadingOlder, setLoadingOlder] = useState(false)
  const [replyTo, setReplyTo] = useState<ReplyTarget | null>(null)
  const [uploading, setUploading] = useState<string | null>(null)
  const [membersOpen, setMembersOpen] = useState(false)
  const [filesOpen, setFilesOpen] = useState(false)
  const [clientMsgIds] = useState(createClientMsgIds)
  const visible = usePageVisible()
  const scrollRef = useRef<HTMLDivElement>(null)
  const stickToBottom = useRef(true)
  const olderAnchor = useRef<number | null>(null)
  const markedRef = useRef<number>(0)

  const messageById = useMemo(() => new Map(entry.messages.map((message) => [message.id, message])), [entry.messages])
  const members = useMemo(
    () => conversation.member_ids.flatMap((id) => {
      const user = byId.get(id)
      return user && id !== me.id ? [user] : []
    }),
    [conversation.member_ids, byId, me.id],
  )

  useEffect(() => {
    setReplyTo(null)
    setLoadError(null)
    stickToBottom.current = true
    markedRef.current = 0
    if (!conversationMessages(useChatStore.getState(), conversationId).loaded) {
      loadLatest(conversationId, me.id).catch((error: unknown) => {
        setLoadError(error)
      })
    }
  }, [conversationId, me.id])

  const latestId = lastMessageId(entry.messages)
  const lastRead = conversation.last_read_message_id ?? 0
  useEffect(() => {
    if (!entry.loaded || !visible || latestId === null || latestId <= lastRead || latestId <= markedRef.current) {
      return
    }
    markedRef.current = latestId
    markConversationRead(conversationId, latestId)
      .then(() => {
        updateConversationCache(client, (list) => applyReadToList(list, conversationId, latestId))
      })
      .catch(() => {
        markedRef.current = 0
      })
  }, [client, conversationId, entry.loaded, lastRead, latestId, visible])

  useLayoutEffect(() => {
    const element = scrollRef.current
    if (!element) {
      return
    }
    if (olderAnchor.current !== null) {
      element.scrollTop = element.scrollHeight - olderAnchor.current
      olderAnchor.current = null
      return
    }
    if (stickToBottom.current) {
      element.scrollTop = element.scrollHeight
    }
  }, [entry.messages, entry.pending])

  function older() {
    const element = scrollRef.current
    olderAnchor.current = element ? element.scrollHeight - element.scrollTop : null
    setLoadingOlder(true)
    loadOlder(conversationId, me.id)
      .catch((error: unknown) => {
        olderAnchor.current = null
        toastError(describeError(error))
      })
      .finally(() => {
        setLoadingOlder(false)
      })
  }

  function send(body: string) {
    const pending: PendingMessage = {
      clientMsgId: crypto.randomUUID(),
      conversationId,
      body,
      replyTo: replyTo?.id ?? null,
      createdAt: new Date().toISOString(),
      status: 'sending',
      error: null,
    }
    stickToBottom.current = true
    addPending(pending)
    setReplyTo(null)
    void deliverPending(pending, me.id, client)
  }

  const partner = dmPartner(conversation, me.id)

  function attach(file: File, body: string) {
    let target: UploadTarget
    if (conversation.type === 'dm') {
      if (partner === null) {
        toastError('Penerima tidak ditemukan.')
        return
      }
      target = { kind: 'users', userIds: [partner] }
    } else {
      target = { kind: 'conversation', conversationId }
    }
    setUploading(file.name)
    stickToBottom.current = true
    const sameSession = trackSession(client)
    uploadFile({ target, file, body, clientMsgId: clientMsgIds.idFor({ target, file, body }) })
      .then(async () => {
        if (sameSession()) {
          await refreshConversation(conversationId, me.id)
        }
        clientMsgIds.clear()
      })
      .catch((error: unknown) => {
        if (sameSession()) {
          toastError(describeError(error))
        }
      })
      .finally(() => {
        setUploading(null)
      })
  }

  function reply(message: Message) {
    setReplyTo({
      id: message.id,
      senderName: message.sender_id === me.id ? 'Anda' : nameOf(message.sender_id),
      preview: bodyToPlainText(message.body, nameOf).slice(0, 120) || 'Lampiran',
    })
  }

  function showMessage(messageId: number) {
    const row = scrollRef.current?.querySelector(`[data-message-id="${String(messageId)}"]`)
    row?.scrollIntoView({ block: 'center' })
    row?.animate([{ backgroundColor: 'var(--color-sky-100)' }, { backgroundColor: 'transparent' }], 1500)
  }

  const typingNames = Object.entries(typing ?? {})
    .filter(([, until]) => until > Date.now())
    .map(([userId]) => nameOf(userId))

  return (
    <div className="flex h-full min-w-0 flex-1">
      <section className="flex h-full min-w-0 flex-1 flex-col">
        <header className="flex items-center gap-3 border-b px-4 py-2.5">
          <div className="min-w-0 flex-1">
            <h2 className="truncate font-semibold">{conversationTitle(conversation, me.id, nameOf)}</h2>
            <p className="text-xs text-muted-foreground">{typeLabel(conversation)}</p>
          </div>
          {conversation.type !== 'dm' ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setMembersOpen(true)
              }}
            >
              <UsersIcon />
              {conversation.member_ids.length} anggota
            </Button>
          ) : null}
          <Button
            variant="outline"
            size="sm"
            aria-expanded={filesOpen}
            onClick={() => {
              setFilesOpen((open) => !open)
            }}
          >
            <FolderIcon />
            File
          </Button>
        </header>
        <div
          ref={scrollRef}
          className="flex-1 overflow-y-auto px-2 py-3"
          onScroll={(event) => {
            const element = event.currentTarget
            stickToBottom.current = element.scrollHeight - element.scrollTop - element.clientHeight < 80
          }}
        >
          {entry.loaded && entry.nextBefore !== null ? (
            <div className="mb-2 flex justify-center">
              <Button size="sm" variant="outline" disabled={loadingOlder} onClick={older}>
                {loadingOlder ? 'Memuat...' : 'Muat pesan sebelumnya'}
              </Button>
            </div>
          ) : null}
          {loadError !== null ? (
            <div className="p-4 text-sm">
              <p className="text-destructive">{describeError(loadError)}</p>
              <Button
                className="mt-2"
                size="sm"
                variant="outline"
                onClick={() => {
                  setLoadError(null)
                  loadLatest(conversationId, me.id).catch((error: unknown) => {
                    setLoadError(error)
                  })
                }}
              >
                Coba lagi
              </Button>
            </div>
          ) : null}
          {!entry.loaded && loadError === null ? <p className="p-4 text-sm text-muted-foreground">Memuat pesan...</p> : null}
          {entry.loaded && entry.messages.length === 0 && entry.pending.length === 0 ? (
            <p className="p-4 text-sm text-muted-foreground">Belum ada pesan. Mulai percakapan.</p>
          ) : null}
          {entry.loaded
            ? entry.messages.map((message, index) => (
                <MessageItem
                  key={message.id}
                  message={message}
                  continued={entry.messages[index - 1]?.sender_id === message.sender_id}
                  replied={message.reply_to === null ? null : (messageById.get(message.reply_to) ?? null)}
                  selfId={me.id}
                  avatarId={byId.get(message.sender_id)?.avatar_id}
                  nameOf={nameOf}
                  onReply={reply}
                />
              ))
            : null}
          {entry.pending.map((pending) => (
            <PendingItem
              key={pending.clientMsgId}
              pending={pending}
              selfId={me.id}
              nameOf={nameOf}
              onRetry={(item) => void deliverPending(item, me.id, client)}
              onDiscard={(item) => {
                dropPending(item.conversationId, item.clientMsgId)
              }}
            />
          ))}
        </div>
        <div className="h-5 px-4 text-xs text-muted-foreground" aria-live="polite">
          {typingNames.length > 0 ? `${typingNames.join(', ')} sedang mengetik...` : ''}
        </div>
        <Composer
          members={members}
          replyTo={replyTo}
          onCancelReply={() => {
            setReplyTo(null)
          }}
          onSend={send}
          onAttach={attach}
          onTyping={() => {
            sendTyping(conversationId)
          }}
          uploading={uploading}
        />
        {membersOpen ? (
          <MembersDialog
            conversation={conversation}
            me={me}
            byId={byId}
            onClose={() => {
              setMembersOpen(false)
            }}
          />
        ) : null}
      </section>
      {filesOpen ? (
        <ConversationFilesPanel
          messages={entry.messages}
          selfId={me.id}
          nameOf={nameOf}
          loaded={entry.loaded}
          loadFailed={loadError !== null}
          hasOlder={entry.nextBefore !== null}
          loadingOlder={loadingOlder}
          onLoadOlder={older}
          onShowMessage={showMessage}
          onClose={() => {
            setFilesOpen(false)
          }}
        />
      ) : null}
    </div>
  )
}
