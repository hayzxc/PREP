import { FileUpIcon, MessageSquarePlusIcon, PlusIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useConversations, useUserDirectory } from '@/api/queries'
import type { Conversation, Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { CountBadge } from '@/components/CountBadge'
import { EmptyState } from '@/components/EmptyState'
import { Button } from '@/components/ui/button'
import { SendFileDialog } from '@/features/files/SendFileDialog'
import { useNarrowScreen } from '@/lib/useNarrowScreen'
import { cn } from '@/lib/utils'
import { useChatStore } from '@/stores/chat'
import { toastInfo } from '@/stores/toast'
import { ConversationIcon } from './ConversationIcon'
import { ConversationView } from './ConversationView'
import { NewChannelDialog, NewDirectMessageDialog } from './NewConversationDialogs'
import { channelTypesFor, conversationTitle } from './permissions'

type OpenDialog = 'dm' | 'channel' | 'file' | null

export function ChatPage({ me }: { me: Profile }) {
  const conversations = useConversations()
  const { users, byId, nameOf } = useUserDirectory()
  const activeId = useChatStore((state) => state.activeConversationId)
  const setActive = useChatStore((state) => state.setActiveConversation)
  const narrow = useNarrowScreen()
  const pruneTyping = useChatStore((state) => state.pruneTyping)
  const [dialog, setDialog] = useState<OpenDialog>(null)

  useEffect(() => {
    const timer = window.setInterval(() => {
      pruneTyping(Date.now())
    }, 2000)
    return () => {
      window.clearInterval(timer)
    }
  }, [pruneTyping])

  const list = conversations.data ?? []
  const activeMissing = conversations.isSuccess && activeId !== null && !list.some((conversation) => conversation.id === activeId)
  useEffect(() => {
    if (activeMissing) {
      setActive(null)
    }
  }, [activeMissing, setActive])

  const active = list.find((conversation) => conversation.id === activeId) ?? null
  const channels = list.filter((conversation) => conversation.type !== 'dm')
  const directs = list.filter((conversation) => conversation.type === 'dm')

  function created(conversation: Conversation) {
    setDialog(null)
    if (conversation.member_ids.includes(me.id)) {
      setActive(conversation.id)
    } else {
      toastInfo('Channel dibuat. Anda bukan anggota channel ini.')
    }
  }

  function renderItem(conversation: Conversation) {
    const selected = conversation.id === activeId
    const unread = conversation.unread_count > 0
    return (
      <li key={conversation.id}>
        <button
          type="button"
          aria-current={selected ? 'true' : undefined}
          className={cn(
            'flex min-h-12 w-full items-center gap-3 rounded-lg px-2 py-1 text-left text-sm hover:bg-secondary pointer-coarse:min-h-14',
            unread && 'font-semibold',
            selected && 'bg-accent font-medium text-accent-foreground hover:bg-accent forced-colors:outline-2',
          )}
          onClick={() => {
            setActive(conversation.id)
          }}
        >
          <ConversationIcon conversation={conversation} selfId={me.id} byId={byId} nameOf={nameOf} />
          <span className="min-w-0 flex-1 truncate">{conversationTitle(conversation, me.id, nameOf)}</span>
          {unread ? (
            <CountBadge aria-label={`${String(conversation.unread_count)} pesan belum dibaca`}>
              {conversation.unread_count > 99 ? '99+' : conversation.unread_count}
            </CountBadge>
          ) : null}
        </button>
      </li>
    )
  }

  const listPanel = (
    <section
      aria-label="Daftar percakapan"
      className="flex min-h-0 w-full shrink-0 flex-col overflow-hidden rounded-2xl bg-card shadow-card md:w-64 lg:w-76"
    >
      <div className="flex min-h-15 items-center gap-1.5 border-b py-2 pr-3 pl-4">
        <h1 className="flex-1 text-base font-semibold">Chat</h1>
        <Button
          size="icon"
          variant="ghost"
          aria-label="Kirim file ke beberapa orang"
          title="Kirim file ke beberapa orang"
          onClick={() => {
            setDialog('file')
          }}
        >
          <FileUpIcon />
        </Button>
        {channelTypesFor(me.role).length > 0 ? (
          <Button
            size="icon"
            variant="ghost"
            aria-label="Buat channel"
            title="Buat channel"
            onClick={() => {
              setDialog('channel')
            }}
          >
            <PlusIcon />
          </Button>
        ) : null}
        <Button
          size="icon"
          aria-label="Pesan baru"
          title="Pesan baru"
          onClick={() => {
            setDialog('dm')
          }}
        >
          <MessageSquarePlusIcon />
        </Button>
      </div>
      <div className="flex-1 overflow-y-auto p-2">
        {conversations.isError ? <ErrorNotice error={conversations.error} onRetry={() => void conversations.refetch()} /> : null}
        {conversations.isPending ? <p className="p-2 text-sm text-muted-foreground">Memuat percakapan...</p> : null}
        <h2 className="px-2 pt-1.5 pb-1 text-xs font-semibold text-muted-foreground">Channel</h2>
        <ul className="mb-3 space-y-0.5">
          {conversations.isSuccess && channels.length === 0 ? (
            <li className="px-2 text-sm text-muted-foreground">Belum ada channel.</li>
          ) : null}
          {channels.map(renderItem)}
        </ul>
        <h2 className="px-2 pb-1 text-xs font-semibold text-muted-foreground">Pesan langsung</h2>
        <ul className="space-y-0.5">
          {conversations.isSuccess && directs.length === 0 ? (
            <li className="px-2 text-sm text-muted-foreground">Belum ada pesan langsung.</li>
          ) : null}
          {directs.map(renderItem)}
        </ul>
      </div>
    </section>
  )

  return (
    <div className="flex h-full min-h-0 gap-3 px-2 pb-2 md:pr-3 md:pb-3 md:pl-1">
      {narrow && active ? null : listPanel}
      {active ? (
        <ConversationView
          key={active.id}
          conversation={active}
          me={me}
          byId={byId}
          nameOf={nameOf}
          onBack={
            narrow
              ? () => {
                  setActive(null)
                }
              : undefined
          }
        />
      ) : narrow ? null : (
        <section className="min-w-0 flex-1 rounded-2xl bg-card shadow-card">
          <EmptyState title="Pilih percakapan">
            <p>Buka percakapan di daftar, atau mulai yang baru.</p>
            <Button
              variant="outline"
              className="mt-2"
              onClick={() => {
                setDialog('dm')
              }}
            >
              Tulis pesan baru
            </Button>
          </EmptyState>
        </section>
      )}
      {dialog === 'dm' ? (
        <NewDirectMessageDialog
          me={me}
          users={users}
          onClose={() => {
            setDialog(null)
          }}
          onCreated={created}
        />
      ) : null}
      {dialog === 'channel' ? (
        <NewChannelDialog
          me={me}
          users={users}
          onClose={() => {
            setDialog(null)
          }}
          onCreated={created}
        />
      ) : null}
      {dialog === 'file' ? (
        <SendFileDialog
          me={me}
          users={users}
          onClose={() => {
            setDialog(null)
          }}
        />
      ) : null}
    </div>
  )
}
