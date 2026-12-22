import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest, type ApiRequest, type ApiResponse } from '@/api/client'
import { createAppQueryClient, queryKeys } from '@/api/queries'
import type { Conversation } from '@/api/schemas'
import { useChatStore } from '@/stores/chat'
import { useToastStore } from '@/stores/toast'
import { makeProfile } from '@/test/app'
import { ids, makeUploadResult } from '@/test/fixtures'
import { SilentResizeObserver } from '@/test/resizeObserver'
import { ConversationView } from './ConversationView'

const me = makeProfile('staff')
const conversation: Conversation = {
  id: ids.conversation,
  type: 'dm',
  name: null,
  division_id: null,
  is_default: false,
  member_ids: [ids.self, ids.other],
  last_read_message_id: null,
  last_message_id: null,
  unread_count: 0,
  created_at: '2026-12-14T04:00:00Z',
}

let uploads: ApiRequest[]
let answerUpload: () => Promise<ApiResponse>
let answerMessages: () => Promise<ApiResponse>

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', SilentResizeObserver)
  uploads = []
  answerMessages = () => Promise.resolve({ status: 200, body: { items: [], next_before: null } })
  setTransportForTest((req) => {
    if (req.path === '/files') {
      uploads.push(req)
      return answerUpload()
    }
    return answerMessages()
  })
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
  useChatStore.getState().reset()
  useToastStore.getState().clear()
})

function show() {
  const client = createAppQueryClient()
  client.setQueryData(queryKeys.me, me)
  const view = render(
    <QueryClientProvider client={client}>
      <ConversationView conversation={conversation} me={me} byId={new Map()} nameOf={() => 'Budi'} />
    </QueryClientProvider>,
  )
  const attach = async (file: File) => {
    const input = view.container.querySelector<HTMLInputElement>('input[type="file"]')
    if (input === null) {
      throw new Error('input file tidak ditemukan')
    }
    await userEvent.upload(input, file)
  }
  return { client, attach }
}

function attachReady() {
  return waitFor(() => {
    expect(screen.getByRole('button', { name: 'Lampirkan file' }).matches(':disabled')).toBe(false)
  })
}

const sentIds = () => uploads.map((req) => req.form?.get('client_msg_id'))

describe('lampiran di percakapan', () => {
  it('percobaan ulang file yang sama memakai client_msg_id yang sama sampai berhasil', async () => {
    const { attach } = show()
    const file = new File(['isi'], 'laporan.pdf')
    answerUpload = () => Promise.reject(new Error('putus'))
    await attach(file)
    await attachReady()
    answerUpload = () => Promise.resolve({ status: 201, body: makeUploadResult() })
    await attach(file)
    await attachReady()
    await attach(file)
    await attachReady()
    const [first, second, third] = sentIds()
    expect(uploads).toHaveLength(3)
    expect(second).toBe(first)
    expect(third).not.toBe(first)
  })

  it('kegagalan unggah milik sesi lama tidak tampil di sesi berikutnya', async () => {
    const { client, attach } = show()
    let fail: (error: Error) => void = () => undefined
    answerUpload = () =>
      new Promise((_resolve, reject) => {
        fail = reject
      })
    await attach(new File(['isi'], 'laporan.pdf'))
    client.setQueryData(queryKeys.me, makeProfile('staff', { id: ids.other }))
    fail(new Error('putus'))
    await attachReady()
    expect(useToastStore.getState().toasts).toEqual([])
  })

  it('kiriman baru memakai client_msg_id baru walau pemuatan pesan gagal setelah unggah berhasil', async () => {
    const { attach } = show()
    const file = new File(['isi'], 'laporan.pdf')
    answerUpload = () => Promise.resolve({ status: 201, body: makeUploadResult() })
    answerMessages = () => Promise.reject(new Error('putus'))
    await attach(file)
    await attachReady()
    await attach(file)
    await attachReady()
    const [first, second] = sentIds()
    expect(uploads).toHaveLength(2)
    expect(second).not.toBe(first)
  })
})
