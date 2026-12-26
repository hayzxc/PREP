import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { useNavStore } from '@/stores/nav'
import { makeProfile, renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { HomePage } from './HomePage'

const summary = {
  date: '2026-12-21',
  active_employees: 12,
  absent_today: [
    { user_id: ids.other, user_name: 'Dewi', division_name: 'Keuangan', leave_type: 'sick', end_date: '2026-12-22' },
  ],
}

afterEach(() => {
  setTransportForTest(null)
  useNavStore.getState().reset()
})

describe('Beranda', () => {
  it('admin melihat persetujuan, ketidakhadiran, karyawan aktif, dan semua tugas', async () => {
    const requests = renderWithApi(<HomePage me={makeProfile('admin')} />, { 'GET /hris/summary': summary })
    expect(await screen.findByRole('button', { name: /Karyawan aktif\s*12/ })).toBeTruthy()
    expect(screen.getByText('Dewi')).toBeTruthy()
    expect(screen.getByRole('button', { name: /Perlu diputuskan/ })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Ajukan cuti' })).toBeNull()
    expect(requests.map((req) => req.path)).not.toContain('/hris/leaves/balance')
    await waitFor(() => {
      expect(requests.find((req) => req.path === '/tasks')?.query).toMatchObject({ scope: 'all' })
    })
  })

  it('staff melihat pesan, cuti, dan tugasnya tanpa meminta data HRIS atau persetujuan', async () => {
    const requests = renderWithApi(<HomePage me={makeProfile('staff')} />, {
      'GET /hris/leaves/balance': { year: 2026, total_days: 12, used_days: 5, remaining_days: 7 },
    })
    expect(await screen.findByRole('button', { name: /Sisa cuti tahun ini\s*7 hari/ })).toBeTruthy()
    await userEvent.click(await screen.findByRole('button', { name: /Cuti\/izin terakhir\s*Belum ada/ }))
    expect(useNavStore.getState().view).toBe('leave')
    expect(screen.getByRole('button', { name: 'Ajukan cuti' })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Ajukan izin' })).toBeTruthy()
    const paths = requests.map((req) => req.path)
    expect(paths).not.toContain('/hris/summary')
    expect(paths).not.toContain('/approvals')
  })
})
