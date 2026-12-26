import type {
  ApprovalStatus,
  AttendanceStatus,
  EmploymentStatus,
  LeaveType,
  PayrollStatus,
  Role,
  TaskPriority,
  TaskStatus,
} from '@/api/schemas'

const dateTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
const timeOnly = new Intl.DateTimeFormat('id-ID', { timeStyle: 'short' })
const dateOnly = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeZone: 'UTC' })
const monthYear = new Intl.DateTimeFormat('id-ID', { month: 'long', year: 'numeric', timeZone: 'UTC' })
const currencyIdr = new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 })
const compactIdr = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  notation: 'compact',
  maximumFractionDigits: 1,
})
const shortMonth = new Intl.DateTimeFormat('id-ID', { month: 'short', timeZone: 'UTC' })
const percentChange = new Intl.NumberFormat('id-ID', { style: 'percent', maximumFractionDigits: 1, signDisplay: 'exceptZero' })

export function formatDateTime(value: string): string {
  return dateTime.format(new Date(value))
}

export function formatTime(value: string): string {
  return timeOnly.format(new Date(value))
}

export function formatDate(value: string): string {
  return dateOnly.format(new Date(value))
}

export function formatDateRange(start: string, end: string): string {
  return start === end ? formatDate(start) : `${formatDate(start)} - ${formatDate(end)}`
}

export function formatMonth(yearMonth: string): string {
  return monthYear.format(new Date(`${yearMonth}-01`))
}

export function formatCurrency(amount: number): string {
  return currencyIdr.format(amount)
}

export function formatCompactCurrency(amount: number): string {
  return compactIdr.format(amount)
}

export function formatShortMonth(yearMonth: string): string {
  return shortMonth.format(new Date(`${yearMonth}-01`))
}

export function formatPercentChange(ratio: number): string {
  return percentChange.format(ratio)
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${String(bytes)} B`
  }
  const units = ['KB', 'MB', 'GB']
  let value = bytes / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit += 1
  }
  return `${value.toLocaleString('id-ID', { maximumFractionDigits: 1 })} ${units[unit] ?? 'GB'}`
}

export const roleLabels: Record<Role, string> = {
  admin: 'Admin',
  hr: 'HR',
  head: 'Kepala divisi',
  staff: 'Staff',
}

export const employmentStatusLabels: Record<EmploymentStatus, string> = {
  active: 'Aktif',
  probation: 'Percobaan',
  resigned: 'Mengundurkan diri',
  terminated: 'Diberhentikan',
}

export const attendanceStatusLabels: Record<AttendanceStatus, string> = {
  present: 'Hadir',
  late: 'Terlambat',
  absent: 'Tidak hadir',
  leave: 'Cuti',
}

export const leaveTypeLabels: Record<LeaveType, string> = {
  annual: 'Cuti',
  sick: 'Izin sakit',
  other: 'Izin keperluan lain',
}

export const payrollStatusLabels: Record<PayrollStatus, string> = {
  draft: 'Draf',
  finalized: 'Final',
}

export const statusLabels: Record<TaskStatus, string> = {
  assigned: 'Ditugaskan',
  in_progress: 'Dikerjakan',
  review: 'Ditinjau',
  done: 'Selesai',
  cancelled: 'Dibatalkan',
}

export const approvalStatusLabels: Record<ApprovalStatus, string> = {
  pending: 'Menunggu',
  approved: 'Disetujui',
  rejected: 'Ditolak',
  cancelled: 'Dibatalkan',
}

export const approvalActions: Record<ApprovalStatus, string> = {
  pending: 'membuat pengajuan',
  approved: 'menyetujui pengajuan Anda',
  rejected: 'menolak pengajuan Anda',
  cancelled: 'membatalkan pengajuan',
}

export const priorityLabels: Record<TaskPriority, string> = {
  low: 'Rendah',
  normal: 'Normal',
  high: 'Tinggi',
}

export function toDateTimeLocal(value: string | null): string {
  if (value === null) {
    return ''
  }
  const date = new Date(value)
  const offset = date.getTimezoneOffset() * 60000
  return new Date(date.getTime() - offset).toISOString().slice(0, 16)
}

export function fromDateTimeLocal(value: string): string | null {
  if (value === '') {
    return null
  }
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? null : date.toISOString()
}
