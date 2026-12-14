import { QueryClient } from '@tanstack/react-query'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { MESSAGE_PAGE_SIZE, type MessageQuery } from '@/api/endpoints'
import type { Message, MessagePage } from '@/api/schemas'
import { conversationMessages, useChatStore } from '@/stores/chat'
import { ids, makeMessage } from '@/test/fixtures'
import { deliverPending } from './send'
import { applyIncomingToList, catchUpLoaded, fetchMissed } from './sync'

function pageOf(items: Message[]): MessagePage {
  return { items, next_before: null }
}

function storedIds(conversationId = ids.conversation): number[] {
  return conversationMessages(useChatStore.getState(), conversationId).messages.map((message) => message.id)
}

beforeEach(() => {
  useChatStore.getState().reset()
})

afterEach(() => {
  setTransportForTest(null)
})

describe('fetchMissed', () => {
  it('mengambil halaman after berulang sampai habis', async () => {
    const all = Array.from({ length: MESSAGE_PAGE_SIZE + 5 }, (_, index) => makeMessage(index + 11))
    const calls: MessageQuery[] = []
    const fetchPage = (_: string, query: MessageQuery) => {
      calls.push(query)
      const after = query.after ?? 0
      return Promise.resolve(pageOf(all.filter((message) => message.id > after).slice(0, MESSAGE_PAGE_SIZE)))
    }
    const missed = await fetchMissed(ids.conversation, 10, fetchPage)
    expect(missed).toHaveLength(MESSAGE_PAGE_SIZE + 5)
    expect(calls.map((query) => query.after)).toEqual([10, 10 + MESSAGE_PAGE_SIZE])
  })
})

describe('CHAT-02: setelah koneksi putus lalu tersambung, tidak ada pesan hilang atau ganda', () => {
  it('mengambil after=<id terakhir> dan menggabungkan tanpa duplikat meski event datang bersamaan', async () => {
    const store = useChatStore.getState()
    store.receivePage(ids.conversation, [makeMessage(1), makeMessage(2), makeMessage(3)], null, 'latest', ids.self)
    const afterValues: (number | undefined)[] = []
    let release: (page: MessagePage) => void = () => undefined
    const fetchPage = vi.fn((_: string, query: MessageQuery) => {
      afterValues.push(query.after)
      return new Promise<MessagePage>((resolve) => {
        release = resolve
      })
    })

    const done = catchUpLoaded(ids.self, fetchPage)
    store.receiveMessage(makeMessage(5), ids.self)
    release(pageOf([makeMessage(4), makeMessage(5)]))
    await done

    expect(afterValues).toEqual([3])
    expect(storedIds()).toEqual([1, 2, 3, 4, 5])
  })

  it('percakapan yang belum pernah dibuka tidak diambil ulang', async () => {
    const fetchPage = vi.fn(() => Promise.resolve(pageOf([])))
    useChatStore.getState().receiveMessage(makeMessage(7, { conversation_id: ids.otherConversation }), ids.self)
    await catchUpLoaded(ids.self, fetchPage)
    expect(fetchPage).not.toHaveBeenCalled()
  })
})

describe('CHAT-03: kirim ulang dengan client_msg_id sama tidak membuat duplikat', () => {
  it('pesan yang dikirim dua kali tersimpan sekali', async () => {
    const clientMsgId = crypto.randomUUID()
    const serverMessage = makeMessage(42, { sender_id: ids.self, client_msg_id: clientMsgId, body: 'halo' })
    const bodies: unknown[] = []
    setTransportForTest((req) => {
      bodies.push(req.json)
      return Promise.resolve({ status: bodies.length === 1 ? 201 : 200, body: serverMessage })
    })
    const store = useChatStore.getState()
    store.receivePage(ids.conversation, [], null, 'latest', ids.self)
    const pending = {
      clientMsgId,
      conversationId: ids.conversation,
      body: 'halo',
      replyTo: null,
      createdAt: '2026-12-14T04:56:00Z',
      status: 'sending' as const,
      error: null,
    }
    store.addPending(pending)
    const client = new QueryClient()
    await deliverPending(pending, ids.self, client)
    await deliverPending(pending, ids.self, client)
    store.receiveMessage(serverMessage, ids.self)

    expect(bodies).toEqual([
      { client_msg_id: clientMsgId, body: 'halo', reply_to: null },
      { client_msg_id: clientMsgId, body: 'halo', reply_to: null },
    ])
    expect(storedIds()).toEqual([42])
    expect(conversationMessages(useChatStore.getState(), ids.conversation).pending).toEqual([])
  })

  it('kegagalan kirim menandai pesan gagal dan bisa dikirim ulang dengan id yang sama', async () => {
    const clientMsgId = crypto.randomUUID()
    setTransportForTest(() => Promise.reject(new Error('offline')))
    const store = useChatStore.getState()
    const pending = {
      clientMsgId,
      conversationId: ids.conversation,
      body: 'halo',
      replyTo: null,
      createdAt: '2026-12-14T04:56:00Z',
      status: 'sending' as const,
      error: null,
    }
    store.addPending(pending)
    await deliverPending(pending, ids.self, new QueryClient())
    const [failed] = conversationMessages(useChatStore.getState(), ids.conversation).pending
    expect(failed?.status).toBe('failed')
    expect(failed?.clientMsgId).toBe(clientMsgId)
    expect(failed?.error).toBe('Tidak dapat terhubung ke server.')
  })
})

describe('applyIncomingToList', () => {
  const conversation = {
    id: ids.conversation,
    type: 'dm' as const,
    name: null,
    division_id: null,
    is_default: false,
    member_ids: [ids.self, ids.other],
    last_read_message_id: 1,
    last_message_id: 1,
    unread_count: 0,
    created_at: '2026-12-14T04:56:00Z',
  }

  it('menambah jumlah belum dibaca untuk pesan orang lain saat tidak sedang dibuka', () => {
    const next = applyIncomingToList([conversation], makeMessage(2), ids.self, false)
    expect(next?.[0]?.unread_count).toBe(1)
  })

  it('tidak menghitung pesan yang sama dua kali', () => {
    const once = applyIncomingToList([conversation], makeMessage(2), ids.self, false) ?? []
    const twice = applyIncomingToList(once, makeMessage(2), ids.self, false)
    expect(twice?.[0]?.unread_count).toBe(1)
  })

  it('pesan sendiri tidak menambah jumlah belum dibaca', () => {
    const next = applyIncomingToList([conversation], makeMessage(2, { sender_id: ids.self }), ids.self, false)
    expect(next?.[0]?.unread_count).toBe(0)
  })

  it('mengembalikan null untuk percakapan yang belum dikenal', () => {
    expect(applyIncomingToList([conversation], makeMessage(2, { conversation_id: ids.otherConversation }), ids.self, false)).toBeNull()
  })
})
