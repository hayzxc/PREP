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
]

it.each(cases)('UI-10: status %s ditampilkan dengan ikon dan teks', (label, badge) => {
  const { container } = render(badge)
  expect(container.textContent).toBe(label)
  expect(container.querySelectorAll('svg')).toHaveLength(1)
})
