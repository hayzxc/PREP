import { useMutation, useQueryClient } from '@tanstack/react-query'
import { HistoryIcon, PencilIcon } from 'lucide-react'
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
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { PersonCell } from '@/components/PersonCell'
import { RowActions, type RowAction } from '@/components/RowActions'
import { EmploymentStatusBadge } from '@/components/StatusBadges'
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
import { employmentStatusLabels, formatDate } from '@/lib/format'
import { toastInfo } from '@/stores/toast'
import { buildEmployeePatch, isMutation } from './employeePatch'
import { amountText } from './employeeText'
import { MutationTable } from './MutationTable'
import { canRequestLeave, managesHr } from './permissions'

const privateColumns: Column<Employee>[] = [
  { header: 'Gaji Pokok', cell: (employee) => amountText(employee.base_salary), kind: 'number' },
  { header: 'Tunjangan', cell: (employee) => amountText(employee.allowances), kind: 'number' },
  { header: 'Jatah Cuti', cell: quotaText, kind: 'number' },
]

function matches(employee: Employee, search: string): boolean {
  const wanted = search.trim().toLowerCase()
  return [employee.name, employee.employee_code ?? ''].some((text) => text.toLowerCase().includes(wanted))
}

export function EmployeesPanel({ me }: { me: Profile }) {
  const canEdit = managesHr(me.role)
  const divisionFilter = me.role === 'head' && me.division_id !== null ? me.division_id : undefined
  const employees = useEmployees(true, divisionFilter)
  const divisions = useDivisions()
  const [search, setSearch] = useState('')
  const [editing, setEditing] = useState<Employee | null>(null)
  const [historyOf, setHistoryOf] = useState<Employee | null>(null)

  const divisionName = (divisionId: string | null) => {
    if (divisionId === null) {
      return '-'
    }
    return divisions.data?.find((division) => division.id === divisionId)?.name ?? 'Tidak dikenal'
  }

  const columns: Column<Employee>[] = [
    { header: 'Nama', cell: (employee) => <PersonCell userId={employee.user_id} name={employee.name} />, kind: 'lead' },
    { header: 'NIK', cell: (employee) => employee.employee_code ?? '-' },
    { header: 'Divisi', cell: (employee) => employee.division_name ?? divisionName(employee.division_id) },
    { header: 'Jabatan', cell: (employee) => employee.job_title ?? '-' },
    { header: 'Status', cell: (employee) => <EmploymentStatusBadge status={employee.employment_status} /> },
    { header: 'Bergabung', cell: (employee) => (employee.joined_at ? formatDate(employee.joined_at) : '-') },
    ...(canEdit ? privateColumns : []),
  ]

  function actionsFor(employee: Employee): RowAction[] {
    const history: RowAction = {
      label: 'Riwayat mutasi',
      icon: HistoryIcon,
      onSelect: () => {
        setHistoryOf(employee)
      },
    }
    const edit: RowAction = {
      label: 'Ubah data',
      icon: PencilIcon,
      onSelect: () => {
        setEditing(employee)
      },
    }
    return canEdit ? [edit, history] : [history]
  }

  return (
    <div className="space-y-4">
      {employees.isPending ? <p className="text-sm text-muted-foreground">Memuat daftar karyawan...</p> : null}
      {employees.isError ? <ErrorNotice error={employees.error} onRetry={() => void employees.refetch()} /> : null}
      {employees.data ? (
        <>
          <Input
            type="search"
            aria-label="Cari nama atau NIK"
            placeholder="Cari nama atau NIK"
            className="sm:max-w-xs"
            value={search}
            onChange={(event) => {
              setSearch(event.target.value)
            }}
          />
          <DataTable
            label="Data karyawan"
            columns={columns}
            rows={employees.data.filter((employee) => matches(employee, search))}
            rowKey={(employee) => employee.user_id}
            actions={(employee) => <RowActions name={employee.name} actions={actionsFor(employee)} />}
            empty={search.trim() === '' ? 'Belum ada data karyawan.' : `Tidak ada karyawan dengan nama atau NIK "${search.trim()}".`}
          />
        </>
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
                className="w-full"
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
                className="w-full"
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
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>Riwayat Mutasi: {employee.name}</DialogTitle>
          <DialogDescription>Catatan perpindahan divisi dan perubahan jabatan.</DialogDescription>
        </DialogHeader>
        {mutations.isPending ? <p className="text-sm text-muted-foreground">Memuat riwayat...</p> : null}
        {mutations.isError ? <ErrorNotice error={mutations.error} onRetry={() => void mutations.refetch()} /> : null}
        {mutations.data ? <MutationTable mutations={mutations.data} divisionName={divisionName} /> : null}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            Tutup
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
