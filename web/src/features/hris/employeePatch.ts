import type { UpdateEmployeeInput } from '@/api/endpoints'
import type { Employee, EmploymentStatus } from '@/api/schemas'

export interface EmployeeFormValues {
  employeeCode: string
  jobTitle: string
  status: EmploymentStatus
  divisionId: string
  joinedAt: string
  phone: string
  address: string
  bankName: string
  bankAccount: string
  baseSalary: number | null
  allowances: number | null
  annualLeaveDays: number | undefined
  mutationReason: string
  effectiveDate: string
}

function textOrNull(value: string | null | undefined): string | null {
  const trimmed = value?.trim() ?? ''
  return trimmed === '' ? null : trimmed
}

export function isMutation(original: Employee, values: Pick<EmployeeFormValues, 'divisionId' | 'jobTitle'>): boolean {
  return (
    textOrNull(values.divisionId) !== original.division_id || textOrNull(values.jobTitle) !== textOrNull(original.job_title)
  )
}

export function buildEmployeePatch(original: Employee, values: EmployeeFormValues): UpdateEmployeeInput {
  const patch: UpdateEmployeeInput = {}
  const texts = [
    ['employee_code', values.employeeCode],
    ['job_title', values.jobTitle],
    ['division_id', values.divisionId],
    ['joined_at', values.joinedAt],
    ['phone', values.phone],
    ['address', values.address],
    ['bank_name', values.bankName],
    ['bank_account', values.bankAccount],
  ] as const
  for (const [field, value] of texts) {
    const next = textOrNull(value)
    if (next !== textOrNull(original[field])) {
      patch[field] = next
    }
  }
  if (values.status !== original.employment_status) {
    patch.employment_status = values.status
  }
  if (values.baseSalary !== (original.base_salary ?? null)) {
    patch.base_salary = values.baseSalary
  }
  if (values.allowances !== (original.allowances ?? null)) {
    patch.allowances = values.allowances
  }
  if (values.annualLeaveDays !== undefined && values.annualLeaveDays !== original.annual_leave_days) {
    patch.annual_leave_days = values.annualLeaveDays
  }
  if (isMutation(original, values)) {
    const reason = textOrNull(values.mutationReason)
    if (reason !== null) {
      patch.mutation_reason = reason
    }
    if (values.effectiveDate !== '') {
      patch.effective_date = values.effectiveDate
    }
  }
  return patch
}
