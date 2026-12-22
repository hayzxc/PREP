import { QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { createAppQueryClient } from '@/api/queries'
import { handleServerEvent } from '@/realtime/events'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { people } from '@/test/app'
import { ids, makeUploadResult } from '@/test/fixtures'
import { FileDialog } from './FileDialog'

afterEach(() => {
  setTransportForTest(null)
  useChatStore.getState().reset()
  useNavStore.getState().reset()
})

it('dialog info file yang terbuka tidak lagi menampilkan nama file setelah aksesnya dicabut', async () => {
  let revoked = false
  setTransportForTest((req) => {
    if (req.path === '/users') {
      return Promise.resolve({ status: 200, body: { items: people } })
    }
    return Promise.resolve(
      revoked
        ? { status: 404, body: { error: { code: 'not_found', message: 'File tidak ditemukan' } } }
        : { status: 200, body: { ...makeUploadResult().file, owner_id: ids.other } },
    )
  })
  const client = createAppQueryClient()
  useNavStore.getState().openFile(ids.file)
  render(
    <QueryClientProvider client={client}>
      <FileDialog selfId={ids.self} />
    </QueryClientProvider>,
  )
  expect(await screen.findByText('laporan.pdf')).toBeTruthy()
  revoked = true
  act(() => {
    handleServerEvent({ type: 'file.revoked', data: { file_id: ids.file } }, client, ids.self)
  })
  expect(await screen.findByText('File tidak ditemukan')).toBeTruthy()
  expect(screen.queryByText('laporan.pdf')).toBeNull()
})
