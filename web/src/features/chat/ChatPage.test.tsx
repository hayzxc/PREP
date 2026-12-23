import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { makeProfile, renderWithApi } from '@/test/app'
import { useChatStore } from '@/stores/chat'
import { ids, makeMessage, makeMessageFile } from '@/test/fixtures'
import { setNarrowScreen } from '@/test/screen'
import { SilentResizeObserver } from '@/test/resizeObserver'
import { ChatPage } from './ChatPage'

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', SilentResizeObserver)
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
  useChatStore.getState().reset()
})

it('FILE-07: tombol di halaman Chat membuka dialog kirim file ke beberapa orang', async () => {
  renderWithApi(<ChatPage me={makeProfile('staff')} />, {})
  expect(screen.queryByRole('dialog')).toBeNull()
  await userEvent.click(screen.getByRole('button', { name: 'Kirim file ke beberapa orang' }))
  expect(screen.getByRole('dialog', { name: 'Kirim file ke beberapa orang' })).toBeTruthy()
  expect(await screen.findByRole('checkbox', { name: /Budi/ })).toBeTruthy()
})

const channel = {
  id: ids.conversation,
  type: 'cross',
  name: 'Anggaran 2027',
  division_id: null,
  is_default: false,
  member_ids: [ids.self, ids.other],
  last_read_message_id: 99,
  last_message_id: 2,
  unread_count: 0,
  created_at: '2026-12-14T04:00:00Z',
}
const messagesPath = `GET /conversations/${ids.conversation}/messages`

function showChannel(items: unknown[]) {
  return renderWithApi(<ChatPage me={makeProfile('staff')} />, {
    'GET /conversations': { items: [channel] },
    [messagesPath]: { items, next_before: null },
  })
}

describe('UI-09: di layar sempit, daftar dan percakapan bergantian', () => {
  beforeEach(() => {
    Element.prototype.scrollIntoView = () => undefined
    Element.prototype.animate = vi.fn()
    setNarrowScreen(true)
  })

  it('membuka percakapan menutup daftar, dan tombol kembali memunculkannya lagi', async () => {
    showChannel([])
    expect(await screen.findByRole('heading', { name: 'Chat' })).toBeTruthy()
    await userEvent.click(await screen.findByRole('button', { name: 'Anggaran 2027' }))
    expect(screen.queryByRole('heading', { name: 'Chat' })).toBeNull()
    expect(screen.getByRole('heading', { name: 'Anggaran 2027' })).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'Kembali ke daftar' }))
    expect(screen.getByRole('heading', { name: 'Chat' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Anggaran 2027' })).toBeNull()
  })

  it('anggota dan file percakapan tetap bisa dibuka', async () => {
    showChannel([makeMessage(1, { files: [makeMessageFile()] })])
    await userEvent.click(await screen.findByRole('button', { name: 'Anggaran 2027' }))
    await userEvent.click(screen.getByRole('button', { name: '2 anggota' }))
    expect(await screen.findByRole('dialog', { name: 'Anggota Anggaran 2027' })).toBeTruthy()
    await userEvent.click(screen.getByRole('button', { name: 'Tutup' }))
    await userEvent.click(screen.getByRole('button', { name: 'File' }))
    await userEvent.click(await screen.findByRole('button', { name: 'Opsi laporan.pdf' }))
    await userEvent.click(await screen.findByRole('menuitem', { name: 'Lihat di chat' }))
    expect(screen.queryByRole('complementary', { name: 'File di percakapan' })).toBeNull()
  })
})

describe('halaman kosong', () => {
  it('di layar lebar menjelaskan cara memulai percakapan', async () => {
    showChannel([])
    expect(screen.queryByRole('button', { name: 'Kembali ke daftar' })).toBeNull()
    expect(await screen.findByText('Pilih percakapan')).toBeTruthy()
  })

  it('percakapan tanpa pesan mengajak menulis pesan pertama', async () => {
    showChannel([])
    await userEvent.click(await screen.findByRole('button', { name: 'Anggaran 2027' }))
    expect(await screen.findByText('Belum ada pesan')).toBeTruthy()
  })
})

it('pesan dipisahkan per hari', async () => {
  const yesterday = new Date(Date.now() - 86_400_000).toISOString()
  showChannel([
    makeMessage(1, { created_at: '2026-01-05T04:00:00Z' }),
    makeMessage(2, { created_at: yesterday }),
    makeMessage(3, { created_at: new Date().toISOString() }),
  ])
  await userEvent.click(await screen.findByRole('button', { name: 'Anggaran 2027' }))
  await screen.findByText('pesan 3')
  for (const day of ['5 Jan 2026', 'Kemarin', 'Hari ini']) {
    expect(screen.getAllByText(day)).toHaveLength(1)
  }
})
