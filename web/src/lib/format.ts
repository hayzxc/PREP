import type { Role, TaskPriority, TaskStatus } from '@/api/schemas'

const dateTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
const timeOnly = new Intl.DateTimeFormat('id-ID', { timeStyle: 'short' })

export function formatDateTime(value: string): string {
  return dateTime.format(new Date(value))
}

export function formatTime(value: string): string {
  return timeOnly.format(new Date(value))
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
  head: 'Kepala divisi',
  staff: 'Staff',
}

export const statusLabels: Record<TaskStatus, string> = {
  assigned: 'Ditugaskan',
  in_progress: 'Dikerjakan',
  review: 'Ditinjau',
  done: 'Selesai',
  cancelled: 'Dibatalkan',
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
