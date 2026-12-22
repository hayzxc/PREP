import { create } from 'zustand'
import type { Message } from '@/api/schemas'
import { hideLostFiles, mergeMessages, settlePending, type PendingMessage } from '@/features/chat/messages'
import type { ConnectionStatus } from '@/realtime/connection'

export interface ConversationMessages {
  messages: Message[]
  pending: PendingMessage[]
  nextBefore: number | null
  loaded: boolean
}

export type PageMode = 'latest' | 'older' | 'after'

interface ChatState {
  byConversation: Record<string, ConversationMessages | undefined>
  typing: Record<string, Record<string, number> | undefined>
  presence: Record<string, boolean | undefined>
  revokedFiles: Record<string, boolean | undefined>
  lostFiles: Record<string, boolean | undefined>
  connection: ConnectionStatus
  activeConversationId: string | null
  setActiveConversation: (id: string | null) => void
  receivePage: (conversationId: string, items: Message[], nextBefore: number | null, mode: PageMode, selfId: string) => void
  receiveMessage: (message: Message, selfId: string) => void
  markFileRevoked: (fileId: string) => void
  loseFile: (fileId: string, selfId: string) => void
  addPending: (pending: PendingMessage) => void
  updatePending: (conversationId: string, clientMsgId: string, patch: Partial<PendingMessage>) => void
  dropPending: (conversationId: string, clientMsgId: string) => void
  setTyping: (conversationId: string, userId: string, until: number) => void
  pruneTyping: (now: number) => void
  setPresence: (userId: string, online: boolean) => void
  resetPresence: () => void
  setConnection: (status: ConnectionStatus) => void
  reset: () => void
}

const emptyConversation: ConversationMessages = { messages: [], pending: [], nextBefore: null, loaded: false }

export function conversationMessages(state: Pick<ChatState, 'byConversation'>, id: string): ConversationMessages {
  return state.byConversation[id] ?? emptyConversation
}

const initial = {
  byConversation: {},
  typing: {},
  presence: {},
  revokedFiles: {},
  lostFiles: {},
  connection: 'stopped' as const,
  activeConversationId: null,
}

export const useChatStore = create<ChatState>()((set) => ({
  ...initial,
  setActiveConversation: (id) => {
    set({ activeConversationId: id })
  },
  receivePage: (conversationId, items, nextBefore, mode, selfId) => {
    set((state) => {
      const current = conversationMessages(state, conversationId)
      const messages = mergeMessages(current.messages, hideLostFiles(items, state.lostFiles, selfId))
      return {
        byConversation: {
          ...state.byConversation,
          [conversationId]: {
            messages,
            pending: settlePending(current.pending, messages, selfId),
            nextBefore: mode === 'after' ? current.nextBefore : nextBefore,
            loaded: current.loaded || mode === 'latest',
          },
        },
      }
    })
  },
  receiveMessage: (message, selfId) => {
    set((state) => {
      const current = conversationMessages(state, message.conversation_id)
      const messages = mergeMessages(current.messages, hideLostFiles([message], state.lostFiles, selfId))
      const typing = state.typing[message.conversation_id]
      const restTyping = typing ? Object.fromEntries(Object.entries(typing).filter(([userId]) => userId !== message.sender_id)) : undefined
      return {
        byConversation: {
          ...state.byConversation,
          [message.conversation_id]: {
            ...current,
            messages,
            pending: settlePending(current.pending, [message], selfId),
          },
        },
        typing: { ...state.typing, [message.conversation_id]: restTyping },
      }
    })
  },
  markFileRevoked: (fileId) => {
    set((state) => ({ revokedFiles: { ...state.revokedFiles, [fileId]: true } }))
  },
  loseFile: (fileId, selfId) => {
    set((state) => {
      const lostFiles = { ...state.lostFiles, [fileId]: true }
      const byConversation: ChatState['byConversation'] = {}
      for (const [conversationId, entry] of Object.entries(state.byConversation)) {
        byConversation[conversationId] = entry?.messages.some((message) => message.files.some((file) => file.id === fileId))
          ? { ...entry, messages: hideLostFiles(entry.messages, lostFiles, selfId) }
          : entry
      }
      return { lostFiles, byConversation }
    })
  },
  addPending: (pending) => {
    set((state) => {
      const current = conversationMessages(state, pending.conversationId)
      const others = current.pending.filter((item) => item.clientMsgId !== pending.clientMsgId)
      return {
        byConversation: {
          ...state.byConversation,
          [pending.conversationId]: { ...current, pending: [...others, pending] },
        },
      }
    })
  },
  updatePending: (conversationId, clientMsgId, patch) => {
    set((state) => {
      const current = conversationMessages(state, conversationId)
      return {
        byConversation: {
          ...state.byConversation,
          [conversationId]: {
            ...current,
            pending: current.pending.map((item) => (item.clientMsgId === clientMsgId ? { ...item, ...patch } : item)),
          },
        },
      }
    })
  },
  dropPending: (conversationId, clientMsgId) => {
    set((state) => {
      const current = conversationMessages(state, conversationId)
      return {
        byConversation: {
          ...state.byConversation,
          [conversationId]: {
            ...current,
            pending: current.pending.filter((item) => item.clientMsgId !== clientMsgId),
          },
        },
      }
    })
  },
  setTyping: (conversationId, userId, until) => {
    set((state) => ({
      typing: { ...state.typing, [conversationId]: { ...state.typing[conversationId], [userId]: until } },
    }))
  },
  pruneTyping: (now) => {
    set((state) => {
      let changed = false
      const typing: ChatState['typing'] = {}
      for (const [conversationId, users] of Object.entries(state.typing)) {
        if (!users) {
          continue
        }
        const alive = Object.entries(users).filter(([, until]) => until > now)
        if (alive.length !== Object.keys(users).length) {
          changed = true
        }
        typing[conversationId] = Object.fromEntries(alive)
      }
      return changed ? { typing } : {}
    })
  },
  setPresence: (userId, online) => {
    set((state) => ({ presence: { ...state.presence, [userId]: online } }))
  },
  resetPresence: () => {
    set({ presence: {} })
  },
  setConnection: (status) => {
    set({ connection: status })
  },
  reset: () => {
    set(initial)
  },
}))
