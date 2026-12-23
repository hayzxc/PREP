import { QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient } from '@/api/queries'
import type { Employee, Role } from '@/api/schemas'
import { makeProfile } from '@/test/app'
import { ids } from '@/test/fixtures'
import { EmployeesPanel } from './EmployeesPanel'
import { LeaveBalanceText } from './LeaveBalanceText'

const employee: Employee = {
  user_id: ids.other,
  name: 'Budi',
  role: 'staff',
  division_id: ids.division,
  division_name: 'Keuangan',
  employee_code: 'K-01',
  job_title: 'Analis',
  employment_status: 'active',
  joined_at: '2024-01-02',
  phone: '0811',
  address: 'Jalan Lama',
  bank_name: 'BCA',
  bank_account: '123',
  base_salary: 5_000_000,
  allowances: null,
  annual_leave_days: 12,
  updated_at: '2026-12-14T04:00:00Z',
}

let stored: Employee
let requests: ApiRequest[]

beforeEach(() => {
  stored = employee
  requests = []
  setTransportForTest((req) => {
    requests.push(req)
    if (req.method === 'PATCH') {
      return Promise.resolve({ status: 200, body: stored })
    }
    if (req.path === '/divisions') {
      return Promise.resolve({
        status: 200,
        body: { items: [{ id: ids.division, name: 'Keuangan' }, { id: ids.otherDivision, name: 'Gudang' }] },
      })
    }
    return Promise.resolve({ status: 200, body: { items: [stored] } })
  })
})

afterEach(() => {
  setTransportForTest(null)
})

async function openDialog() {
  const client = createAppQueryClient()
  render(
    <QueryClientProvider client={client}>
      <EmployeesPanel me={makeProfile('hr')} />
    </QueryClientProvider>,
  )
  await userEvent.click(await screen.findByRole('button', { name: 'Ubah' }))
  await screen.findByRole('option', { name: 'Gudang' })
  return client
}

function change(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
}

async function save() {
  await userEvent.click(screen.getByRole('button', { name: 'Simpan' }))
  await waitFor(() => {
    expect(screen.queryByRole('dialog')).toBeNull()
  })
  return requests.filter((req) => req.method === 'PATCH').map((req) => req.json)
}

describe('form ubah karyawan', () => {
  it('dialog lama tidak menimpa perubahan orang lain', async () => {
    const client = await openDialog()
    stored = { ...employee, base_salary: 9_000_000, bank_account: '999', division_id: ids.otherDivision, division_name: 'Gudang' }
    await client.invalidateQueries({ queryKey: ['hris', 'employees'] })
    expect(await screen.findByText('Gudang', { selector: 'td' })).toBeTruthy()
    change('Telepon', '0822')
    expect(await save()).toEqual([{ phone: '0822' }])
  })

  it('tanpa perubahan dialog ditutup tanpa request', async () => {
    await openDialog()
    change('Telepon', ' 0811 ')
    expect(await save()).toEqual([])
  })

  it('mutasi divisi mengirim divisi, alasan, dan tanggal efektif', async () => {
    await openDialog()
    change('Divisi', ids.otherDivision)
    change('Alasan Mutasi', 'Rotasi')
    change('Tanggal Efektif Mutasi', '2027-01-04')
    expect(await save()).toEqual([
      { division_id: ids.otherDivision, mutation_reason: 'Rotasi', effective_date: '2027-01-04' },
    ])
  })

  it('alasan mutasi tidak dikirim bila divisi dan jabatan dikembalikan', async () => {
    await openDialog()
    change('Jabatan', 'Manajer')
    change('Alasan Mutasi', 'Promosi')
    change('Jabatan', 'Analis')
    change('Gaji Pokok (IDR)', '')
    expect(await save()).toEqual([{ base_salary: null }])
  })
})

function showPanel(role: Role) {
  render(
    <QueryClientProvider client={createAppQueryClient()}>
      <EmployeesPanel me={makeProfile(role)} />
    </QueryClientProvider>,
  )
}

describe('jatah cuti karyawan', () => {
  it('mengirim hanya jatah yang diubah', async () => {
    await openDialog()
    change('Jatah Cuti per Tahun (hari)', '15')
    expect(await save()).toEqual([{ annual_leave_days: 15 }])
  })

  it.each(['', '-1', '1.5', '366', 'abc'])('menolak jatah "%s" tanpa mengirim request', async (value) => {
    await openDialog()
    change('Jatah Cuti per Tahun (hari)', value)
    await userEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByText('Jatah cuti harus berupa bilangan bulat 0 sampai 365.')).toBeTruthy()
    expect(requests.some((req) => req.method === 'PATCH')).toBe(false)
  })

  it('memuat ulang sisa cuti setelah jatah disimpan', async () => {
    let total = 12
    setTransportForTest((req) => {
      if (req.method === 'PATCH') {
        total = 15
        return Promise.resolve({ status: 200, body: employee })
      }
      if (req.path === '/hris/leaves/balance') {
        return Promise.resolve({ status: 200, body: { year: 2027, total_days: total, used_days: 0, remaining_days: total } })
      }
      return Promise.resolve({ status: 200, body: { items: req.path === '/divisions' ? [] : [employee] } })
    })
    render(
      <QueryClientProvider client={createAppQueryClient()}>
        <LeaveBalanceText />
        <EmployeesPanel me={makeProfile('hr')} />
      </QueryClientProvider>,
    )
    expect(await screen.findByText('Sisa cuti 2027: 12 dari 12 hari')).toBeTruthy()
    await userEvent.click(await screen.findByRole('button', { name: 'Ubah' }))
    change('Jatah Cuti per Tahun (hari)', '15')
    await userEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByText('Sisa cuti 2027: 15 dari 15 hari')).toBeTruthy()
  })

  it('HR melihat kolom jatah', async () => {
    showPanel('hr')
    expect(await screen.findByRole('columnheader', { name: 'Jatah Cuti' })).toBeTruthy()
    expect(screen.getByRole('cell', { name: '12 hari' })).toBeTruthy()
  })

  it('kepala divisi tidak melihat kolom jatah', async () => {
    stored = { ...employee, annual_leave_days: undefined }
    showPanel('head')
    expect(await screen.findByText('Budi')).toBeTruthy()
    expect(screen.queryByRole('columnheader', { name: 'Jatah Cuti' })).toBeNull()
  })

  it('jatah tidak tampil untuk akun admin', async () => {
    stored = { ...employee, role: 'admin' }
    showPanel('hr')
    expect(await screen.findByRole('columnheader', { name: 'Jatah Cuti' })).toBeTruthy()
    expect(within(screen.getByRole('table')).queryByText('12 hari')).toBeNull()
    await userEvent.click(screen.getByRole('button', { name: 'Ubah' }))
    expect(await screen.findByLabelText('Telepon')).toBeTruthy()
    expect(screen.queryByLabelText('Jatah Cuti per Tahun (hari)')).toBeNull()
  })
})
