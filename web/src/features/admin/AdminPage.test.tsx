import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { makeProfile, renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { SilentResizeObserver } from '@/test/resizeObserver'
import { AdminPage } from './AdminPage'

const channel = {
  id: ids.conversation,
  type: 'division',
  name: 'Keuangan',
  division_id: ids.division,
  is_default: true,
  member_ids: [ids.self, ids.other],
  last_read_message_id: null,
  last_message_id: null,
  unread_count: 0,
  created_at: '2026-12-14T04:00:00Z',
}

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', SilentResizeObserver)
  renderWithApi(<AdminPage me={makeProfile('admin')} />, {
    'GET /divisions': { items: [{ id: ids.division, name: 'Keuangan' }] },
    'GET /conversations': { items: [channel, { ...channel, id: ids.otherConversation, name: 'Proyek', is_default: false }] },
  })
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
})

async function choose(name: string, action: string) {
  await userEvent.click(await screen.findByRole('button', { name: `Aksi untuk ${name}` }))
  await userEvent.click(screen.getByRole('menuitem', { name: action }))
  return screen.findByRole('dialog')
}

describe('aksi tiap baris di halaman Administrasi', () => {
  it('mengubah akun lewat menu barisnya', async () => {
    await choose('Budi', 'Ubah')
    expect(screen.getByLabelText<HTMLInputElement>('Nama').value).toBe('Budi')
  })

  it('mengubah nama divisi lewat menu barisnya', async () => {
    await userEvent.click(screen.getByRole('tab', { name: 'Divisi' }))
    await choose('Keuangan', 'Ubah nama')
    expect(screen.getByLabelText<HTMLInputElement>('Nama').value).toBe('Keuangan')
  })

  it('channel otomatis hanya bisa dilihat anggotanya, channel lain bisa dikelola', async () => {
    await userEvent.click(screen.getByRole('tab', { name: 'Channel' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Aksi untuk Proyek' }))
    expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Kelola anggota'])
    await userEvent.keyboard('{Escape}')
    await choose('Keuangan', 'Lihat anggota')
  })
})
