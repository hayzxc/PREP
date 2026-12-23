import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { updateEmployee, type UpdateEmployeeInput } from '@/api/endpoints'
import { hrisQueryKeys, queryKeys, useDivisions, useEmployeeMutations, useEmployees } from '@/api/queries'
import {
  employmentStatusSchema,
  type Division,
  type Employee,
  type EmploymentStatus,
  type Profile,
} from '@/api/schemas'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { employmentStatusLabels, formatCurrency, formatDate } from '@/lib/format'
import { toastInfo } from '@/stores/toast'
import { buildEmployeePatch, isMutation } from './employeePatch'
import { canRequestLeave, managesHr } from './permissions'

export function EmployeesPanel({ me }: { me: Profile }) {
  const canEdit = managesHr(me.role)
  const showSalary = managesHr(me.role)
  const showQuota = managesHr(me.role)
  const divisionFilter = me.role === 'head' && me.division_id !== null ? me.division_id : undefined
  const employees = useEmployees(true, divisionFilter)
  const divisions = useDivisions()
  const [editing, setEditing] = useState<Employee | null>(null)
  const [historyOf, setHistoryOf] = useState<Employee | null>(null)

  const divisionName = (divisionId: string | null) => {
    if (divisionId === null) {
      return '-'
    }
    return divisions.data?.find((division) => division.id === divisionId)?.name ?? 'Tidak dikenal'
  }

  return (
    <div className="space-y-4">
      {employees.isPending ? <p className="text-sm text-muted-foreground">Memuat daftar karyawan...</p> : null}
      {employees.isError ? <ErrorNotice error={employees.error} onRetry={() => void employees.refetch()} /> : null}
      {employees.data ? (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>NIK</TableHead>
              <TableHead>Nama</TableHead>
              <TableHead>Divisi</TableHead>
              <TableHead>Jabatan</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Bergabung</TableHead>
              {showSalary ? <TableHead>Gaji Pokok</TableHead> : null}
              {showSalary ? <TableHead>Tunjangan</TableHead> : null}
              {showQuota ? <TableHead>Jatah Cuti</TableHead> : null}
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {employees.data.length === 0 ? (
              <TableRow>
                <TableCell colSpan={7 + (showSalary ? 2 : 0) + (showQuota ? 1 : 0)} className="text-center text-muted-foreground">
                  Belum ada data karyawan.
                </TableCell>
              </TableRow>
            ) : (
              employees.data.map((employee) => (
                <TableRow key={employee.user_id}>
                  <TableCell>{employee.employee_code ?? '-'}</TableCell>
                  <TableCell className="font-medium">{employee.name}</TableCell>
                  <TableCell>{employee.division_name ?? divisionName(employee.division_id)}</TableCell>
                  <TableCell>{employee.job_title ?? '-'}</TableCell>
                  <TableCell>
                    <Badge variant={employee.employment_status === 'active' ? 'secondary' : 'outline'}>
                      {employmentStatusLabels[employee.employment_status]}
                    </Badge>
                  </TableCell>
                  <TableCell>{employee.joined_at ? formatDate(employee.joined_at) : '-'}</TableCell>
                  {showSalary ? (
                    <TableCell>
                      {employee.base_salary !== undefined && employee.base_salary !== null
                        ? formatCurrency(employee.base_salary)
                        : '-'}
                    </TableCell>
                  ) : null}
                  {showSalary ? (
                    <TableCell>
                      {employee.allowances !== undefined && employee.allowances !== null
                        ? formatCurrency(employee.allowances)
                        : '-'}
                    </TableCell>
                  ) : null}
                  {showQuota ? <TableCell>{quotaText(employee)}</TableCell> : null}
                  <TableCell className="text-right">
                    <div className="flex justify-end gap-1">
                      <Button
                        size="xs"
                        variant="outline"
                        onClick={() => {
                          setHistoryOf(employee)
                        }}
                      >
                        Mutasi
                      </Button>
                      {canEdit ? (
                        <Button
                          size="xs"
                          onClick={() => {
                            setEditing(employee)
                          }}
                        >
                          Ubah
                        </Button>
                      ) : null}
                    </div>
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      ) : null}

      {editing ? (
        <EditEmployeeDialog
          employee={editing}
          divisions={divisions.data ?? []}
          onClose={() => {
            setEditing(null)
          }}
        />
      ) : null}

      {historyOf ? (
        <MutationHistoryDialog
          employee={historyOf}
          divisionName={divisionName}
          onClose={() => {
            setHistoryOf(null)
          }}
        />
      ) : null}
    </div>
  )
}

const maxAnnualLeaveDays = 365

function annualLeaveQuota(employee: Employee): number | undefined {
  return canRequestLeave(employee.role) ? employee.annual_leave_days : undefined
}

function quotaText(employee: Employee): string {
  const quota = annualLeaveQuota(employee)
  return quota === undefined ? '-' : `${String(quota)} hari`
}

function parseNonNegativeInt(value: string): number | null {
  const trimmed = value.trim()
  if (trimmed === '') {
    return null
  }
  const parsed = Number(trimmed)
  if (!Number.isInteger(parsed) || parsed < 0) {
    return null
  }
  return parsed
}

function EditEmployeeDialog({
  employee,
  divisions,
  onClose,
}: {
  employee: Employee
  divisions: Division[]
  onClose: () => void
}) {
  const client = useQueryClient()
  const [employeeCode, setEmployeeCode] = useState(employee.employee_code ?? '')
  const [jobTitle, setJobTitle] = useState(employee.job_title ?? '')
  const [status, setStatus] = useState<EmploymentStatus>(employee.employment_status)
  const [divisionId, setDivisionId] = useState(employee.division_id ?? '')
  const [joinedAt, setJoinedAt] = useState(employee.joined_at ?? '')
  const [phone, setPhone] = useState(employee.phone ?? '')
  const [address, setAddress] = useState(employee.address ?? '')
  const [bankName, setBankName] = useState(employee.bank_name ?? '')
  const [bankAccount, setBankAccount] = useState(employee.bank_account ?? '')
  const [baseSalary, setBaseSalary] = useState(
    employee.base_salary !== undefined && employee.base_salary !== null ? String(employee.base_salary) : '',
  )
  const [allowances, setAllowances] = useState(
    employee.allowances !== undefined && employee.allowances !== null ? String(employee.allowances) : '',
  )
  const quota = annualLeaveQuota(employee)
  const [annualLeaveDays, setAnnualLeaveDays] = useState(String(quota ?? ''))
  const [mutationReason, setMutationReason] = useState('')
  const [effectiveDate, setEffectiveDate] = useState('')
  const [formError, setFormError] = useState<string | null>(null)

  const mutating = isMutation(employee, { divisionId, jobTitle })

  const mutation = useMutation({
    mutationFn: (input: UpdateEmployeeInput) => updateEmployee(employee.user_id, input),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['hris', 'employees'] })
      void client.invalidateQueries({ queryKey: hrisQueryKeys.summary })
      void client.invalidateQueries({ queryKey: hrisQueryKeys.leaveBalance })
      void client.invalidateQueries({ queryKey: queryKeys.users })
      toastInfo('Data karyawan diperbarui.')
      onClose()
    },
  })

  function handleSubmit(event: SubmitEvent) {
    event.preventDefault()
    const parsedSalary = parseNonNegativeInt(baseSalary)
    if (baseSalary.trim() !== '' && parsedSalary === null) {
      setFormError('Gaji pokok harus berupa bilangan bulat non-negatif.')
      return
    }
    const parsedAllowances = parseNonNegativeInt(allowances)
    if (allowances.trim() !== '' && parsedAllowances === null) {
      setFormError('Tunjangan harus berupa bilangan bulat non-negatif.')
      return
    }
    const parsedQuota = parseNonNegativeInt(annualLeaveDays)
    if (quota !== undefined && (parsedQuota === null || parsedQuota > maxAnnualLeaveDays)) {
      setFormError(`Jatah cuti harus berupa bilangan bulat 0 sampai ${String(maxAnnualLeaveDays)}.`)
      return
    }
    setFormError(null)
    const patch = buildEmployeePatch(employee, {
      employeeCode,
      jobTitle,
      status,
      divisionId,
      joinedAt,
      phone,
      address,
      bankName,
      bankAccount,
      baseSalary: parsedSalary,
      allowances: parsedAllowances,
      annualLeaveDays: quota === undefined ? undefined : (parsedQuota ?? undefined),
      mutationReason,
      effectiveDate,
    })
    if (Object.keys(patch).length === 0) {
      onClose()
      return
    }
    mutation.mutate(patch)
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Ubah data karyawan: {employee.name}</DialogTitle>
          <DialogDescription>Perbarui profil kepegawaian, komponen gaji, atau mutasi divisi.</DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <Label htmlFor="emp-code">NIK / Kode Karyawan</Label>
              <Input
                id="emp-code"
                value={employeeCode}
                onChange={(event) => {
                  setEmployeeCode(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-status">Status Kepegawaian</Label>
              <NativeSelect
                id="emp-status"
                value={status}
                onChange={(event) => {
                  const parsed = employmentStatusSchema.safeParse(event.target.value)
                  if (parsed.success) {
                    setStatus(parsed.data)
                  }
                }}
              >
                {employmentStatusSchema.options.map((option) => (
                  <NativeSelectOption key={option} value={option}>
                    {employmentStatusLabels[option]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-division">Divisi</Label>
              <NativeSelect
                id="emp-division"
                value={divisionId}
                onChange={(event) => {
                  setDivisionId(event.target.value)
                }}
              >
                <NativeSelectOption value="">Tanpa divisi</NativeSelectOption>
                {divisions.map((division) => (
                  <NativeSelectOption key={division.id} value={division.id}>
                    {division.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-job">Jabatan</Label>
              <Input
                id="emp-job"
                value={jobTitle}
                onChange={(event) => {
                  setJobTitle(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-joined">Tanggal Bergabung</Label>
              <Input
                id="emp-joined"
                type="date"
                value={joinedAt}
                onChange={(event) => {
                  setJoinedAt(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-phone">Telepon</Label>
              <Input
                id="emp-phone"
                value={phone}
                onChange={(event) => {
                  setPhone(event.target.value)
                }}
              />
            </div>
          </div>

          <div className="space-y-1">
            <Label htmlFor="emp-address">Alamat</Label>
            <Input
              id="emp-address"
              value={address}
              onChange={(event) => {
                setAddress(event.target.value)
              }}
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <Label htmlFor="emp-bank-name">Nama Bank</Label>
              <Input
                id="emp-bank-name"
                value={bankName}
                onChange={(event) => {
                  setBankName(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-bank-acc">Nomor Rekening</Label>
              <Input
                id="emp-bank-acc"
                value={bankAccount}
                onChange={(event) => {
                  setBankAccount(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-salary">Gaji Pokok (IDR)</Label>
              <Input
                id="emp-salary"
                inputMode="numeric"
                value={baseSalary}
                onChange={(event) => {
                  setBaseSalary(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="emp-allowances">Tunjangan Tetap (IDR)</Label>
              <Input
                id="emp-allowances"
                inputMode="numeric"
                value={allowances}
                onChange={(event) => {
                  setAllowances(event.target.value)
                }}
              />
            </div>
            {quota === undefined ? null : (
              <div className="space-y-1">
                <Label htmlFor="emp-quota">Jatah Cuti per Tahun (hari)</Label>
                <Input
                  id="emp-quota"
                  inputMode="numeric"
                  value={annualLeaveDays}
                  onChange={(event) => {
                    setAnnualLeaveDays(event.target.value)
                  }}
                />
              </div>
            )}
          </div>

          {mutating ? (
            <div className="grid gap-3 rounded-lg border p-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="emp-mut-date">Tanggal Efektif Mutasi</Label>
                <Input
                  id="emp-mut-date"
                  type="date"
                  value={effectiveDate}
                  onChange={(event) => {
                    setEffectiveDate(event.target.value)
                  }}
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="emp-mut-reason">Alasan Mutasi</Label>
                <Input
                  id="emp-mut-reason"
                  value={mutationReason}
                  onChange={(event) => {
                    setMutationReason(event.target.value)
                  }}
                />
              </div>
            </div>
          ) : null}

          {formError ? (
            <p role="alert" className="text-sm text-destructive">
              {formError}
            </p>
          ) : null}
          {mutation.isError ? <InlineError error={mutation.error} /> : null}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={mutation.isPending}>
              Simpan
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function MutationHistoryDialog({
  employee,
  divisionName,
  onClose,
}: {
  employee: Employee
  divisionName: (id: string | null) => string
  onClose: () => void
}) {
  const mutations = useEmployeeMutations(employee.user_id)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Riwayat Mutasi: {employee.name}</DialogTitle>
          <DialogDescription>Catatan perpindahan divisi dan perubahan jabatan.</DialogDescription>
        </DialogHeader>
        {mutations.isPending ? <p className="text-sm text-muted-foreground">Memuat riwayat...</p> : null}
        {mutations.isError ? <ErrorNotice error={mutations.error} onRetry={() => void mutations.refetch()} /> : null}
        {mutations.data?.length === 0 ? (
          <p className="text-sm text-muted-foreground">Belum ada riwayat mutasi.</p>
        ) : null}
        {(mutations.data?.length ?? 0) > 0 ? (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Tanggal Efektif</TableHead>
                <TableHead>Divisi Asal</TableHead>
                <TableHead>Divisi Tujuan</TableHead>
                <TableHead>Jabatan Asal</TableHead>
                <TableHead>Jabatan Tujuan</TableHead>
                <TableHead>Alasan</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {(mutations.data ?? []).map((item) => (
                <TableRow key={item.id}>
                  <TableCell>{formatDate(item.effective_date)}</TableCell>
                  <TableCell>{divisionName(item.from_division_id)}</TableCell>
                  <TableCell>{divisionName(item.to_division_id)}</TableCell>
                  <TableCell>{item.from_job_title ?? '-'}</TableCell>
                  <TableCell>{item.to_job_title ?? '-'}</TableCell>
                  <TableCell>{item.reason ?? '-'}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        ) : null}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            Tutup
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
