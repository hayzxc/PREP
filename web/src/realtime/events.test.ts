import { QueryClient } from '@tanstack/react-query'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { queryKeys } from '@/api/queries'
import type { Conversation } from '@/api/schemas'
import { useChatStore } from '@/stores/chat'
import { ids, makeMessage, makeMessageFile } from '@/test/fixtures'
import { handleServerEvent } from './events'

const known: Conversation = {
  id: ids.conversation,
  type: 'division',
  name: 'Keuangan',
  division_id: ids.division,
  is_default: true,
  member_ids: [ids.self, ids.other],
  last_read_message_id: null,
  last_message_id: 1,
  unread_count: 0,
  created_at: '2026-12-14T04:56:00Z',
}

function setup() {
  const client = new QueryClient()
  client.setQueryData(queryKeys.conversations, [known])
  const invalidate = vi.spyOn(client, 'invalidateQueries')
  const invalidated = () => invalidate.mock.calls.map(([filters]) => filters?.queryKey)
  return { client, invalidated }
}

beforeEach(() => {
  useChatStore.getState().reset()
})

describe('handleServerEvent', () => {
  it('conversation.updated memuat ulang daftar percakapan dan daftar channel admin', () => {
    const { client, invalidated } = setup()
    handleServerEvent({ type: 'conversation.updated', data: { conversation_id: ids.otherConversation } }, client, ids.self)
    expect(invalidated()).toEqual([queryKeys.conversations, queryKeys.adminChannels])
  })

  it('message.new untuk percakapan yang belum dikenal memuat ulang daftar percakapan', () => {
    const { client, invalidated } = setup()
    handleServerEvent({ type: 'message.new', data: makeMessage(5, { conversation_id: ids.otherConversation }) }, client, ids.self)
    expect(invalidated()).toContainEqual(queryKeys.conversations)
  })

  it('message.new untuk percakapan yang dikenal menambah jumlah belum dibaca tanpa memuat ulang', () => {
    const { client, invalidated } = setup()
    handleServerEvent({ type: 'message.new', data: makeMessage(5) }, client, ids.self)
    expect(invalidated()).not.toContainEqual(queryKeys.conversations)
    expect(client.getQueryData<Conversation[]>(queryKeys.conversations)?.[0]?.unread_count).toBe(1)
  })

  it('mention untuk diri sendiri memuat ulang notifikasi', () => {
    const { client, invalidated } = setup()
    handleServerEvent({ type: 'message.new', data: makeMessage(6, { body: `Tolong <@${ids.self}>` }) }, client, ids.self)
    expect(invalidated()).toContainEqual(queryKeys.notifications)
  })

  it('presence menyimpan status online', () => {
    const { client } = setup()
    handleServerEvent({ type: 'presence', data: { user_id: ids.other, online: true } }, client, ids.self)
    expect(useChatStore.getState().presence[ids.other]).toBe(true)
    useChatStore.getState().resetPresence()
    expect(useChatStore.getState().presence[ids.other]).toBeUndefined()
  })

  describe('file.revoked', () => {
    const file = makeMessageFile()
    const kept = makeMessageFile({ id: ids.task, original_name: 'foto.png' })
    const revoked = { type: 'file.revoked', data: { file_id: ids.file } } as const
    const loaded = () => useChatStore.getState().byConversation[ids.conversation]?.messages.map(({ files, revoked_files }) => ({ files, revoked_files }))

    it('mengganti file di pesan yang sudah dimuat dan hanya menghitungnya sekali', () => {
      const { client } = setup()
      useChatStore.getState().receivePage(ids.conversation, [makeMessage(1, { files: [file, kept], revoked_files: 1 })], null, 'latest', ids.self)
      handleServerEvent(revoked, client, ids.self)
      handleServerEvent(revoked, client, ids.self)
      expect(loaded()).toEqual([{ files: [kept], revoked_files: 2 }])
    })

    it('tidak mengubah pesan milik pemilik file', () => {
      const { client } = setup()
      useChatStore.getState().receivePage(ids.conversation, [makeMessage(1, { sender_id: ids.self, files: [file] })], null, 'latest', ids.self)
      handleServerEvent(revoked, client, ids.self)
      expect(loaded()).toEqual([{ files: [file], revoked_files: 0 }])
    })

    it('halaman atau pesan yang terlambat tiba tidak memunculkan file itu lagi', () => {
      const { client } = setup()
      handleServerEvent(revoked, client, ids.self)
      useChatStore.getState().receivePage(ids.conversation, [makeMessage(1, { files: [file] })], null, 'latest', ids.self)
      handleServerEvent({ type: 'message.new', data: makeMessage(2, { files: [file] }) }, client, ids.self)
      expect(loaded()).toEqual([
        { files: [], revoked_files: 1 },
        { files: [], revoked_files: 1 },
      ])
    })

    it('memuat ulang notifikasi dan data file', () => {
      const { client, invalidated } = setup()
      handleServerEvent(revoked, client, ids.self)
      expect(invalidated()).toEqual([queryKeys.notifications, queryKeys.file(ids.file)])
    })
  })

  it('task.assigned memuat ulang tugas dan notifikasi', () => {
    const { client, invalidated } = setup()
    handleServerEvent({ type: 'task.assigned', data: { task_id: ids.task } }, client, ids.self)
    expect(invalidated()).toEqual([queryKeys.tasks, queryKeys.notifications])
  })
})
