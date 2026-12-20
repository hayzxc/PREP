import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient } from '@/api/queries'
import type { Profile, User } from '@/api/schemas'
import { useToastStore } from '@/stores/toast'
import { ids } from '@/test/fixtures'
import { SendFileDialog } from './SendFileDialog'

class SilentResizeObserver {
  observed = 0
  observe(): void {
    this.observed += 1
  }
  unobserve(): void {
    this.observed -= 1
  }
  disconnect(): void {
    this.observed = 0
  }
}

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
})

it('FILE-07: Satu file bisa dikirim ke beberapa orang dari halaman Chat', async () => {
  const sent: ApiRequest[] = []
  setTransportForTest((req) => {
    sent.push(req)
    return Promise.resolve({
      status: 201,
      body: {
        file: {
          id: ids.file,
          owner_id: ids.self,
          original_name: 'laporan.pdf',
          size_bytes: 3,
          mime_type: 'application/pdf',
          created_at: '2026-12-14T04:00:00Z',
          revoked_at: null,
        },
        message_ids: [1, 2],
      },
    })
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
