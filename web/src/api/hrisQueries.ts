import { useQuery } from '@tanstack/react-query'
import {
  getHrisSummary,
  getLeaveBalance,
  getMyEmployeeProfile,
  getMyPayslip,
  getPayrollPeriod,
  getTodayAttendance,
  listAttendance,
  listEmployeeMutations,
  listEmployees,
  listLeaves,
  listMyPayslips,
  listPayrollPeriods,
  type AttendanceScope,
  type LeaveScope,
} from './hrisEndpoints'

export const hrisQueryKeys = {
  all: ['hris'] as const,
  myProfile: ['hris', 'employees', 'me'] as const,
  employees: (divisionId?: string) => ['hris', 'employees', divisionId ?? 'all'] as const,
  mutations: (userId: string) => ['hris', 'employees', userId, 'mutations'] as const,
  todayAttendance: ['hris', 'attendance', 'today'] as const,
  attendance: (scope: AttendanceScope, month?: string) => ['hris', 'attendance', scope, month ?? 'all'] as const,
  summary: ['hris', 'summary'] as const,
  allLeaves: ['hris', 'leaves'] as const,
  leaveBalance: ['hris', 'leaves', 'balance'] as const,
  leaves: (scope: LeaveScope) => ['hris', 'leaves', scope] as const,
  payrolls: ['hris', 'payrolls'] as const,
  payroll: (periodId: string) => ['hris', 'payrolls', periodId] as const,
  myPayslips: ['hris', 'payslips', 'me'] as const,
  myPayslip: (payslipId: string) => ['hris', 'payslips', 'me', payslipId] as const,
}

export function useMyEmployeeProfile() {
  return useQuery({
    queryKey: hrisQueryKeys.myProfile,
    queryFn: getMyEmployeeProfile,
  })
}

export function useEmployees(enabled: boolean, divisionId?: string) {
  return useQuery({
    queryKey: hrisQueryKeys.employees(divisionId),
    queryFn: () => listEmployees(divisionId),
    enabled,
  })
}

export function useEmployeeMutations(userId: string | null) {
  return useQuery({
    queryKey: hrisQueryKeys.mutations(userId ?? ''),
    queryFn: () => listEmployeeMutations(userId ?? ''),
    enabled: userId !== null,
  })
}

export function useTodayAttendance() {
  return useQuery({
    queryKey: hrisQueryKeys.todayAttendance,
    queryFn: getTodayAttendance,
  })
}

export function useAttendanceList(scope: AttendanceScope, month?: string, enabled = true) {
  return useQuery({
    queryKey: hrisQueryKeys.attendance(scope, month),
    queryFn: () => listAttendance(scope, month),
    enabled,
  })
}

export function useHrisSummary() {
  return useQuery({ queryKey: hrisQueryKeys.summary, queryFn: getHrisSummary })
}

export function useLeaveBalance() {
  return useQuery({ queryKey: hrisQueryKeys.leaveBalance, queryFn: getLeaveBalance })
}

export function useLeaves(scope: LeaveScope, enabled = true) {
  return useQuery({
    queryKey: hrisQueryKeys.leaves(scope),
    queryFn: () => listLeaves(scope),
    enabled,
  })
}

export function usePayrollPeriods(enabled: boolean) {
  return useQuery({
    queryKey: hrisQueryKeys.payrolls,
    queryFn: listPayrollPeriods,
    enabled,
  })
}

export function usePayrollPeriod(periodId: string | null, enabled: boolean) {
  return useQuery({
    queryKey: hrisQueryKeys.payroll(periodId ?? ''),
    queryFn: () => getPayrollPeriod(periodId ?? ''),
    enabled: enabled && periodId !== null,
  })
}

export function useMyPayslips() {
  return useQuery({
    queryKey: hrisQueryKeys.myPayslips,
    queryFn: listMyPayslips,
  })
}

export function useMyPayslip(payslipId: string | null) {
  return useQuery({
    queryKey: hrisQueryKeys.myPayslip(payslipId ?? ''),
    queryFn: () => getMyPayslip(payslipId ?? ''),
    enabled: payslipId !== null,
  })
}
