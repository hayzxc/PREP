import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import type { Role } from '@/api/schemas'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { makeProfile, people, renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { setNarrowScreen } from '@/test/screen'
import { Shell } from './Shell'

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

const channel = {
  id: ids.conversation,
  type: 'cross',
  name: 'Anggaran 2027',
  division_id: null,
  is_default: false,
  member_ids: [ids.self, ids.other],
  last_read_message_id: null,
  last_message_id: null,
  unread_count: 3,
  created_at: '2026-12-14T04:00:00Z',
}
const direct = { ...channel, id: ids.otherConversation, type: 'dm', name: null, unread_count: 2 }
const approval = {
  id: ids.task,
  requester_id: ids.other,
  approver_id: ids.self,
  approver_division_id: null,
  subject_type: 'general',
  subject_id: null,
  title: 'Pembelian laptop',
  description: '',
  status: 'pending',
  decided_by: null,
  decided_at: null,
  created_at: '2026-12-14T04:00:00Z',
}

function show(role: Role, replies: Record<string, unknown> = {}) {
  return renderWithApi(<Shell me={makeProfile(role)} />, {
    'GET /conversations': { items: [channel, direct] },
    'GET /approvals': { items: [approval], next_before: null },
    'GET /hris/summary': { date: '2026-12-21', active_employees: 1, absent_today: [] },
    'GET /hris/leaves/balance': { year: 2026, total_days: 12, used_days: 5, remaining_days: 7 },
    ...replies,
  })
}

const menu = () => screen.getByRole('navigation', { name: 'Menu utama' })
const menuNames = () => within(menu()).getAllByRole('button').map((button) => button.textContent)

beforeEach(() => {
  vi.stubGlobal('WebSocket', SilentSocket)
})

afterEach(() => {
  setTransportForTest(null)
  useNavStore.getState().reset()
  useChatStore.getState().reset()
  vi.unstubAllGlobals()
})

describe('UI-05: menu mengikuti peran, menandai halaman aktif, dan menampilkan jumlah yang menunggu', () => {
  it('kepala divisi melihat pesan belum dibaca dan pengajuan yang menunggu', async () => {
    show('head')
    expect(await within(menu()).findByRole('button', { name: 'Chat 5 belum dibaca' })).toBeTruthy()
    expect(await within(menu()).findByRole('button', { name: 'Persetujuan 1 menunggu' })).toBeTruthy()
    await userEvent.click(within(menu()).getByRole('button', { name: 'Tugas' }))
    expect(within(menu()).getByRole('button', { current: 'page' }).textContent).toBe('Tugas')
  })

  it('staff tidak meminta daftar persetujuan', async () => {
    const requests = show('staff')
    await within(menu()).findByRole('button', { name: 'Chat 5 belum dibaca' })
    expect(within(menu()).queryByRole('button', { name: /Persetujuan/ })).toBeNull()
    expect(requests.map((req) => req.path)).not.toContain('/approvals')
  })

  it('menu yang diciutkan tetap punya nama', async () => {
    show('staff')
    await userEvent.click(screen.getByRole('button', { name: 'Ciutkan menu' }))
    expect(within(menu()).getByRole('button', { name: 'Tugas' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Lebarkan menu' })).toBeTruthy()
  })
})

describe('UI-06: bar bawah berisi paling banyak empat menu', () => {
  it('sisanya di Lainnya untuk admin', async () => {
    setNarrowScreen(true)
    show('admin', { 'GET /conversations': { items: [] }, 'GET /approvals': { items: [], next_before: null } })
    expect(menuNames()).toEqual(['Chat', 'Beranda', 'Tugas', 'Persetujuan', 'Lainnya'])
    await userEvent.click(within(menu()).getByRole('button', { name: 'Lainnya' }))
    const more = await screen.findByRole('dialog', { name: 'Menu lainnya' })
    expect(within(more).getAllByRole('button').map((button) => button.textContent)).toEqual(['HRIS', 'Admin'])
    await userEvent.click(within(more).getByRole('button', { name: 'Admin' }))
    expect(useNavStore.getState().view).toBe('admin')
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: 'Menu lainnya' })).toBeNull()
    })
    expect(within(menu()).getByRole('button', { current: 'page' }).textContent).toBe('Lainnya')
  })

  it('Lainnya tidak ada kalau menunya hanya empat', () => {
    setNarrowScreen(true)
    show('staff', { 'GET /conversations': { items: [] } })
    expect(menuNames()).toEqual(['Chat', 'Beranda', 'Cuti & Izin', 'Tugas'])
  })
})

it('UI-08: aplikasi dibuka di Chat', async () => {
  show('staff')
  expect(await screen.findByRole('heading', { name: 'Chat' })).toBeTruthy()
  expect(within(menu()).getByRole('button', { current: 'page' }).textContent).toContain('Chat')
})

describe('menu akun', () => {
  it('berisi Profil, mode tampilan, dan Keluar', async () => {
    show('staff')
    expect(screen.queryByRole('button', { name: 'Keluar' })).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Menu akun Sari' }))
    const account = await screen.findByRole('dialog', { name: 'Menu akun' })
    expect(within(account).getAllByRole('radio').map((radio) => radio.textContent)).toEqual(['Sistem', 'Terang', 'Gelap'])
    expect(within(account).getByRole('button', { name: 'Keluar' })).toBeTruthy()
    await userEvent.click(within(account).getByRole('button', { name: 'Profil' }))
    expect(useNavStore.getState().view).toBe('profile')
    expect(screen.queryByRole('dialog', { name: 'Menu akun' })).toBeNull()
  })
})

describe('UI-07: pencarian hanya menampilkan yang boleh dibuka', () => {
  const search = () => screen.getByRole('combobox', { name: 'Cari menu, orang, atau channel' })
  const results = () => screen.queryAllByRole('option')

  it('menu mengikuti peran, orang yang aktif, dan channel yang diikuti', async () => {
    show('staff', {
      'GET /users': { items: [...people, { ...people[1], id: ids.file, name: 'Bagus Nonaktif', is_active: false }] },
    })
    await within(menu()).findByRole('button', { name: 'Chat 5 belum dibaca' })
    await userEvent.type(search(), 'admin')
    expect(screen.getByText('Tidak ada yang cocok.')).toBeTruthy()
    await userEvent.clear(search())
    await userEvent.type(search(), 'b')
    expect(await screen.findByRole('option', { name: /^Budi/ })).toBeTruthy()
    expect(screen.getByRole('option', { name: 'Beranda' })).toBeTruthy()
    expect(results()).toHaveLength(2)
    await userEvent.clear(search())
    await userEvent.type(search(), 'sari')
    expect(results()).toEqual([])
  })

  it('memilih channel membukanya di Chat', async () => {
    show('staff')
    await within(menu()).findByRole('button', { name: 'Chat 5 belum dibaca' })
    await userEvent.type(search(), 'anggaran{Enter}')
    expect(useNavStore.getState().view).toBe('chat')
    expect(useChatStore.getState().activeConversationId).toBe(ids.conversation)
    expect(results()).toEqual([])
  })

  it('memilih orang dengan panah dan Enter membuka percakapan langsung', async () => {
    const requests = show('staff', { 'POST /conversations': direct })
    await userEvent.type(search(), 'b')
    await screen.findByRole('option', { name: /Budi/ })
    await userEvent.keyboard('{ArrowDown}{Enter}')
    await waitFor(() => {
      expect(useChatStore.getState().activeConversationId).toBe(ids.otherConversation)
    })
    expect(requests.find((req) => req.method === 'POST')?.json).toEqual({ type: 'dm', user_id: ids.other })
    expect(useNavStore.getState().view).toBe('chat')
  })

  it('di HP dibuka lewat tombol Cari', async () => {
    setNarrowScreen(true)
    show('staff')
    expect(screen.queryByRole('combobox')).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Cari' }))
    await userEvent.type(await screen.findByRole('combobox'), 'tugas{Enter}')
    expect(useNavStore.getState().view).toBe('tasks')
    expect(screen.queryByRole('combobox')).toBeNull()
  })
})
