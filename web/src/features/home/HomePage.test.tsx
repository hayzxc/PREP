import { screen, waitFor, within } from '@testing-library/react'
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

  it('keterangan kartu memakai data yang sudah tersedia', async () => {
    const conversation = {
      id: ids.conversation,
      type: 'cross',
      name: 'Anggaran',
      division_id: null,
      is_default: false,
      member_ids: [ids.self],
      last_read_message_id: null,
      last_message_id: null,
      unread_count: 3,
      created_at: '2026-12-14T04:00:00Z',
    }
    const approval = {
      id: ids.task,
      requester_id: ids.other,
      approver_id: ids.self,
      approver_division_id: null,
      subject_type: 'general',
      subject_id: null,
      title: 'Rak gudang',
      description: null,
      status: 'pending',
      decided_by: null,
      decided_at: null,
      created_at: '2026-01-05T04:00:00Z',
    }
    renderWithApi(<HomePage me={makeProfile('admin')} />, {
      'GET /hris/summary': summary,
      'GET /conversations': { items: [conversation, { ...conversation, id: ids.otherConversation, unread_count: 1 }] },
      'GET /approvals': { items: [{ ...approval, id: ids.file, created_at: '2026-01-07T04:00:00Z' }, approval], next_before: null },
    })
    expect(await screen.findByRole('button', { name: /Pesan belum dibaca\s*4\s*Di 2 percakapan/ })).toBeTruthy()
    expect(await screen.findByRole('button', { name: /Perlu diputuskan\s*2\s*Tertua: 5 Jan 2026/ })).toBeTruthy()
    expect(await screen.findByRole('button', { name: /Tidak masuk hari ini\s*1\s*Dari 12 karyawan/ })).toBeTruthy()
    const absences = screen.getByRole('region', { name: 'Tidak masuk hari ini' })
    expect(within(absences).getByText('Izin sakit')).toBeTruthy()
  })
})
