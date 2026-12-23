import { apiJson, apiVoid } from './client'
import { API_BASE } from './config'
import {
  attendanceListSchema,
  attendanceRecordSchema,
  avatarResultSchema,
  employeeListSchema,
  employeeMutationListSchema,
  employeeSchema,
  hrisSummarySchema,
  leaveBalanceSchema,
  leaveRequestListSchema,
  leaveRequestSchema,
  payrollItemSchema,
  payrollPeriodDetailSchema,
  payrollPeriodListSchema,
  payrollPeriodSchema,
  payslipListSchema,
  payslipSchema,
  todayAttendanceSchema,
  type EmploymentStatus,
  type LeaveType,
} from './hrisSchemas'

export async function listEmployees(divisionId?: string) {
  const res = await apiJson(employeeListSchema, {
    method: 'GET',
    path: '/hris/employees',
    query: { division_id: divisionId },
  })
  return res.items
}

export function getMyEmployeeProfile() {
  return apiJson(employeeSchema, { method: 'GET', path: '/hris/employees/me' })
}

export interface UpdateEmployeeInput {
  employee_code?: string | null
  job_title?: string | null
  employment_status?: EmploymentStatus
  joined_at?: string | null
  phone?: string | null
  address?: string | null
  bank_name?: string | null
  bank_account?: string | null
  base_salary?: number | null
  allowances?: number | null
  annual_leave_days?: number
  division_id?: string | null
  mutation_reason?: string | null
  effective_date?: string
}

export function updateEmployee(userId: string, input: UpdateEmployeeInput) {
  return apiJson(employeeSchema, {
    method: 'PATCH',
    path: `/hris/employees/${userId}`,
    json: input,
  })
}

export async function listEmployeeMutations(userId: string) {
  const res = await apiJson(employeeMutationListSchema, {
    method: 'GET',
    path: `/hris/employees/${userId}/mutations`,
  })
  return res.items
}

export function getTodayAttendance() {
  return apiJson(todayAttendanceSchema, { method: 'GET', path: '/hris/attendance/today' })
}

export function clockIn(note?: string) {
  return apiJson(attendanceRecordSchema, {
    method: 'POST',
    path: '/hris/attendance/clock-in',
    json: note === undefined || note.trim() === '' ? {} : { note: note.trim() },
  })
}

export function clockOut(note?: string) {
  return apiJson(attendanceRecordSchema, {
    method: 'POST',
    path: '/hris/attendance/clock-out',
    json: note === undefined || note.trim() === '' ? {} : { note: note.trim() },
  })
}

export type AttendanceScope = 'mine' | 'division' | 'all'

export async function listAttendance(scope: AttendanceScope, month?: string) {
  const res = await apiJson(attendanceListSchema, {
    method: 'GET',
    path: '/hris/attendance',
    query: { scope, month },
  })
  return res.items
}

export function getHrisSummary() {
  return apiJson(hrisSummarySchema, { method: 'GET', path: '/hris/summary' })
}

export function getLeaveBalance() {
  return apiJson(leaveBalanceSchema, { method: 'GET', path: '/hris/leaves/balance' })
}

export type LeaveScope = 'mine' | 'all'

export async function listLeaves(scope: LeaveScope) {
  const res = await apiJson(leaveRequestListSchema, {
    method: 'GET',
    path: '/hris/leaves',
    query: { scope },
  })
  return res.items
}

export interface CreateLeaveInput {
  leave_type: LeaveType
  start_date: string
  end_date: string
  reason: string
  approver_id?: string
}

export function createLeave(input: CreateLeaveInput) {
  return apiJson(leaveRequestSchema, {
    method: 'POST',
    path: '/hris/leaves',
    json: input,
  })
}

export async function listPayrollPeriods() {
  const res = await apiJson(payrollPeriodListSchema, { method: 'GET', path: '/hris/payrolls' })
  return res.items
}

export function createPayrollPeriod(periodMonth: string) {
  return apiJson(payrollPeriodDetailSchema, {
    method: 'POST',
    path: '/hris/payrolls',
    json: { period_month: periodMonth },
  })
}

export function getPayrollPeriod(periodId: string) {
  return apiJson(payrollPeriodDetailSchema, { method: 'GET', path: `/hris/payrolls/${periodId}` })
}

export interface UpdatePayrollItemInput {
  base_salary?: number
  allowances?: number
  overtime_pay?: number
  deductions?: number
  note?: string | null
}

export function updatePayrollItem(periodId: string, itemId: string, input: UpdatePayrollItemInput) {
  return apiJson(payrollItemSchema, {
    method: 'PATCH',
    path: `/hris/payrolls/${periodId}/items/${itemId}`,
    json: input,
  })
}

export function finalizePayrollPeriod(periodId: string) {
  return apiJson(payrollPeriodSchema, {
    method: 'POST',
    path: `/hris/payrolls/${periodId}/finalize`,
  })
}

export async function listMyPayslips() {
  const res = await apiJson(payslipListSchema, { method: 'GET', path: '/hris/payslips/me' })
  return res.items
}

export function getMyPayslip(payslipId: string) {
  return apiJson(payslipSchema, { method: 'GET', path: `/hris/payslips/me/${payslipId}` })
}

export function avatarUrl(userId: string, avatarId: string): string {
  return `${API_BASE}/users/${userId}/avatar?v=${avatarId}`
}

export function uploadAvatar(photo: Blob) {
  const form = new FormData()
  form.append('file', photo, 'foto.jpg')
  return apiJson(avatarResultSchema, { method: 'POST', path: '/me/avatar', form })
}

export function removeAvatar() {
  return apiVoid({ method: 'DELETE', path: '/me/avatar' })
}
