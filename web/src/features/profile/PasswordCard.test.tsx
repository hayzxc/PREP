import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest, type ApiRequest, type ApiResponse } from '@/api/client'
import { createAppQueryClient, queryKeys } from '@/api/queries'
import { useToastStore } from '@/stores/toast'
import { makeProfile } from '@/test/app'
import { ids } from '@/test/fixtures'
import { PasswordCard } from './PasswordCard'

afterEach(() => {
  setTransportForTest(null)
  useToastStore.getState().clear()
})

function renderCard(respond: () => Promise<ApiResponse>) {
  const requests: ApiRequest[] = []
  setTransportForTest((req) => {
    requests.push(req)
    return respond()
  })
  const me = makeProfile('staff')
  const client = createAppQueryClient()
  client.setQueryData(queryKeys.me, me)
  const view = render(
    <QueryClientProvider client={client}>
      <PasswordCard me={me} />
    </QueryClientProvider>,
  )
  return { requests, client, view }
}

const changed = () => Promise.resolve({ status: 204, body: undefined })

const fields = () => ({
  current: screen.getByLabelText<HTMLInputElement>('Password saat ini'),
  next: screen.getByLabelText<HTMLInputElement>('Password baru'),
  repeat: screen.getByLabelText<HTMLInputElement>('Ulangi password baru'),
})

async function fill(current: string, next: string, repeat: string) {
  await userEvent.type(fields().current, current)
  await userEvent.type(fields().next, next)
  await userEvent.type(fields().repeat, repeat)
  await userEvent.click(screen.getByRole('button', { name: 'Ganti password' }))
}

describe('ganti password', () => {
  it('PROF-05: password dikirim lalu isian dikosongkan', async () => {
    const { requests } = renderCard(changed)
    await fill('kata-sandi-lama', 'kata-sandi-baru', 'kata-sandi-baru')
    await waitFor(() => {
      expect(useToastStore.getState().toasts).toHaveLength(1)
    })
    expect(useToastStore.getState().toasts[0]?.text).toBe('Password diganti. Perangkat lain sudah dikeluarkan.')
    expect(requests).toHaveLength(1)
    expect(requests[0]).toMatchObject({
      method: 'POST',
      path: '/me/password',
      json: { current_password: 'kata-sandi-lama', new_password: 'kata-sandi-baru' },
    })
    expect(Object.values(fields()).map((input) => input.value)).toEqual(['', '', ''])
  })

  it('ulangan yang berbeda ditolak sebelum dikirim', async () => {
    const { requests } = renderCard(changed)
    await fill('kata-sandi-lama', 'kata-sandi-baru', 'kata-sandi-bary')
    expect(screen.getByRole('alert').textContent).toBe('Ulangan password baru tidak sama.')
    expect(document.activeElement).toBe(fields().repeat)
    expect(fields().repeat.getAttribute('aria-invalid')).toBe('true')
    expect(requests).toEqual([])
    await userEvent.type(fields().repeat, 'x')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('PROF-06: password saat ini yang salah ditampilkan tanpa menghapus isian', async () => {
    renderCard(() => Promise.resolve({ status: 400, body: { error: { code: 'validation_error', message: 'Password saat ini salah.' } } }))
    await fill('salah', 'kata-sandi-baru', 'kata-sandi-baru')
    expect((await screen.findByRole('alert')).textContent).toBe('Password saat ini salah.')
    expect(fields().next.value).toBe('kata-sandi-baru')
    expect(useToastStore.getState().toasts).toEqual([])
    await userEvent.type(fields().current, 'x')
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('jawaban untuk sesi lama tidak memberi tahu pengguna berikutnya', async () => {
    const answers: ((response: ApiResponse) => void)[] = []
    const { client, view } = renderCard(
      () =>
        new Promise((resolve) => {
          answers.push(resolve)
        }),
    )
    await fill('kata-sandi-lama', 'kata-sandi-baru', 'kata-sandi-baru')
    await waitFor(() => {
      expect(answers).toHaveLength(1)
    })
    view.unmount()
    client.setQueryData(queryKeys.me, makeProfile('staff', { id: ids.other, name: 'Budi' }))
    answers[0]?.({ status: 204, body: undefined })
    await waitFor(() => {
      expect(client.isMutating()).toBe(0)
    })
    expect(useToastStore.getState().toasts).toEqual([])
  })
})
