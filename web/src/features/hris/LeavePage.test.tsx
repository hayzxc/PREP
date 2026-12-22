import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import type { LeaveRequest } from '@/api/schemas'
import { makeProfile, renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { HrisPage } from './HrisPage'
import { LeavePage } from './LeavePage'

const leave: LeaveRequest = {
  id: ids.task,
  user_id: ids.self,
  user_name: 'Sari',
  division_id: ids.division,
  approval_id: ids.file,
  approver_id: ids.other,
  approver_division_id: null,
  leave_type: 'annual',
  start_date: '2027-01-30',
  end_date: '2027-02-01',
  days_count: 3,
  reason: 'Pulang kampung',
  status: 'pending',
  reviewed_by: null,
  reviewed_at: null,
  review_note: null,
  created_at: '2026-12-21T03:00:00Z',
}
const today = {
  'GET /hris/leaves/balance': { year: 2026, total_days: 12, used_days: 5, remaining_days: 7 },
  'GET /hris/attendance/today': { date: '2026-12-21', record: null },
}
const posts = (requests: ApiRequest[]) =>
  requests.filter((req) => req.method === 'POST').map((req) => ({ path: req.path, json: req.json }))

function fillDates(start: string, end: string) {
  fireEvent.change(screen.getByLabelText('Tanggal mulai'), { target: { value: start } })
  fireEvent.change(screen.getByLabelText('Tanggal selesai'), { target: { value: end } })
}

afterEach(() => {
  setTransportForTest(null)
})

describe('halaman Cuti & Izin', () => {
  it('staff mengajukan cuti ke penyetuju yang dipilih', async () => {
    const requests = renderWithApi(<LeavePage me={makeProfile('staff')} />, { ...today, 'POST /hris/leaves': leave })
    await userEvent.click(screen.getByRole('button', { name: 'Ajukan cuti' }))
    expect(screen.queryByLabelText('Jenis izin')).toBeNull()
    expect(await within(screen.getByRole('dialog')).findByText('Sisa cuti 2026: 7 dari 12 hari')).toBeTruthy()
    fillDates('2027-01-30', '2027-02-01')
    await userEvent.type(screen.getByLabelText('Alasan'), 'Pulang kampung')
    const submit = screen.getByRole('button', { name: 'Ajukan' })
    expect(submit.matches(':disabled')).toBe(true)
    await userEvent.selectOptions(screen.getByLabelText('Penyetuju'), await screen.findByRole('option', { name: 'Budi (Kepala divisi)' }))
    await userEvent.click(submit)
    await waitFor(() => {
      expect(posts(requests)).toEqual([
        {
          path: '/hris/leaves',
          json: {
            leave_type: 'annual',
            start_date: '2027-01-30',
            end_date: '2027-02-01',
            reason: 'Pulang kampung',
            approver_id: ids.other,
          },
        },
      ])
    })
  })

  it('kepala divisi mengajukan izin tanpa memilih penyetuju', async () => {
    const requests = renderWithApi(<LeavePage me={makeProfile('head')} />, { ...today, 'POST /hris/leaves': leave })
    await userEvent.click(screen.getByRole('button', { name: 'Ajukan izin' }))
    expect(screen.queryByLabelText('Penyetuju')).toBeNull()
    await userEvent.selectOptions(screen.getByLabelText('Jenis izin'), 'Izin keperluan lain')
    fireEvent.change(screen.getByLabelText('Tanggal mulai'), { target: { value: '2027-01-04' } })
    await userEvent.type(screen.getByLabelText('Alasan'), 'Urusan bank')
    await userEvent.click(screen.getByRole('button', { name: 'Ajukan' }))
    await waitFor(() => {
      expect(posts(requests)).toEqual([
        {
          path: '/hris/leaves',
          json: { leave_type: 'other', start_date: '2027-01-04', end_date: '2027-01-04', reason: 'Urusan bank' },
        },
      ])
    })
  })

  it('pengaju membatalkan pengajuan yang masih menunggu', async () => {
    const requests = renderWithApi(<LeavePage me={makeProfile('staff')} />, {
      ...today,
      'GET /hris/leaves': { items: [leave, { ...leave, id: ids.conversation, status: 'approved' }] },
    })
    await userEvent.click(await screen.findByRole('button', { name: 'Batalkan' }))
    await waitFor(() => {
      expect(posts(requests).map((req) => req.path)).toEqual([`/approvals/${ids.file}/cancel`])
    })
  })
})

describe('penyetuju cuti yang dialihkan', () => {
  const redirected: LeaveRequest = { ...leave, approver_id: null, approver_division_id: ids.division }

  it('menulis Kepala divisi atau admin selama masih menunggu', async () => {
    renderWithApi(<LeavePage me={makeProfile('staff')} />, { ...today, 'GET /hris/leaves': { items: [redirected] } })
    expect(await screen.findByRole('cell', { name: 'Kepala divisi atau admin' })).toBeTruthy()
  })

  it('menulis nama pemutus setelah diputuskan', async () => {
    renderWithApi(<LeavePage me={makeProfile('staff')} />, {
      ...today,
      'GET /hris/leaves': { items: [{ ...redirected, status: 'approved', reviewed_by: ids.third }] },
    })
    expect(await screen.findByRole('cell', { name: 'Citra' })).toBeTruthy()
  })
})

describe('halaman HRIS', () => {
  const tabs = () => screen.getAllByRole('tab').map((tab) => tab.textContent)

  it('kepala divisi hanya melihat karyawan dan absensi', () => {
    renderWithApi(<HrisPage me={makeProfile('head')} />, {})
    expect(tabs()).toEqual(['Data karyawan', 'Absensi'])
  })

  it('admin dan HR melihat semua bagian HRIS', () => {
    renderWithApi(<HrisPage me={makeProfile('admin')} />, {})
    expect(tabs()).toEqual(['Data karyawan', 'Cuti & izin', 'Absensi', 'Penggajian'])
  })
})
