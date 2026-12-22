import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient } from '@/api/queries'
import type { Conversation, Message, Profile } from '@/api/schemas'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { ids, makeMessage, makeMessageFile } from '@/test/fixtures'
import { SilentResizeObserver } from '@/test/resizeObserver'
import { ConversationView } from './ConversationView'

const me: Profile = { id: ids.self, name: 'Sari', email: 'sari@kantor.test', role: 'staff', division_id: ids.division }
const conversation: Conversation = {
  id: ids.conversation,
  type: 'dm',
  name: null,
  division_id: null,
  is_default: false,
  member_ids: [ids.self, ids.other],
  last_read_message_id: 99,
  last_message_id: 2,
  unread_count: 0,
  created_at: '2026-12-14T04:00:00Z',
}
const file = makeMessageFile()
const revokedText = 'File ini telah dicabut'

let requests: ApiRequest[] = []

beforeEach(() => {
  requests = []
  vi.stubGlobal('ResizeObserver', SilentResizeObserver)
  setTransportForTest((req) => {
    requests.push(req)
    return Promise.resolve({ status: 204, body: null })
  })
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  useChatStore.getState().reset()
  useNavStore.getState().reset()
})

function show(messages: Message[], nextBefore: number | null = null) {
  useChatStore.getState().receivePage(ids.conversation, messages, nextBefore, 'latest', ids.self)
  render(
    <QueryClientProvider client={createAppQueryClient()}>
      <ConversationView conversation={conversation} me={me} byId={new Map()} nameOf={() => 'Budi'} />
    </QueryClientProvider>,
  )
}

function menuLabels(): string[] {
  return within(screen.getByRole('menu'))
    .getAllByRole('menuitem')
    .map((item) => item.textContent)
}

describe('CHAT-06: Klik kanan pada pesan membuka menu balas, salin, dan kelola file', () => {
  it('pesan teks hanya menawarkan balas dan salin', () => {
    show([makeMessage(1)])
    fireEvent.contextMenu(screen.getByText('pesan 1'))
    expect(menuLabels()).toEqual(['Balas', 'Salin teks'])
  })

  it('file dari orang lain bisa diunduh tetapi aksesnya tidak bisa dicabut', () => {
    show([makeMessage(1, { body: '', files: [file] })])
    fireEvent.contextMenu(screen.getByText('laporan.pdf'))
    expect(menuLabels()).toEqual(['Balas', 'Unduh', 'Info file'])
  })

  it('file milik sendiri menawarkan status unduh dan cabut akses', async () => {
    show([makeMessage(1, { body: '', sender_id: ids.self, files: [file] })])
    fireEvent.contextMenu(screen.getByText('laporan.pdf'))
    expect(menuLabels()).toEqual(['Balas', 'Unduh', 'Status unduh dan akses', 'Cabut semua akses'])
    await userEvent.click(screen.getByRole('menuitem', { name: 'Status unduh dan akses' }))
    expect(useNavStore.getState().fileId).toBe(ids.file)
  })

  it('tombol opsi membuka menu yang sama', async () => {
    show([makeMessage(1)])
    await userEvent.click(screen.getByRole('button', { name: 'Opsi pesan' }))
    expect(menuLabels()).toEqual(['Balas', 'Salin teks'])
  })

  it('balas mengisi kutipan dan memindahkan fokus ke kolom pesan', async () => {
    show([makeMessage(1)])
    fireEvent.contextMenu(screen.getByText('pesan 1'))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Balas' }))
    expect(screen.getByText('Membalas Budi')).toBeTruthy()
    await waitFor(() => {
      expect(screen.queryByRole('menu')).toBeNull()
    })
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Tulis pesan' }))
  })

  it('cabut akses meminta konfirmasi, lalu riwayat unduh tetap bisa dibuka pengirim', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
    show([makeMessage(1, { body: '', sender_id: ids.self, files: [file] })])

    fireEvent.contextMenu(screen.getByText('laporan.pdf'))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Cabut semua akses' }))
    expect(confirm).toHaveBeenCalledTimes(1)
    expect(requests.filter((req) => req.method === 'DELETE')).toHaveLength(0)

    fireEvent.contextMenu(screen.getByText('laporan.pdf'))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Cabut semua akses' }))
    expect(await screen.findByText('Akses dicabut')).toBeTruthy()
    expect(requests.filter((req) => req.method === 'DELETE').map((req) => req.path)).toEqual([`/files/${ids.file}`])
    fireEvent.contextMenu(screen.getByText('laporan.pdf'))
    expect(menuLabels()).toEqual(['Balas', 'Unduh', 'Status unduh dan akses'])
  })

  it('file yang dicabut tetap bertanda dan bisa dikelola pemilik setelah dimuat ulang', async () => {
    const revoked = makeMessageFile({ revoked_at: '2026-12-15T02:00:00Z' })
    setTransportForTest(() =>
      Promise.resolve({
        status: 200,
        body: { items: [makeMessage(1, { body: '', sender_id: ids.self, files: [revoked] })], next_before: null },
      }),
    )
    render(
      <QueryClientProvider client={createAppQueryClient()}>
        <ConversationView conversation={conversation} me={me} byId={new Map()} nameOf={() => 'Budi'} />
      </QueryClientProvider>,
    )
    expect(await screen.findByText('Akses dicabut')).toBeTruthy()
    expect(screen.queryByText(revokedText)).toBeNull()
    fireEvent.contextMenu(screen.getByText('laporan.pdf'))
    expect(menuLabels()).toEqual(['Balas', 'Unduh', 'Status unduh dan akses'])
    await userEvent.keyboard('{Escape}')

    await userEvent.click(screen.getByRole('button', { name: 'File' }))
    const panel = screen.getByRole('complementary', { name: 'File di percakapan' })
    expect(within(panel).getByText('Akses dicabut')).toBeTruthy()
    fireEvent.contextMenu(within(panel).getByText('laporan.pdf'))
    expect(menuLabels()).toEqual(['Unduh', 'Status unduh dan akses', 'Lihat di chat'])
  })

  it('balas pesan yang sama dua kali tetap memindahkan fokus ke kolom pesan', async () => {
    show([makeMessage(1)])
    for (let round = 0; round < 2; round += 1) {
      fireEvent.contextMenu(screen.getByText('pesan 1', { selector: 'span' }))
      await userEvent.click(screen.getByRole('menuitem', { name: 'Balas' }))
      await waitFor(() => {
        expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'Tulis pesan' }))
      })
      screen.getByRole('textbox', { name: 'Tulis pesan' }).blur()
    }
  })

  it('pesan yang filenya sudah tidak dikirim server diberi keterangan', () => {
    show([makeMessage(1, { body: '' })])
    expect(screen.getAllByText(revokedText)).toHaveLength(1)
  })
})

describe('FILE-03: penerima melihat tulisan "File ini telah dicabut" tanpa nama filenya', () => {
  it('satu baris untuk tiap file yang dicabut', () => {
    show([makeMessage(1, { body: '', revoked_files: 2 })])
    expect(screen.getAllByText(revokedText)).toHaveLength(2)
  })

  it('baris tetap tampil bersama teks dan file lain', () => {
    show([makeMessage(1, { files: [file], revoked_files: 1 })])
    const bubble = screen.getByText('pesan 1').closest('[data-bubble]')
    expect(bubble?.textContent).toContain('laporan.pdf')
    expect(bubble?.textContent).toContain(revokedText)
  })

  it('pesan tanpa file yang dicabut tidak diberi keterangan', () => {
    show([makeMessage(1), makeMessage(2, { body: '', files: [file] })])
    expect(screen.queryByText(revokedText)).toBeNull()
  })

  it('kutipan dan pratinjau balasan memakai keterangan yang sama', async () => {
    show([makeMessage(1, { body: '', revoked_files: 1 }), makeMessage(2, { reply_to: 1 })])
    const quoted = screen.getByText('pesan 2').closest('[data-bubble]')
    expect(quoted?.textContent).toContain(`Budi: ${revokedText}`)
    fireEvent.contextMenu(screen.getByText(revokedText, { selector: 'p' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Balas' }))
    expect(screen.getAllByText(revokedText, { selector: 'p' })).toHaveLength(2)
  })
})

describe('CHAT-07: Panel File menampilkan file dari pesan percakapan yang sudah dimuat', () => {
  it('urut dari yang terbaru dengan menu kelola file', async () => {
    const newer = makeMessageFile({ id: ids.task, original_name: 'foto.png', size_bytes: 10 })
    show([makeMessage(1, { files: [file] }), makeMessage(2, { sender_id: ids.self, files: [newer] })])
    await userEvent.click(screen.getByRole('button', { name: 'File' }))
    const panel = screen.getByRole('complementary', { name: 'File di percakapan' })
    expect(within(panel).getAllByRole('listitem').map((item) => item.querySelector('p')?.textContent)).toEqual(['foto.png', 'laporan.pdf'])
    fireEvent.contextMenu(within(panel).getByText('laporan.pdf'))
    expect(menuLabels()).toEqual(['Unduh', 'Info file', 'Lihat di chat'])
  })

  it('tidak menyatakan kosong sebelum pesan selesai dimuat', async () => {
    setTransportForTest(() => new Promise(() => undefined))
    render(
      <QueryClientProvider client={createAppQueryClient()}>
        <ConversationView conversation={conversation} me={me} byId={new Map()} nameOf={() => 'Budi'} />
      </QueryClientProvider>,
    )
    await userEvent.click(screen.getByRole('button', { name: 'File' }))
    expect(screen.getByText('Memuat file...')).toBeTruthy()
    expect(screen.queryByText('Belum ada file di percakapan ini.')).toBeNull()
  })

  it('menawarkan pencarian di pesan sebelumnya selama riwayat belum habis', async () => {
    show([makeMessage(5)], 5)
    await userEvent.click(screen.getByRole('button', { name: 'File' }))
    expect(screen.getByText('Belum ada file di pesan yang sudah dimuat.')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Cari di pesan sebelumnya' })).toBeTruthy()
  })
})

describe('CHAT-08: Pesan sendiri tampil di bubble kanan dan pesan orang lain di bubble kiri', () => {
  it('membedakan sisi bubble dan hanya menampilkan nama di awal rangkaian', () => {
    show([makeMessage(1), makeMessage(2), makeMessage(3, { sender_id: ids.self })])
    const side = (text: string) => screen.getByText(text).closest('[data-bubble]')?.getAttribute('data-bubble')
    expect([side('pesan 1'), side('pesan 2'), side('pesan 3')]).toEqual(['other', 'other', 'own'])
    const names = within(screen.getByText('pesan 1').closest('section') ?? document.body).getAllByText('Budi', { selector: 'p' })
    expect(names.map((name) => name.classList.contains('sr-only'))).toEqual([false, true])
  })
})
