import { describe, expect, it } from 'vitest'
import { ids } from '@/test/fixtures'
import {
  attendanceListSchema,
  employeeListSchema,
  employeeMutationListSchema,
  employeeSchema,
  leaveRequestListSchema,
  leaveTypeSchema,
  payrollPeriodDetailSchema,
  payslipListSchema,
  roleSchema,
  todayAttendanceSchema,
} from './schemas'

describe('validasi skema HRIS', () => {
  it('menerima peran hr pada roleSchema', () => {
    expect(roleSchema.safeParse('hr').success).toBe(true)
  })

  it('membaca profil karyawan lengkap maupun non-sensitif tanpa gaji', () => {
    const full = employeeSchema.safeParse({
      user_id: ids.self,
      name: 'Sari',
      email: 'sari@kantor.test',
      role: 'staff',
      division_id: ids.division,
      division_name: 'Keuangan',
      employee_code: 'EMP-001',
      job_title: 'Staf Akuntansi',
      employment_status: 'active',
      joined_at: '2025-01-10',
      phone: '08123456789',
      address: 'Jakarta',
      bank_name: 'BCA',
      bank_account: '1234567890',
      base_salary: 7500000,
      allowances: 1500000,
      updated_at: '2026-12-15T06:00:00Z',
    })
    expect(full.success).toBe(true)

    const nonSensitive = employeeListSchema.safeParse({
      items: [
        {
          user_id: ids.other,
          name: 'Budi',
          role: 'staff',
          division_id: ids.division,
          employee_code: 'EMP-002',
          job_title: 'Staf Keuangan',
          employment_status: 'probation',
          joined_at: null,
          phone: null,
          address: null,
          updated_at: '2026-12-15T06:00:00Z',
        },
      ],
    })
    expect(nonSensitive.success).toBe(true)
  })

  it('menolak gaji bernilai negatif', () => {
    const result = employeeSchema.safeParse({
      user_id: ids.self,
      name: 'Sari',
      role: 'staff',
      division_id: ids.division,
      employee_code: null,
      job_title: null,
      employment_status: 'active',
      joined_at: null,
      phone: null,
      address: null,
      base_salary: -100,
      updated_at: '2026-12-15T06:00:00Z',
    })
    expect(result.success).toBe(false)
  })

  it('membaca riwayat mutasi divisi', () => {
    const result = employeeMutationListSchema.parse({
      items: [
        {
          id: ids.task,
          user_id: ids.self,
          from_division_id: ids.division,
          to_division_id: ids.otherDivision,
          from_job_title: 'Staf',
          to_job_title: 'Senior Staf',
          effective_date: '2026-12-01',
          reason: 'Rotasi tahunan',
          created_by: ids.third,
          created_at: '2026-12-01T01:00:00Z',
        },
      ],
    })
    expect(result.items).toHaveLength(1)
  })

  it('membaca absensi hari ini dan rekap absensi', () => {
    const today = todayAttendanceSchema.parse({
      date: '2026-12-15',
      record: {
        id: ids.file,
        user_id: ids.self,
        date: '2026-12-15',
        clock_in_at: '2026-12-15T01:00:00Z',
        clock_out_at: null,
        status: 'present',
        note: 'WFO',
      },
    })
    expect(today.record?.status).toBe('present')

    const list = attendanceListSchema.parse({ items: null })
    expect(list.items).toEqual([])
  })

  it('membaca pengajuan cuti dan menolak jenis yang tidak dipakai', () => {
    const leaves = leaveRequestListSchema.parse({
      items: [
        {
          id: ids.task,
          user_id: ids.self,
          user_name: 'Sari',
          division_id: ids.division,
          leave_type: 'annual',
          start_date: '2026-12-20',
          end_date: '2026-12-21',
          days_count: 2,
          reason: 'Keperluan keluarga',
          status: 'pending',
          reviewed_by: null,
          reviewed_at: null,
          review_note: null,
          approval_id: ids.file,
          approver_id: ids.third,
          approver_division_id: null,
          created_at: '2026-12-15T03:00:00Z',
        },
      ],
    })
    expect(leaves.items[0]?.status).toBe('pending')
    expect(leaveTypeSchema.safeParse('unpaid').success).toBe(false)
  })

  it('membaca detail periode payroll dan slip gaji', () => {
    const period = payrollPeriodDetailSchema.parse({
      id: ids.conversation,
      period_month: '2026-12',
      status: 'draft',
      total_gross: 9000000,
      total_net: 8500000,
      item_count: 1,
      finalized_by: null,
      finalized_at: null,
      created_at: '2026-12-15T03:00:00Z',
      items: [
        {
          id: ids.file,
          period_id: ids.conversation,
          user_id: ids.self,
          user_name: 'Sari',
          division_name: 'Keuangan',
          employee_code: 'EMP-001',
          job_title: 'Staf',
          base_salary: 7500000,
          allowances: 1500000,
          overtime_pay: 0,
          deductions: 500000,
          net_salary: 8500000,
          note: null,
          updated_at: '2026-12-15T03:00:00Z',
        },
      ],
    })
    expect(period.items[0]?.net_salary).toBe(8500000)

    const slips = payslipListSchema.parse({
      items: [
        {
          id: ids.file,
          period_id: ids.conversation,
          period_month: '2026-12',
          user_id: ids.self,
          employee_name: 'Sari',
          employee_code: 'EMP-001',
          job_title: 'Staf',
          division_name: 'Keuangan',
          bank_name: 'BCA',
          bank_account: '1234567890',
          base_salary: 7500000,
          allowances: 1500000,
          overtime_pay: 0,
          deductions: 500000,
          net_salary: 8500000,
          note: null,
          finalized_at: '2026-12-15T05:00:00Z',
        },
      ],
    })
    expect(slips.items[0]?.employee_name).toBe('Sari')
  })
})
