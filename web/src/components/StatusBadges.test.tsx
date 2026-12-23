import { render } from '@testing-library/react'
import type { ReactElement } from 'react'
import { expect, it } from 'vitest'
import {
  approvalStatusSchema,
  attendanceStatusSchema,
  employmentStatusSchema,
  leaveTypeSchema,
  payrollStatusSchema,
  taskStatusSchema,
} from '@/api/schemas'
import {
  approvalStatusLabels,
  attendanceStatusLabels,
  employmentStatusLabels,
  leaveTypeLabels,
  payrollStatusLabels,
  statusLabels,
} from '@/lib/format'
import {
  AccessBadge,
  AccountStatusBadge,
  ApprovalStatusBadge,
  AttendanceStatusBadge,
  EmploymentStatusBadge,
  LeaveTypeBadge,
  OverdueBadge,
  PayrollStatusBadge,
  TaskStatusBadge,
} from './StatusBadges'

const cases: [string, ReactElement][] = [
  ...taskStatusSchema.options.map((status): [string, ReactElement] => [statusLabels[status], <TaskStatusBadge status={status} />]),
  ...approvalStatusSchema.options.map((status): [string, ReactElement] => [
    approvalStatusLabels[status],
    <ApprovalStatusBadge status={status} />,
  ]),
  ...employmentStatusSchema.options.map((status): [string, ReactElement] => [
    employmentStatusLabels[status],
    <EmploymentStatusBadge status={status} />,
  ]),
  ...attendanceStatusSchema.options.map((status): [string, ReactElement] => [
    attendanceStatusLabels[status],
    <AttendanceStatusBadge status={status} />,
  ]),
  ...payrollStatusSchema.options.map((status): [string, ReactElement] => [
    payrollStatusLabels[status],
    <PayrollStatusBadge status={status} />,
  ]),
  ...leaveTypeSchema.options.map((type): [string, ReactElement] => [leaveTypeLabels[type], <LeaveTypeBadge type={type} />]),
  ['Terlambat', <OverdueBadge />],
  ['Aktif', <AccountStatusBadge active />],
  ['Nonaktif', <AccountStatusBadge active={false} />],
  ['Bisa diakses', <AccessBadge revoked={false} />],
  ['Akses dicabut', <AccessBadge revoked />],
]

it.each(cases)('UI-10: status %s ditampilkan dengan ikon dan teks', (label, badge) => {
  const { container } = render(badge)
  expect(container.textContent).toBe(label)
  expect(container.querySelectorAll('svg')).toHaveLength(1)
})

it('UI-10: halaman hanya menampilkan status lewat StatusBadges', () => {
  const pages = import.meta.glob<string>(['../features/**/*.tsx'], { query: '?raw', import: 'default', eager: true })
  expect(Object.keys(pages).length).toBeGreaterThan(30)
  expect(Object.keys(pages).filter((path) => pages[path]?.includes("ui/badge'"))).toEqual([])
})
