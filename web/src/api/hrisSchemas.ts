import { z } from 'zod'

const id = z.uuid()
const timestamp = z.iso.datetime({ offset: true })
const date = z.iso.date()
const yearMonth = z.string().regex(/^\d{4}-\d{2}$/)
const money = z.number().int().nonnegative()

function list<T extends z.ZodType>(item: T) {
  return z
    .array(item)
    .nullable()
    .transform((items) => items ?? [])
}

export const employmentStatusSchema = z.enum(['active', 'probation', 'resigned', 'terminated'])
export type EmploymentStatus = z.infer<typeof employmentStatusSchema>

export const employeeRoleSchema = z.enum(['admin', 'hr', 'head', 'staff'])

export const employeeSchema = z.object({
  user_id: id,
  name: z.string(),
  email: z.string().optional(),
  role: employeeRoleSchema,
  division_id: id.nullable(),
  division_name: z.string().nullable().optional(),
  employee_code: z.string().nullable(),
  job_title: z.string().nullable(),
  employment_status: employmentStatusSchema,
  joined_at: date.nullable(),
  phone: z.string().nullable(),
  address: z.string().nullable(),
  bank_name: z.string().nullable().optional(),
  bank_account: z.string().nullable().optional(),
  base_salary: money.nullable().optional(),
  allowances: money.nullable().optional(),
  annual_leave_days: z.number().int().nonnegative().optional(),
  updated_at: timestamp,
})
export type Employee = z.infer<typeof employeeSchema>
export const employeeListSchema = z.object({ items: list(employeeSchema) })

export const employeeMutationSchema = z.object({
  id,
  user_id: id,
  from_division_id: id.nullable(),
  to_division_id: id.nullable(),
  from_job_title: z.string().nullable(),
  to_job_title: z.string().nullable(),
  effective_date: date,
  reason: z.string().nullable(),
  created_by: id,
  created_at: timestamp,
})
export type EmployeeMutation = z.infer<typeof employeeMutationSchema>
export const employeeMutationListSchema = z.object({ items: list(employeeMutationSchema) })

export const attendanceStatusSchema = z.enum(['present', 'late', 'absent', 'leave'])
export type AttendanceStatus = z.infer<typeof attendanceStatusSchema>

export const attendanceRecordSchema = z.object({
  id,
  user_id: id,
  user_name: z.string().optional(),
  date,
  clock_in_at: timestamp.nullable(),
  clock_out_at: timestamp.nullable(),
  status: attendanceStatusSchema,
  note: z.string().nullable(),
})
export type AttendanceRecord = z.infer<typeof attendanceRecordSchema>
export const attendanceListSchema = z.object({ items: list(attendanceRecordSchema) })

export const todayAttendanceSchema = z.object({
  date,
  record: attendanceRecordSchema.nullable(),
})
export type TodayAttendance = z.infer<typeof todayAttendanceSchema>

export const leaveTypeSchema = z.enum(['annual', 'sick', 'other'])
export type LeaveType = z.infer<typeof leaveTypeSchema>

export const leaveStatusSchema = z.enum(['pending', 'approved', 'rejected', 'cancelled'])
export type LeaveStatus = z.infer<typeof leaveStatusSchema>

export const leaveRequestSchema = z.object({
  id,
  user_id: id,
  user_name: z.string(),
  division_id: id.nullable(),
  approval_id: id.nullable(),
  approver_id: id.nullable(),
  approver_division_id: id.nullable(),
  leave_type: leaveTypeSchema,
  start_date: date,
  end_date: date,
  days_count: z.number().int().positive(),
  reason: z.string(),
  status: leaveStatusSchema,
  reviewed_by: id.nullable(),
  reviewed_at: timestamp.nullable(),
  review_note: z.string().nullable(),
  created_at: timestamp,
})
export type LeaveRequest = z.infer<typeof leaveRequestSchema>
export const leaveRequestListSchema = z.object({ items: list(leaveRequestSchema) })

export const leaveBalanceSchema = z.object({
  year: z.number().int(),
  total_days: z.number().int().nonnegative(),
  used_days: z.number().int().nonnegative(),
  remaining_days: z.number().int().nonnegative(),
})
export type LeaveBalance = z.infer<typeof leaveBalanceSchema>

export const hrisSummarySchema = z.object({
  date,
  active_employees: z.number().int().nonnegative(),
  absent_today: list(
    z.object({
      user_id: id,
      user_name: z.string(),
      division_name: z.string().nullable(),
      leave_type: leaveTypeSchema,
      end_date: date,
    }),
  ),
})
export type HrisSummary = z.infer<typeof hrisSummarySchema>

export const avatarResultSchema = z.object({ avatar_id: id.nullable() })

export const payrollStatusSchema = z.enum(['draft', 'finalized'])
export type PayrollStatus = z.infer<typeof payrollStatusSchema>

export const payrollPeriodSchema = z.object({
  id,
  period_month: yearMonth,
  status: payrollStatusSchema,
  total_gross: money,
  total_net: money,
  item_count: z.number().int().nonnegative(),
  finalized_by: id.nullable(),
  finalized_at: timestamp.nullable(),
  created_at: timestamp,
})
export type PayrollPeriod = z.infer<typeof payrollPeriodSchema>
export const payrollPeriodListSchema = z.object({ items: list(payrollPeriodSchema) })

export const payrollItemSchema = z.object({
  id,
  period_id: id,
  user_id: id,
  user_name: z.string().optional(),
  division_name: z.string().nullable().optional(),
  employee_code: z.string().nullable().optional(),
  job_title: z.string().nullable().optional(),
  base_salary: money,
  allowances: money,
  overtime_pay: money,
  deductions: money,
  net_salary: money,
  note: z.string().nullable(),
  updated_at: timestamp,
})
export type PayrollItem = z.infer<typeof payrollItemSchema>

export const payrollPeriodDetailSchema = payrollPeriodSchema.extend({
  items: list(payrollItemSchema),
})
export type PayrollPeriodDetail = z.infer<typeof payrollPeriodDetailSchema>

export const payslipSchema = z.object({
  id,
  period_id: id,
  period_month: yearMonth,
  user_id: id,
  employee_name: z.string(),
  employee_code: z.string().nullable(),
  job_title: z.string().nullable(),
  division_name: z.string().nullable(),
  bank_name: z.string().nullable(),
  bank_account: z.string().nullable(),
  base_salary: money,
  allowances: money,
  overtime_pay: money,
  deductions: money,
  net_salary: money,
  note: z.string().nullable(),
  finalized_at: timestamp,
})
export type Payslip = z.infer<typeof payslipSchema>
export const payslipListSchema = z.object({ items: list(payslipSchema) })
