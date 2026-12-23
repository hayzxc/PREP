import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient, hrisQueryKeys, queryKeys } from '@/api/queries'
import { parseServerEvent, type Approval, type ApprovalDetail as ApprovalDetailData, type Profile, type Role, type User } from '@/api/schemas'
import { navItemsFor } from '@/features/shell/nav'
import { handleServerEvent } from '@/realtime/events'
import { useNavStore } from '@/stores/nav'
import { useToastStore } from '@/stores/toast'
import { ids } from '@/test/fixtures'
import { setNarrowScreen } from '@/test/screen'
import { ApprovalsPage } from './ApprovalsPage'
import { approverCandidates, canCancel, canDecide } from './permissions'

const approvalId = ids.task
const base: Approval = {
  id: approvalId,
  requester_id: ids.other,
  approver_id: ids.self,
  approver_division_id: null,
  subject_type: 'general',
  subject_id: null,
  title: 'Pembelian laptop',
  description: 'Untuk staff baru',
  status: 'pending',
  decided_by: null,
  decided_at: null,
  created_at: '2026-12-14T04:00:00Z',
}
const users: User[] = [
  { id: ids.self, name: 'Sari', role: 'head', division_id: ids.division, is_active: true },
  { id: ids.other, name: 'Budi', role: 'staff', division_id: ids.division, is_active: true },
  { id: ids.third, name: 'Citra', role: 'admin', division_id: null, is_active: true },
]

const profile = (role: Role): Profile => ({
  id: ids.self,
  name: 'Sari',
  email: 'sari@kantor.test',
  role,
  division_id: role === 'admin' ? null : ids.division,
})

let requests: ApiRequest[] = []

function detail(approval: Approval, history: ApprovalDetailData['history'] = []) {
  const entry = { id: 1, actor_id: approval.requester_id, actor_name: 'Budi', from_status: null, to_status: 'pending', note: null }
  return { ...approval, history: [{ ...entry, created_at: approval.created_at }, ...history] }
}

function show(role: Role, approval: Approval = base, history: ApprovalDetailData['history'] = []) {
  setTransportForTest((req) => {
    requests.push(req)
    if (req.path === '/users') {
      return Promise.resolve({ status: 200, body: { items: users } })
    }
    if (req.path === '/approvals' && req.method === 'GET') {
      return Promise.resolve({ status: 200, body: { items: [approval], next_before: null } })
    }
    return Promise.resolve({ status: 200, body: req.path === '/approvals' ? approval : detail(approval, history) })
  })
  render(
    <QueryClientProvider client={createAppQueryClient()}>
      <ApprovalsPage me={profile(role)} />
    </QueryClientProvider>,
  )
}

const posts = () => requests.filter((req) => req.method === 'POST').map((req) => ({ path: req.path, json: req.json }))

beforeEach(() => {
  requests = []
  vi.spyOn(window, 'confirm').mockReturnValue(true)
})

afterEach(() => {
  setTransportForTest(null)
  useNavStore.getState().reset()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('halaman Persetujuan', () => {
  it('APPR-03: Penolakan tanpa catatan ditolak', async () => {
    show('head')
    await userEvent.click(await screen.findByRole('button', { name: /Pembelian laptop/ }))
    await userEvent.click(await screen.findByRole('button', { name: 'Tolak' }))
    expect(screen.getByRole('alert').textContent).toBe('Catatan wajib diisi saat menolak.')
    expect(posts()).toEqual([])

    await userEvent.type(screen.getByLabelText('Catatan (wajib jika menolak)'), 'Anggaran habis')
    await userEvent.click(screen.getByRole('button', { name: 'Tolak' }))
    await waitFor(() => {
      expect(posts()).toEqual([{ path: `/approvals/${approvalId}/decision`, json: { status: 'rejected', note: 'Anggaran habis' } }])
    })
  })

  it('pengaju tidak mendapat tombol keputusan tetapi bisa membatalkan', async () => {
    show('staff', { ...base, requester_id: ids.self, approver_id: ids.third })
    await userEvent.click(await screen.findByRole('button', { name: /Pembelian laptop/ }))
    await userEvent.click(await screen.findByRole('button', { name: 'Batalkan pengajuan' }))
    expect(screen.queryByRole('button', { name: 'Setujui' })).toBeNull()
    await waitFor(() => {
      expect(posts().map((req) => req.path)).toEqual([`/approvals/${approvalId}/cancel`])
    })
  })

  it('staff memilih penyetuju saat mengajukan', async () => {
    show('staff')
    await userEvent.click(screen.getByRole('button', { name: 'Buat pengajuan' }))
    await userEvent.type(screen.getByLabelText('Judul'), 'Cuti')
    expect(screen.getByRole('button', { name: 'Ajukan' }).matches(':disabled')).toBe(true)
    await userEvent.selectOptions(screen.getByLabelText('Penyetuju'), await screen.findByRole('option', { name: 'Citra (Admin)' }))
    await userEvent.click(screen.getByRole('button', { name: 'Ajukan' }))
    await waitFor(() => {
      expect(posts()).toEqual([{ path: '/approvals', json: { title: 'Cuti', approver_id: ids.third } }])
    })
  })

  it('kepala divisi tidak memilih penyetuju', async () => {
    show('head')
    await userEvent.click(screen.getByRole('button', { name: 'Buat pengajuan' }))
    expect(screen.queryByLabelText('Penyetuju')).toBeNull()
    expect(screen.getByText(/diputuskan oleh admin/)).toBeTruthy()
  })

  it('admin tidak mendapat tombol buat pengajuan', () => {
    show('admin')
    expect(screen.queryByRole('button', { name: 'Buat pengajuan' })).toBeNull()
  })
})

describe('izin persetujuan di klien', () => {
  it('keputusan hanya untuk penyetuju dan pengajuan yang masih menunggu', () => {
    expect(canDecide(profile('head'), base)).toBe(true)
    expect(canDecide(profile('staff'), base)).toBe(false)
    expect(canDecide(profile('head'), { ...base, status: 'approved' })).toBe(false)
    expect(canDecide(profile('head'), { ...base, approver_id: ids.third })).toBe(false)
    expect(canDecide(profile('admin'), { ...base, approver_id: null })).toBe(true)
    expect(canDecide(profile('head'), { ...base, approver_id: null })).toBe(false)
    expect(canDecide(profile('admin'), { ...base, approver_id: null, requester_id: ids.self })).toBe(false)
    expect(canCancel(profile('staff'), base)).toBe(false)
  })

  it('calon penyetuju adalah kepala divisi dan admin aktif selain diri sendiri', () => {
    expect(approverCandidates(users, profile('staff')).map((user) => user.name)).toEqual(['Citra'])
  })

  it('menu Persetujuan hanya untuk peran yang memutuskan', () => {
    const withMenu = (['admin', 'hr', 'head', 'staff'] as const).filter((role) => navItemsFor(role).some((item) => item.view === 'approvals'))
    expect(withMenu).toEqual(['admin', 'head'])
  })
})

describe('event persetujuan', () => {
  it('memuat ulang persetujuan, cuti, ringkasan, dan notifikasi', () => {
    const client = new QueryClient()
    const invalidate = vi.spyOn(client, 'invalidateQueries')
    const event = parseServerEvent({
      type: 'approval.updated',
      data: { approval_id: approvalId, requester_id: ids.self, actor_id: ids.other, status: 'approved' },
    })
    if (event === null) {
      throw new Error('event tidak terbaca')
    }
    handleServerEvent(event, client, ids.self)
    expect(invalidate.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
      queryKeys.approvals,
      hrisQueryKeys.allLeaves,
      hrisQueryKeys.summary,
      queryKeys.notifications,
    ])
  })
})

describe('pengajuan yang dialihkan', () => {
  const redirected: Approval = { ...base, approver_id: null, approver_division_id: ids.division }
  const otherDivision = ids.conversation

  it('diputuskan admin atau kepala divisi tujuan, bukan pengaju atau kepala divisi lain', () => {
    expect(canDecide(profile('admin'), redirected)).toBe(true)
    expect(canDecide(profile('head'), redirected)).toBe(true)
    expect(canDecide({ ...profile('head'), division_id: otherDivision }, redirected)).toBe(false)
    expect(canDecide(profile('staff'), redirected)).toBe(false)
    expect(canDecide(profile('hr'), redirected)).toBe(false)
    expect(canDecide(profile('head'), { ...redirected, requester_id: ids.self })).toBe(false)
    expect(canDecide(profile('admin'), { ...redirected, requester_id: ids.self })).toBe(false)
  })

  it('penyetuju terpilih yang berupa kepala harus masih di divisi pengajuan', () => {
    const chosen: Approval = { ...base, approver_division_id: ids.division }
    expect(canDecide(profile('head'), chosen)).toBe(true)
    expect(canDecide({ ...profile('head'), division_id: otherDivision }, chosen)).toBe(false)
    expect(canDecide(profile('admin'), chosen)).toBe(true)
    expect(canDecide(profile('admin'), { ...chosen, approver_id: ids.third })).toBe(false)
    expect(canDecide({ ...profile('head'), division_id: otherDivision }, base)).toBe(true)
  })

  it('daftar dan detail menulis Kepala divisi atau admin selama belum diputuskan', async () => {
    show('staff', { ...redirected, requester_id: ids.self })
    await userEvent.click(screen.getByRole('button', { name: 'Pengajuan saya' }))
    const item = await screen.findByRole('button', { name: /Pembelian laptop/ })
    expect(item.textContent).toContain('Kepada Kepala divisi atau admin')
    await userEvent.click(item)
    expect((await screen.findByText('Penyetuju')).nextElementSibling?.textContent).toBe('Kepala divisi atau admin')
  })

  it('pengajuan yang sudah diputuskan menulis nama pemutusnya', async () => {
    show('admin', { ...redirected, status: 'approved', decided_by: ids.third, decided_at: base.created_at })
    await userEvent.click(await screen.findByRole('button', { name: /Pembelian laptop/ }))
    expect((await screen.findByText('Penyetuju')).nextElementSibling?.textContent).toBe('Citra')
  })

  it('riwayat pending ke pending tampil sebagai Dialihkan', async () => {
    const note = 'Penyetuju dialihkan ke kepala divisi atau admin.'
    show('head', redirected, [
      { id: 2, actor_id: ids.third, actor_name: 'Citra', from_status: 'pending', to_status: 'pending', note, created_at: base.created_at },
    ])
    await userEvent.click(await screen.findByRole('button', { name: /Pembelian laptop/ }))
    const entry = (await screen.findByText(`Catatan: ${note}`)).closest('li')
    expect(entry?.textContent).toContain('Dialihkan oleh Citra')
    expect(entry?.textContent).not.toContain('mengubah status')
    expect(entry?.textContent).not.toContain('membuat pengajuan')
  })

  it.each([
    ['pengaju', ids.self],
    ['penerima lain', ids.third],
  ])('event pending memuat ulang tanpa toast atau notifikasi browser untuk %s', (_, selfId) => {
    const shown = vi.fn()
    vi.stubGlobal('Notification', Object.assign(shown, { permission: 'granted' }))
    vi.spyOn(document, 'hasFocus').mockReturnValue(false)
    const client = new QueryClient()
    const invalidate = vi.spyOn(client, 'invalidateQueries')
    const event = parseServerEvent({
      type: 'approval.updated',
      data: { approval_id: approvalId, requester_id: ids.self, actor_id: ids.other, status: 'pending' },
    })
    if (event === null) {
      throw new Error('event tidak terbaca')
    }
    handleServerEvent(event, client, selfId)
    expect(invalidate.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
      queryKeys.approvals,
      hrisQueryKeys.allLeaves,
      hrisQueryKeys.summary,
    ])
    expect(shown).not.toHaveBeenCalled()
    expect(useToastStore.getState().toasts).toEqual([])
  })
})

it('UI-09: di layar sempit, daftar dan detail pengajuan bergantian', async () => {
  setNarrowScreen(true)
  show('head')
  await userEvent.click(await screen.findByRole('button', { name: /Pembelian laptop/ }))
  expect(await screen.findByRole('heading', { name: 'Pembelian laptop' })).toBeTruthy()
  expect(screen.queryByRole('heading', { name: 'Persetujuan' })).toBeNull()
  await userEvent.click(screen.getByRole('button', { name: 'Kembali ke daftar' }))
  expect(screen.getByRole('heading', { name: 'Persetujuan' })).toBeTruthy()
  expect(screen.queryByRole('heading', { name: 'Pembelian laptop' })).toBeNull()
})
