import { FileUpIcon, HashIcon, MessageSquarePlusIcon, PlusIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useConversations, useUserDirectory } from '@/api/queries'
import type { Conversation, Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { UserAvatar } from '@/components/UserAvatar'
import { Button } from '@/components/ui/button'
import { SendFileDialog } from '@/features/files/SendFileDialog'
import { useChatStore } from '@/stores/chat'
import { toastInfo } from '@/stores/toast'
import { ConversationView } from './ConversationView'
import { NewChannelDialog, NewDirectMessageDialog } from './NewConversationDialogs'
import { channelTypesFor, conversationTitle, dmPartner } from './permissions'

type OpenDialog = 'dm' | 'channel' | 'file' | null

export function ChatPage({ me }: { me: Profile }) {
  const conversations = useConversations()
  const { users, byId, nameOf } = useUserDirectory()
  const activeId = useChatStore((state) => state.activeConversationId)
  const setActive = useChatStore((state) => state.setActiveConversation)
  const presence = useChatStore((state) => state.presence)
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
    const partner = dmPartner(conversation, me.id)
    const selected = conversation.id === activeId
    return (
      <li key={conversation.id}>
        <button
          type="button"
          className={`flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm ${selected ? 'bg-accent font-medium text-accent-foreground' : 'hover:bg-secondary'}`}
          onClick={() => {
            setActive(conversation.id)
          }}
        >
          {partner !== null ? (
            <span className="relative shrink-0">
              <UserAvatar
                userId={partner}
                name={nameOf(partner)}
                avatarId={byId.get(partner)?.avatar_id}
                className="size-7 text-[0.625rem]"
              />
              <span
                className={`absolute right-0 bottom-0 size-2 rounded-full ring-2 ring-card ${presence[partner] === true ? 'bg-online' : 'bg-muted-foreground/60'}`}
                role="img"
                aria-label={presence[partner] === true ? 'Online' : 'Offline'}
              />
            </span>
          ) : (
            <HashIcon className="size-3.5 shrink-0 text-muted-foreground" />
          )}
          <span className="min-w-0 flex-1 truncate">{conversationTitle(conversation, me.id, nameOf)}</span>
          {conversation.unread_count > 0 ? (
            <Badge aria-label={`${String(conversation.unread_count)} pesan belum dibaca`}>
              {conversation.unread_count > 99 ? '99+' : conversation.unread_count}
            </Badge>
          ) : null}
        </button>
      </li>
    )
  }

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-72 shrink-0 flex-col border-r bg-card">
        <div className="flex items-center gap-1 border-b p-2">
          <Button
            size="sm"
            variant="outline"
            className="flex-1"
            onClick={() => {
              setDialog('dm')
            }}
          >
            <MessageSquarePlusIcon />
            Pesan baru
          </Button>
          {channelTypesFor(me.role).length > 0 ? (
            <Button
              size="sm"
              variant="outline"
              className="flex-1"
              onClick={() => {
                setDialog('channel')
              }}
            >
              <PlusIcon />
              Channel
            </Button>
          ) : null}
          <Button
            size="icon-sm"
            variant="outline"
            aria-label="Kirim file ke beberapa orang"
            title="Kirim file ke beberapa orang"
            onClick={() => {
              setDialog('file')
            }}
          >
            <FileUpIcon />
          </Button>
        </div>
        <div className="flex-1 overflow-y-auto p-2">
          {conversations.isError ? <ErrorNotice error={conversations.error} onRetry={() => void conversations.refetch()} /> : null}
          {conversations.isPending ? <p className="p-2 text-sm text-muted-foreground">Memuat percakapan...</p> : null}
          <h3 className="px-2 pt-1 pb-1 text-xs font-semibold text-muted-foreground uppercase">Channel</h3>
          <ul className="mb-3 space-y-0.5">
            {channels.length === 0 ? <li className="px-2 text-xs text-muted-foreground">Belum ada channel.</li> : null}
            {channels.map(renderItem)}
          </ul>
          <h3 className="px-2 pb-1 text-xs font-semibold text-muted-foreground uppercase">Pesan langsung</h3>
          <ul className="space-y-0.5">
            {directs.length === 0 ? <li className="px-2 text-xs text-muted-foreground">Belum ada pesan langsung.</li> : null}
            {directs.map(renderItem)}
          </ul>
        </div>
      </aside>
      {active ? (
        <ConversationView key={active.id} conversation={active} me={me} byId={byId} nameOf={nameOf} />
      ) : (
        <div className="flex flex-1 items-center justify-center text-sm text-muted-foreground">
          Pilih percakapan di sebelah kiri.
        </div>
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
