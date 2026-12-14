import { describe, expect, it } from 'vitest'
import { ids, makeMessage } from '@/test/fixtures'
import { mergeMessages, settlePending, type PendingMessage } from './messages'

function pending(clientMsgId: string): PendingMessage {
  return {
    clientMsgId,
    conversationId: ids.conversation,
    body: 'halo',
    replyTo: null,
    createdAt: '2026-12-14T04:56:00Z',
    status: 'sending',
    error: null,
  }
}

describe('mergeMessages', () => {
  it('membuang duplikat berdasarkan id dan mengurutkan naik', () => {
    const merged = mergeMessages([makeMessage(3), makeMessage(1)], [makeMessage(2), makeMessage(3), makeMessage(4)])
    expect(merged.map((message) => message.id)).toEqual([1, 2, 3, 4])
  })

  it('versi terbaru dari server menggantikan salinan lama', () => {
    const merged = mergeMessages([makeMessage(1, { body: 'lama' })], [makeMessage(1, { body: 'baru' })])
    expect(merged).toHaveLength(1)
    expect(merged[0]?.body).toBe('baru')
  })
})

describe('settlePending', () => {
  it('menghapus pesan tertunda yang sudah tiba dari server dengan client_msg_id sama', () => {
    const clientMsgId = crypto.randomUUID()
    const rest = settlePending([pending(clientMsgId), pending('lain')], [makeMessage(10, { sender_id: ids.self, client_msg_id: clientMsgId })], ids.self)
    expect(rest.map((item) => item.clientMsgId)).toEqual(['lain'])
  })

  it('tidak menghapus pesan tertunda bila client_msg_id sama tetapi pengirimnya orang lain', () => {
    const clientMsgId = crypto.randomUUID()
    const rest = settlePending([pending(clientMsgId)], [makeMessage(10, { sender_id: ids.other, client_msg_id: clientMsgId })], ids.self)
    expect(rest).toHaveLength(1)
  })
})
