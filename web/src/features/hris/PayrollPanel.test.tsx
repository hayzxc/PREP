import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { PayrollPanel } from './PayrollPanel'

const period = {
  id: ids.conversation,
  period_month: '2026-12',
  status: 'draft',
  total_gross: 9_000_000,
  total_net: 8_500_000,
  item_count: 1,
  finalized_by: null,
  finalized_at: null,
  created_at: '2026-12-15T03:00:00Z',
}
const item = {
  id: ids.file,
  period_id: ids.conversation,
  user_id: ids.other,
  user_name: 'Budi',
  division_name: 'Keuangan',
  employee_code: 'K-01',
  job_title: 'Analis',
  base_salary: 7_500_000,
  allowances: 1_500_000,
  overtime_pay: 0,
  deductions: 500_000,
  net_salary: 8_500_000,
  note: null,
  updated_at: '2026-12-15T03:00:00Z',
}

const itemPath = `/hris/payrolls/${period.id}/items/${item.id}`

function show(status: 'draft' | 'finalized') {
  const shown = { ...period, status, finalized_at: status === 'draft' ? null : '2026-12-20T03:00:00Z' }
  return renderWithApi(<PayrollPanel />, {
    'GET /hris/payrolls': { items: [shown] },
    [`GET /hris/payrolls/${period.id}`]: { ...shown, items: [item] },
    [`PATCH ${itemPath}`]: item,
  })
}

afterEach(() => {
  setTransportForTest(null)
})

describe('rincian penggajian', () => {
  it('item draf bisa diubah lewat menu barisnya', async () => {
    show('draft')
    await userEvent.click(await screen.findByRole('button', { name: 'Aksi untuk Budi' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Ubah' }))
    expect(await screen.findByRole('dialog')).toBeTruthy()
  })

  async function editItem() {
    const requests = show('draft')
    await userEvent.click(await screen.findByRole('button', { name: 'Aksi untuk Budi' }))
    await userEvent.click(screen.getByRole('menuitem', { name: 'Ubah' }))
    await screen.findByRole('dialog')
    return () => requests.filter((req) => req.method === 'PATCH').map((req) => req.json)
  }

  it('nominal diketik dengan titik ribuan dan dikirim sebagai angka', async () => {
    const patches = await editItem()
    expect(['Gaji Pokok', 'Tunjangan', 'Lembur', 'Potongan'].map((label) => screen.getByLabelText<HTMLInputElement>(label).value)).toEqual([
      '7.500.000',
      '1.500.000',
      '0',
      '500.000',
    ])
    await userEvent.type(screen.getByLabelText('Lembur'), '250000')
    await userEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    await waitFor(() => {
      expect(patches()).toEqual([
        { base_salary: 7_500_000, allowances: 1_500_000, overtime_pay: 250_000, deductions: 500_000, note: null },
      ])
    })
  })

  it('nominal kosong ditolak tanpa mengirim request', async () => {
    const patches = await editItem()
    await userEvent.clear(screen.getByLabelText('Tunjangan'))
    await userEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByText('Isi semua nominal. Tulis 0 kalau tidak ada.')).toBeTruthy()
    expect(patches()).toEqual([])
  })

  it('periode final tidak punya aksi', async () => {
    show('finalized')
    expect(await screen.findByRole('cell', { name: /Budi/ })).toBeTruthy()
    expect(screen.queryByRole('columnheader', { name: 'Aksi' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Aksi untuk Budi' })).toBeNull()
  })
})
