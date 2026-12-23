import {
  BanIcon,
  BriefcaseIcon,
  CalendarOffIcon,
  CircleAlertIcon,
  CircleCheckIcon,
  CircleDotIcon,
  CircleXIcon,
  ClockIcon,
  EyeIcon,
  LockIcon,
  LogOutIcon,
  PencilLineIcon,
  ThermometerIcon,
  TreePalmIcon,
  UserXIcon,
  type LucideIcon,
} from 'lucide-react'
import type { ComponentProps } from 'react'
import type { ApprovalStatus, AttendanceStatus, EmploymentStatus, LeaveType, PayrollStatus, TaskStatus } from '@/api/schemas'
import { Badge } from '@/components/ui/badge'
import {
  approvalStatusLabels,
  attendanceStatusLabels,
  employmentStatusLabels,
  leaveTypeLabels,
  payrollStatusLabels,
  statusLabels,
} from '@/lib/format'

interface Look {
  variant: ComponentProps<typeof Badge>['variant']
  icon: LucideIcon
}

const taskLooks: Record<TaskStatus, Look> = {
  assigned: { variant: 'secondary', icon: ClockIcon },
  in_progress: { variant: 'info', icon: CircleDotIcon },
  review: { variant: 'warning', icon: EyeIcon },
  done: { variant: 'success', icon: CircleCheckIcon },
  cancelled: { variant: 'secondary', icon: BanIcon },
}

const approvalLooks: Record<ApprovalStatus, Look> = {
  pending: { variant: 'warning', icon: ClockIcon },
  approved: { variant: 'success', icon: CircleCheckIcon },
  rejected: { variant: 'destructive', icon: CircleXIcon },
  cancelled: { variant: 'secondary', icon: BanIcon },
}

const employmentLooks: Record<EmploymentStatus, Look> = {
  active: { variant: 'success', icon: CircleCheckIcon },
  probation: { variant: 'warning', icon: ClockIcon },
  resigned: { variant: 'secondary', icon: LogOutIcon },
  terminated: { variant: 'destructive', icon: UserXIcon },
}

const attendanceLooks: Record<AttendanceStatus, Look> = {
  present: { variant: 'success', icon: CircleCheckIcon },
  late: { variant: 'warning', icon: ClockIcon },
  absent: { variant: 'destructive', icon: CircleXIcon },
  leave: { variant: 'info', icon: CalendarOffIcon },
}

const payrollLooks: Record<PayrollStatus, Look> = {
  draft: { variant: 'warning', icon: PencilLineIcon },
  finalized: { variant: 'success', icon: CircleCheckIcon },
}

const leaveLooks: Record<LeaveType, Look> = {
  annual: { variant: 'info', icon: TreePalmIcon },
  sick: { variant: 'warning', icon: ThermometerIcon },
  other: { variant: 'secondary', icon: BriefcaseIcon },
}

function StatusBadge({ look: { variant, icon: Icon }, label }: { look: Look; label: string }) {
  return (
    <Badge variant={variant}>
      <Icon aria-hidden />
      {label}
    </Badge>
  )
}

export function TaskStatusBadge({ status, count }: { status: TaskStatus; count?: number }) {
  const label = statusLabels[status]
  return <StatusBadge look={taskLooks[status]} label={count === undefined ? label : `${String(count)} ${label}`} />
}

export function ApprovalStatusBadge({ status }: { status: ApprovalStatus }) {
  return <StatusBadge look={approvalLooks[status]} label={approvalStatusLabels[status]} />
}

export function EmploymentStatusBadge({ status }: { status: EmploymentStatus }) {
  return <StatusBadge look={employmentLooks[status]} label={employmentStatusLabels[status]} />
}

export function AttendanceStatusBadge({ status }: { status: AttendanceStatus }) {
  return <StatusBadge look={attendanceLooks[status]} label={attendanceStatusLabels[status]} />
}

export function PayrollStatusBadge({ status }: { status: PayrollStatus }) {
  return <StatusBadge look={payrollLooks[status]} label={payrollStatusLabels[status]} />
}

export function LeaveTypeBadge({ type }: { type: LeaveType }) {
  return <StatusBadge look={leaveLooks[type]} label={leaveTypeLabels[type]} />
}

export function OverdueBadge() {
  return <StatusBadge look={{ variant: 'destructive', icon: CircleAlertIcon }} label="Terlambat" />
}

export function AccountStatusBadge({ active }: { active: boolean }) {
  return active ? (
    <StatusBadge look={{ variant: 'success', icon: CircleCheckIcon }} label="Aktif" />
  ) : (
    <StatusBadge look={{ variant: 'destructive', icon: UserXIcon }} label="Nonaktif" />
  )
}

export function AccessBadge({ revoked }: { revoked: boolean }) {
  return revoked ? (
    <StatusBadge look={{ variant: 'destructive', icon: LockIcon }} label="Akses dicabut" />
  ) : (
    <StatusBadge look={{ variant: 'success', icon: CircleCheckIcon }} label="Bisa diakses" />
  )
}
