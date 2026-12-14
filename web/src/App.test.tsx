import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient } from '@/api/queries'
import { ErrorNotice } from '@/components/ErrorNotice'
import { useSessionStore } from '@/stores/session'
import { ids } from '@/test/fixtures'
import { App } from './App'

class SilentSocket {
  onopen = null
  onclose = null
  onmessage = null
  onerror = null
  readyState = 0
  send(): void {
    this.readyState = 0
  }
  close(): void {
    this.readyState = 3
  }
}

const profile = { id: ids.self, name: 'Sari', email: 'sari@kantor.test', role: 'staff', division_id: ids.division }
const unauthenticated = { status: 401, body: { error: { code: 'unauthenticated', message: 'Silakan masuk terlebih dahulu.' } } }

afterEach(() => {
  setTransportForTest(null)
  useSessionStore.getState().setExpired(false)
  vi.unstubAllGlobals()
})

describe('perlakuan 401', () => {
  it('tanpa sesi langsung menampilkan halaman masuk tanpa pesan sesi berakhir', async () => {
    setTransportForTest(() => Promise.resolve(unauthenticated))
    render(<App client={createAppQueryClient()} />)
    expect(await screen.findByRole('button', { name: 'Masuk' })).toBeTruthy()
    expect(screen.queryByText('Sesi Anda berakhir. Silakan masuk kembali.')).toBeNull()
  })

  it('401 dari request bersesi mengembalikan ke halaman masuk dengan pesan sesi berakhir', async () => {
    vi.stubGlobal('WebSocket', SilentSocket)
    const seen: ApiRequest[] = []
    setTransportForTest((req) => {
      seen.push(req)
      if (req.path === '/me' && seen.filter((item) => item.path === '/me').length === 1) {
        return Promise.resolve({ status: 200, body: profile })
      }
      return Promise.resolve(unauthenticated)
    })
    render(<App client={createAppQueryClient()} />)
    expect(await screen.findByText('Sesi Anda berakhir. Silakan masuk kembali.')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Masuk' })).toBeTruthy()
  })
})

describe('perlakuan 403', () => {
  it('menampilkan Akses ditolak beserta pesan dari server', () => {
    render(<ErrorNotice error={new ApiError(403, 'forbidden', 'Anda tidak punya izin untuk aksi ini.', true)} />)
    expect(screen.getByText('Akses ditolak')).toBeTruthy()
    expect(screen.getByText('Anda tidak punya izin untuk aksi ini.')).toBeTruthy()
  })
})
