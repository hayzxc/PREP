import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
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

class RecordingSocket {
  static instances: RecordingSocket[] = []
  static openOnCreate = true
  onopen: ((event: Event) => void) | null = null
  onclose: ((event: CloseEvent) => void) | null = null
  onmessage: ((event: MessageEvent) => void) | null = null
  onerror: ((event: Event) => void) | null = null
  readyState = 0
  closedByClient = false

  constructor() {
    RecordingSocket.instances.push(this)
    setTimeout(() => {
      if (RecordingSocket.openOnCreate) {
        this.readyState = 1
        this.onopen?.(new Event('open'))
      } else {
        this.readyState = 3
        this.onclose?.(new CloseEvent('close', { code: 1006 }))
      }
    }, 0)
  }

  send(): void {
    this.readyState = 1
  }

  close(): void {
    this.closedByClient = true
    this.readyState = 3
  }
}

function emptyList(req: ApiRequest) {
  return req.path === '/notifications' ? { items: [], next_before: null } : { items: [] }
}

describe('WebSocket dan sesi', () => {
  it('logout menutup WebSocket sebelum sesi dicabut dan tidak menyambung ulang', async () => {
    RecordingSocket.instances = []
    RecordingSocket.openOnCreate = true
    vi.stubGlobal('WebSocket', RecordingSocket)
    let loggedOut = false
    let socketClosedAtLogout: boolean | null = null
    setTransportForTest((req) => {
      if (req.path === '/auth/logout') {
        socketClosedAtLogout = RecordingSocket.instances.every((socket) => socket.closedByClient)
        loggedOut = true
        return Promise.resolve({ status: 204, body: null })
      }
      if (req.path === '/me') {
        return Promise.resolve(loggedOut ? unauthenticated : { status: 200, body: profile })
      }
      return Promise.resolve({ status: 200, body: emptyList(req) })
    })
    render(<App client={createAppQueryClient()} />)
    await userEvent.click(await screen.findByRole('button', { name: 'Menu akun Sari' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Keluar' }))
    expect(await screen.findByRole('button', { name: 'Masuk' })).toBeTruthy()
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(socketClosedAtLogout).toBe(true)
    expect(RecordingSocket.instances).toHaveLength(1)
    expect(screen.queryByText('Sesi Anda berakhir. Silakan masuk kembali.')).toBeNull()
  })

  it('upgrade WebSocket yang ditolak karena sesi habis mengarahkan ke halaman masuk', async () => {
    RecordingSocket.instances = []
    RecordingSocket.openOnCreate = false
    vi.stubGlobal('WebSocket', RecordingSocket)
    let meCalls = 0
    setTransportForTest((req) => {
      if (req.path === '/me') {
        meCalls += 1
        return Promise.resolve(meCalls === 1 ? { status: 200, body: profile } : unauthenticated)
      }
      return Promise.resolve({ status: 200, body: emptyList(req) })
    })
    render(<App client={createAppQueryClient()} />)
    expect(await screen.findByText('Sesi Anda berakhir. Silakan masuk kembali.')).toBeTruthy()
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(RecordingSocket.instances).toHaveLength(1)
  })
})

describe('perlakuan 403', () => {
  it('menampilkan Akses ditolak beserta pesan dari server', () => {
    render(<ErrorNotice error={new ApiError(403, 'forbidden', 'Anda tidak punya izin untuk aksi ini.', true)} />)
    expect(screen.getByText('Akses ditolak')).toBeTruthy()
    expect(screen.getByText('Anda tidak punya izin untuk aksi ini.')).toBeTruthy()
  })
})
