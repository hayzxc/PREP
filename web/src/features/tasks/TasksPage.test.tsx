import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { useNavStore } from '@/stores/nav'
import { makeProfile, renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { setNarrowScreen } from '@/test/screen'
import { TasksPage } from './TasksPage'

const task = {
  id: ids.task,
  division_id: ids.division,
  created_by: ids.self,
  title: 'Rekap kas',
  description: null,
  priority: 'high',
  due_at: '2026-01-05T04:00:00Z',
  created_at: '2026-01-02T04:00:00Z',
  assignees: [
    { user_id: ids.other, name: 'Budi', status: 'review', updated_at: '2026-01-04T04:00:00Z' },
    { user_id: ids.third, name: 'Citra', status: 'done', updated_at: '2026-01-04T04:00:00Z' },
  ],
}
const entry = { assignee_id: ids.other, actor_id: ids.other, actor_name: 'Budi', note: null }
const detail = {
  ...task,
  comments: [],
  files: [],
  history: [
    { ...entry, id: 1, from_status: 'assigned', to_status: 'in_progress', created_at: '2026-01-03T04:00:00Z' },
    { ...entry, id: 2, from_status: 'in_progress', to_status: 'review', created_at: '2026-01-04T04:00:00Z' },
  ],
}

function show() {
  renderWithApi(<TasksPage me={makeProfile('head')} />, {
    'GET /tasks': { items: [task] },
    [`GET /tasks/${ids.task}`]: detail,
  })
}

afterEach(() => {
  setTransportForTest(null)
  useNavStore.getState().reset()
})

describe('UI-09: di layar sempit, daftar dan detail tugas bergantian', () => {
  it('membuka tugas menutup daftar, dan tombol kembali memunculkannya lagi', async () => {
    setNarrowScreen(true)
    show()
    await userEvent.click(await screen.findByRole('button', { name: /Rekap kas/ }))
    expect(await screen.findByRole('heading', { name: 'Rekap kas' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Tugas divisi' })).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Kembali ke daftar' }))
    expect(screen.getByRole('heading', { name: 'Tugas divisi' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Rekap kas' })).toBeNull()
  })

  it('di layar lebar keduanya tampil bersama tanpa tombol kembali', async () => {
    show()
    await userEvent.click(await screen.findByRole('button', { name: /Rekap kas/ }))
    expect(await screen.findByRole('heading', { name: 'Rekap kas' })).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Tugas divisi' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Kembali ke daftar' })).toBeNull()
  })
})

it('daftar menampilkan status tiap penerima, keterlambatan, dan tenggat', async () => {
  show()
  const row = await screen.findByRole('button', { name: /Rekap kas/ })
  for (const text of ['1 Ditinjau', '1 Selesai', 'Terlambat']) {
    expect(within(row).getByText(text)).toBeTruthy()
  }
  expect(row.textContent).toContain('Tenggat 5 Jan 2026')
})

it('riwayat tugas tampil sebagai garis waktu dari yang terbaru', async () => {
  show()
  await userEvent.click(await screen.findByRole('button', { name: /Rekap kas/ }))
  const timeline = await screen.findByRole('list', { name: 'Riwayat' })
  expect(within(timeline).getAllByRole('listitem').map((item) => item.textContent)).toEqual([
    expect.stringContaining('Dikerjakan menjadi Ditinjau'),
    expect.stringContaining('Ditugaskan menjadi Dikerjakan'),
  ])
})
