import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient, queryKeys } from '@/api/queries'
import type { Profile, User } from '@/api/schemas'
import { useToastStore } from '@/stores/toast'
import { ids, makeUploadResult } from '@/test/fixtures'
import { SilentResizeObserver } from '@/test/resizeObserver'
import { SendFileDialog } from './SendFileDialog'

const me: Profile = { id: ids.self, name: 'Sari', email: 'sari@kantor.test', role: 'staff', division_id: ids.division }
const users: User[] = [
  { id: ids.self, name: 'Sari', role: 'staff', division_id: ids.division, is_active: true },
  { id: ids.other, name: 'Budi', role: 'staff', division_id: ids.division, is_active: true },
  { id: ids.third, name: 'Citra', role: 'head', division_id: ids.division, is_active: true },
]

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', SilentResizeObserver)
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
  useToastStore.getState().clear()
})

it('FILE-07: Satu file bisa dikirim ke beberapa orang dari halaman Chat', async () => {
  const sent: ApiRequest[] = []
  setTransportForTest((req) => {
    sent.push(req)
    return Promise.resolve({ status: 201, body: makeUploadResult() })
  })
  const onClose = vi.fn()
  render(
    <QueryClientProvider client={createAppQueryClient()}>
      <SendFileDialog me={me} users={users} onClose={onClose} />
    </QueryClientProvider>,
  )
  expect(screen.queryByRole('checkbox', { name: /Sari/ })).toBeNull()

  await userEvent.click(screen.getByRole('button', { name: 'Kirim' }))
  expect(screen.getByRole('alert').textContent).toBe('Pilih minimal satu penerima.')
  expect(sent).toHaveLength(0)

  await userEvent.click(screen.getByRole('checkbox', { name: /Budi/ }))
  await userEvent.click(screen.getByRole('checkbox', { name: /Citra/ }))
  await userEvent.upload(screen.getByLabelText('File'), new File(['isi'], 'laporan.pdf'))
  await userEvent.click(screen.getByRole('button', { name: 'Kirim' }))
  await waitFor(() => {
    expect(onClose).toHaveBeenCalledTimes(1)
  })
  expect(sent[0]?.path).toBe('/files')
  expect(sent[0]?.form?.getAll('recipient_ids')).toEqual([ids.other, ids.third])
})

it('percobaan ulang dengan isi sama memakai client_msg_id yang sama, isi berubah memakai yang baru', async () => {
  const sent: ApiRequest[] = []
  setTransportForTest((req) => {
    sent.push(req)
    return Promise.reject(new Error('putus'))
  })
  render(
    <QueryClientProvider client={createAppQueryClient()}>
      <SendFileDialog me={me} users={users} onClose={vi.fn()} />
    </QueryClientProvider>,
  )
  const send = async () => {
    const count = sent.length
    await userEvent.click(await screen.findByRole('button', { name: 'Kirim' }))
    await screen.findByRole('button', { name: 'Kirim' })
    expect(sent).toHaveLength(count + 1)
    return sent.at(-1)?.form?.get('client_msg_id')
  }
  await userEvent.click(screen.getByRole('checkbox', { name: /Budi/ }))
  await userEvent.upload(screen.getByLabelText('File'), new File(['isi'], 'laporan.pdf'))
  const first = await send()
  expect(await send()).toBe(first)

  await userEvent.type(screen.getByLabelText('Pesan pendamping (opsional)'), 'baru')
  const withBody = await send()
  await userEvent.click(screen.getByRole('checkbox', { name: /Citra/ }))
  const withRecipient = await send()
  await userEvent.upload(screen.getByLabelText('File'), new File(['isi lain'], 'laporan.pdf'))
  const withFile = await send()
  expect(new Set([first, withBody, withRecipient, withFile]).size).toBe(4)
})

it.each([
  { outcome: 'berhasil', status: 201 },
  { outcome: 'gagal', status: 500 },
])('unggahan sesi lama yang $outcome tidak memberi toast ke pengguna berikutnya', async ({ status }) => {
  let settle: () => void = () => undefined
  setTransportForTest(
    () =>
      new Promise((resolve) => {
        settle = () => {
          resolve({ status, body: makeUploadResult() })
        }
      }),
  )
  const client = createAppQueryClient()
  client.setQueryData(queryKeys.me, me)
  const view = render(
    <QueryClientProvider client={client}>
      <SendFileDialog me={me} users={users} onClose={vi.fn()} />
    </QueryClientProvider>,
  )
  await userEvent.click(screen.getByRole('checkbox', { name: /Budi/ }))
  await userEvent.upload(screen.getByLabelText('File'), new File(['isi'], 'laporan.pdf'))
  await userEvent.click(screen.getByRole('button', { name: 'Kirim' }))
  expect(client.isMutating()).toBe(1)
  view.unmount()
  client.setQueryData(queryKeys.me, { ...me, id: ids.other })
  settle()
  await waitFor(() => {
    expect(client.isMutating()).toBe(0)
  })
  expect(useToastStore.getState().toasts).toEqual([])
})

it('dialog bisa ditutup saat mengunggah dan kegagalan tetap diberitahukan', async () => {
  let fail: (error: Error) => void = () => undefined
  setTransportForTest(
    () =>
      new Promise((_resolve, reject) => {
        fail = reject
      }),
  )
  const onClose = vi.fn()
  const view = render(
    <QueryClientProvider client={createAppQueryClient()}>
      <SendFileDialog me={me} users={users} onClose={onClose} />
    </QueryClientProvider>,
  )
  await userEvent.click(screen.getByRole('checkbox', { name: /Budi/ }))
  await userEvent.upload(screen.getByLabelText('File'), new File(['isi'], 'laporan.pdf'))
  await userEvent.click(screen.getByRole('button', { name: 'Kirim' }))
  expect(await screen.findByText(/Dialog boleh ditutup/)).toBeTruthy()
  expect(screen.getByRole('checkbox', { name: /Citra/ }).matches(':disabled')).toBe(true)
  await userEvent.keyboard('{Escape}')
  expect(onClose).toHaveBeenCalledTimes(1)
  view.unmount()
  fail(new Error('putus'))
  await waitFor(() => {
    expect(useToastStore.getState().toasts.some((toast) => toast.tone === 'error')).toBe(true)
  })
  expect(onClose).toHaveBeenCalledTimes(1)
})
