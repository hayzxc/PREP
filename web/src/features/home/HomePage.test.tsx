import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { ApiError, setTransportForTest } from '@/api/client'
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

function payrollPeriod(month: string, gross: number, net: number, overrides: Record<string, unknown> = {}) {
  return {
    id: ids.conversation,
    period_month: month,
    status: 'finalized',
    total_gross: gross,
    total_net: net,
    item_count: 12,
    finalized_by: ids.third,
    finalized_at: '2026-11-30T05:00:00Z',
    created_at: '2026-11-25T03:00:00Z',
    ...overrides,
  }
}

function payrollItem(id: string, division: string | null, base: number, allowances: number, overtime: number, deductions: number) {
  return {
    id,
    period_id: ids.conversation,
    user_id: id,
    user_name: 'Sari',
    ...(division === null ? {} : { division_name: division }),
    base_salary: base,
    allowances,
    overtime_pay: overtime,
    deductions,
    net_salary: base + allowances + overtime - deductions,
    note: null,
    updated_at: '2026-12-15T03:00:00Z',
  }
}

async function payrollSection() {
  return within(await screen.findByRole('region', { name: 'Biaya penggajian' }))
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

describe('Biaya penggajian di Beranda', () => {
  it.each(['head', 'staff'] as const)('HRIS-12: %s tidak melihat biaya penggajian dan tidak memintanya', async (role) => {
    const requests = renderWithApi(<HomePage me={makeProfile(role)} />, {})
    await screen.findByRole('button', { name: /Tugas berjalan\s*0/ })
    expect(screen.queryByRole('region', { name: 'Biaya penggajian' })).toBeNull()
    expect(requests.filter((req) => req.path.startsWith('/hris/payrolls'))).toEqual([])
  })

  it.each(['admin', 'hr'] as const)('HRIS-13: %s melihat ringkasan periode terbaru dan perubahannya', async (role) => {
    renderWithApi(<HomePage me={makeProfile(role)} />, {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': {
        items: [
          payrollPeriod('2026-12', 110_000_000, 104_500_000, { id: ids.file, status: 'draft', item_count: 13 }),
          payrollPeriod('2026-10', 100_000_000, 97_000_000),
        ],
      },
    })
    const section = await payrollSection()
    expect((await section.findByRole('group', { name: 'Periode terbaru' })).textContent).toBe('Desember 2026Draf')
    expect(section.getByRole('group', { name: 'Total kotor' }).textContent).toMatch(/Rp\s110\.000\.000.*\+10% dibanding Oktober 2026/)
    expect(section.getByRole('group', { name: 'Potongan' }).textContent).toMatch(/Rp\s5\.500\.000/)
    expect(section.getByRole('group', { name: 'Total bersih' }).textContent).toMatch(/Rp\s104\.500\.000/)
    expect(section.getByRole('group', { name: 'Karyawan digaji' }).textContent).toContain('13')
    await userEvent.click(section.getByRole('button', { name: 'Buka HRIS' }))
    expect(useNavStore.getState().view).toBe('hris')
  })

  it('HRIS-13: periode pertama tampil tanpa perubahan', async () => {
    renderWithApi(<HomePage me={makeProfile('hr')} />, {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': { items: [payrollPeriod('2026-12', 110_000_000, 104_500_000)] },
    })
    const section = await payrollSection()
    expect((await section.findByRole('group', { name: 'Periode terbaru' })).textContent).toBe('Desember 2026Final')
    expect(section.queryByText(/dibanding/)).toBeNull()
  })

  it('HRIS-13: memberi tahu saat belum ada periode', async () => {
    renderWithApi(<HomePage me={makeProfile('hr')} />, { 'GET /hris/summary': summary })
    const section = await payrollSection()
    expect(await section.findByText('Belum ada periode penggajian.')).toBeTruthy()
    expect(section.queryByRole('group', { name: 'Total kotor' })).toBeNull()
  })

  it('HRIS-13: menampilkan kegagalan dan bisa dicoba lagi tanpa mengganggu bagian lain', async () => {
    const replies: Record<string, unknown> = {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': new ApiError(403, 'forbidden', 'Tidak boleh.', true),
    }
    renderWithApi(<HomePage me={makeProfile('hr')} />, replies)
    const section = await payrollSection()
    expect(await section.findByRole('alert')).toBeTruthy()
    expect(section.queryByRole('group', { name: 'Total kotor' })).toBeNull()
    expect(await screen.findByText('Dewi')).toBeTruthy()
    replies['GET /hris/payrolls'] = { items: [payrollPeriod('2026-12', 110_000_000, 104_500_000)] }
    await userEvent.click(section.getByRole('button', { name: 'Coba lagi' }))
    expect(await section.findByRole('group', { name: 'Total kotor' })).toBeTruthy()
  })

  it('HRIS-14: tren memuat 12 bulan terakhir berurutan, bulan tanpa periode, dan status draf', async () => {
    renderWithApi(<HomePage me={makeProfile('admin')} />, {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': {
        items: [
          payrollPeriod('2026-12', 110_000_000, 104_500_000, { id: ids.file, status: 'draft' }),
          payrollPeriod('2026-10', 100_000_000, 97_000_000, { id: ids.task }),
          payrollPeriod('2026-01', 90_000_000, 88_000_000, { id: ids.division }),
          payrollPeriod('2025-12', 80_000_000, 79_000_000, { id: ids.otherDivision }),
        ],
      },
    })
    const section = await payrollSection()
    await userEvent.click(await section.findByText('Lihat sebagai tabel'))
    const rows = within(section.getByRole('table', { name: 'Tren total kotor per bulan' })).getAllByRole('row')
    expect(rows).toHaveLength(13)
    expect(rows[1]?.textContent).toMatch(/^Januari 2026Final.*90\.000\.000.*88\.000\.000$/)
    expect(rows[10]?.textContent).toMatch(/^Oktober 2026Final.*100\.000\.000.*97\.000\.000$/)
    expect(rows[11]?.textContent).toBe('November 2026Tidak ada periode--')
    expect(rows[12]?.textContent).toMatch(/^Desember 2026Draf.*110\.000\.000.*104\.500\.000$/)
  })

  it('HRIS-14: tiap kolom tren memuat rinciannya dan bulan kosong tidak punya kolom', async () => {
    renderWithApi(<HomePage me={makeProfile('hr')} />, {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': {
        items: [
          payrollPeriod('2026-12', 110_000_000, 104_500_000, { id: ids.file, status: 'draft' }),
          payrollPeriod('2026-10', 100_000_000, 97_000_000),
        ],
      },
    })
    const section = await payrollSection()
    const columns = within(await section.findByRole('list', { name: 'Grafik total kotor per bulan' })).getAllByRole('button')
    expect(columns.map((column) => column.getAttribute('aria-label'))).toEqual([
      expect.stringMatching(/^Oktober 2026, Final, total kotor Rp\s100\.000\.000, total bersih Rp\s97\.000\.000$/),
      expect.stringMatching(/^Desember 2026, Draf, total kotor Rp\s110\.000\.000, total bersih Rp\s104\.500\.000$/),
    ])
  })

  it('HRIS-15: biaya per divisi memakai periode terbaru, urut dari terbesar, termasuk tanpa divisi', async () => {
    const latest = payrollPeriod('2026-12', 40_000_000, 39_000_000, { item_count: 4 })
    renderWithApi(<HomePage me={makeProfile('admin')} />, {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': { items: [latest, payrollPeriod('2026-11', 30_000_000, 30_000_000, { id: ids.file })] },
      [`GET /hris/payrolls/${ids.conversation}`]: {
        ...latest,
        items: [
          payrollItem(ids.self, 'Keuangan', 8_000_000, 1_000_000, 0, 0),
          payrollItem(ids.other, 'Operasional', 9_000_000, 0, 2_000_000, 1_000_000),
          payrollItem(ids.third, null, 7_000_000, 0, 0, 0),
          payrollItem(ids.task, 'Operasional', 12_000_000, 1_000_000, 0, 0),
        ],
      },
    })
    const section = await payrollSection()
    const list = await section.findByRole('list', { name: 'Total kotor per divisi' })
    expect(within(list).getAllByRole('listitem').map((item) => item.textContent)).toEqual([
      expect.stringMatching(/^Operasional2 karyawanRp\s24\.000\.000$/),
      expect.stringMatching(/^Keuangan1 karyawanRp\s9\.000\.000$/),
      expect.stringMatching(/^Tanpa divisi1 karyawanRp\s7\.000\.000$/),
    ])
  })

  it('HRIS-15: kegagalan rincian divisi tidak menyembunyikan ringkasan dan tren', async () => {
    renderWithApi(<HomePage me={makeProfile('hr')} />, {
      'GET /hris/summary': summary,
      'GET /hris/payrolls': { items: [payrollPeriod('2026-12', 110_000_000, 104_500_000)] },
      [`GET /hris/payrolls/${ids.conversation}`]: new ApiError(404, 'not_found', 'Data tidak ditemukan.', true),
    })
    const section = await payrollSection()
    expect(await section.findByRole('alert')).toBeTruthy()
    expect(section.queryByRole('list', { name: 'Total kotor per divisi' })).toBeNull()
    expect(section.getByRole('group', { name: 'Total kotor' })).toBeTruthy()
    expect(section.getByRole('list', { name: 'Grafik total kotor per bulan' })).toBeTruthy()
  })
})
