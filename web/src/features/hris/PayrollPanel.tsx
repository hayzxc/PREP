import { useMutation, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PlusIcon } from 'lucide-react'
import { useState, type SubmitEvent } from 'react'
import {
  createPayrollPeriod,
  finalizePayrollPeriod,
  updatePayrollItem,
  type UpdatePayrollItemInput,
} from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { hrisQueryKeys, usePayrollPeriod, usePayrollPeriods } from '@/api/queries'
import type { PayrollItem } from '@/api/schemas'
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { PersonCell } from '@/components/PersonCell'
import { RowActions } from '@/components/RowActions'
import { PayrollStatusBadge } from '@/components/StatusBadges'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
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
import { Textarea } from '@/components/ui/textarea'
import { formatCurrency, formatDateTime, formatMonth } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'
import { PeriodList } from './PeriodList'

function nameOf(item: PayrollItem): string {
  return item.user_name ?? item.user_id
}

const itemColumns: Column<PayrollItem>[] = [
  { header: 'Karyawan', cell: (item) => <PersonCell userId={item.user_id} name={nameOf(item)} />, kind: 'lead' },
  { header: 'Divisi', cell: (item) => item.division_name ?? '-' },
  { header: 'Gaji Pokok', cell: (item) => formatCurrency(item.base_salary), kind: 'number' },
  { header: 'Tunjangan', cell: (item) => formatCurrency(item.allowances), kind: 'number' },
  { header: 'Lembur', cell: (item) => formatCurrency(item.overtime_pay), kind: 'number' },
  { header: 'Potongan', cell: (item) => formatCurrency(item.deductions), kind: 'number' },
  {
    header: 'Gaji Bersih',
    cell: (item) => <span className="font-semibold">{formatCurrency(item.net_salary)}</span>,
    kind: 'number',
  },
]

export function PayrollPanel() {
  const client = useQueryClient()
  const periods = usePayrollPeriods(true)
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const [editingItem, setEditingItem] = useState<PayrollItem | null>(null)
  const [confirmFinalize, setConfirmFinalize] = useState(false)

  const effectiveId = selectedId ?? periods.data?.[0]?.id ?? null
  const detail = usePayrollPeriod(effectiveId, true)

  const finalizeMutation = useMutation({
    mutationFn: (periodId: string) => finalizePayrollPeriod(periodId),
    onSuccess: () => {
      setConfirmFinalize(false)
      void client.invalidateQueries({ queryKey: hrisQueryKeys.payrolls })
      if (effectiveId) {
        void client.invalidateQueries({ queryKey: hrisQueryKeys.payroll(effectiveId) })
      }
      toastInfo('Payroll periode berhasil difinalisasi.')
    },
    onError: (error) => {
      toastError(describeError(error))
    },
  })

  if (periods.isPending) {
    return <p className="text-sm text-muted-foreground">Memuat daftar periode payroll...</p>
  }

  if (periods.isError) {
    return <ErrorNotice error={periods.error} onRetry={() => void periods.refetch()} />
  }

  return (
    <div className="grid items-start gap-3 lg:grid-cols-[16rem_minmax(0,1fr)]">
      <PeriodList
        title="Periode payroll"
        action={
          <Button
            size="xs"
            onClick={() => {
              setCreating(true)
            }}
          >
            <PlusIcon />
            Buat periode
          </Button>
        }
        periods={periods.data}
        selectedId={effectiveId}
        onSelect={setSelectedId}
        empty="Belum ada periode payroll."
        hint={(period) => `${String(period.item_count)} karyawan`}
      >
        {(period) => <PayrollStatusBadge status={period.status} />}
      </PeriodList>

      <div>
        {detail.isError ? <ErrorNotice error={detail.error} onRetry={() => void detail.refetch()} /> : null}
        {detail.data ? (
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
              <div>
                <div className="flex items-center gap-2">
                  <CardTitle className="text-base">Payroll {formatMonth(detail.data.period_month)}</CardTitle>
                  <PayrollStatusBadge status={detail.data.status} />
                </div>
                <p className="mt-1 text-xs text-muted-foreground">
                  Total Kotor: {formatCurrency(detail.data.total_gross)} · Total Bersih:{' '}
                  {formatCurrency(detail.data.total_net)}
                  {detail.data.finalized_at ? ` · Difinalisasi ${formatDateTime(detail.data.finalized_at)}` : ''}
                </p>
              </div>
              {detail.data.status === 'draft' ? (
                <Button
                  size="sm"
                  onClick={() => {
                    setConfirmFinalize(true)
                  }}
                >
                  Finalisasi payroll
                </Button>
              ) : null}
            </CardHeader>
            <CardContent>
              <DataTable
                label={`Rincian payroll ${formatMonth(detail.data.period_month)}`}
                columns={itemColumns}
                rows={detail.data.items}
                rowKey={(item) => item.id}
                actions={
                  detail.data.status === 'draft'
                    ? (item) => (
                        <RowActions
                          name={nameOf(item)}
                          actions={[
                            {
                              label: 'Ubah',
                              icon: PencilIcon,
                              onSelect: () => {
                                setEditingItem(item)
                              },
                            },
                          ]}
                        />
                      )
                    : undefined
                }
                empty="Tidak ada karyawan di periode ini."
              />
            </CardContent>
          </Card>
        ) : null}
      </div>

      {creating ? (
        <CreatePayrollPeriodDialog
          onClose={() => {
            setCreating(false)
          }}
          onCreated={(periodId) => {
            setCreating(false)
            setSelectedId(periodId)
            void client.invalidateQueries({ queryKey: hrisQueryKeys.payrolls })
          }}
        />
      ) : null}

      {editingItem && detail.data ? (
        <EditPayrollItemDialog
          periodId={detail.data.id}
          item={editingItem}
          onClose={() => {
            setEditingItem(null)
          }}
          onSaved={() => {
            setEditingItem(null)
            void client.invalidateQueries({ queryKey: hrisQueryKeys.payrolls })
            void client.invalidateQueries({ queryKey: hrisQueryKeys.payroll(detail.data.id) })
          }}
        />
      ) : null}

      {confirmFinalize && detail.data ? (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) {
              setConfirmFinalize(false)
            }
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Finalisasi payroll {formatMonth(detail.data.period_month)}?</DialogTitle>
              <DialogDescription>
                Setelah difinalisasi, item payroll tidak dapat diubah lagi dan slip gaji akan tersedia untuk setiap karyawan.
              </DialogDescription>
            </DialogHeader>
            {finalizeMutation.isError ? <InlineError error={finalizeMutation.error} /> : null}
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  setConfirmFinalize(false)
                }}
              >
                Batal
              </Button>
              <Button
                disabled={finalizeMutation.isPending}
                onClick={() => {
                  finalizeMutation.mutate(detail.data.id)
                }}
              >
                Finalisasi
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ) : null}
    </div>
  )
}

function CreatePayrollPeriodDialog({
  onClose,
  onCreated,
}: {
  onClose: () => void
  onCreated: (periodId: string) => void
}) {
  const [periodMonth, setPeriodMonth] = useState('')
  const [formError, setFormError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: () => createPayrollPeriod(periodMonth),
    onSuccess: (created) => {
      toastInfo('Periode payroll dibuat.')
      onCreated(created.id)
    },
  })

  function handleSubmit(event: SubmitEvent) {
    event.preventDefault()
    if (!/^\d{4}-\d{2}$/.test(periodMonth)) {
      setFormError('Pilih bulan dan tahun periode (YYYY-MM).')
      return
    }
    setFormError(null)
    mutation.mutate()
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
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Buat periode payroll</DialogTitle>
          <DialogDescription>Sistem akan membuat draf payroll untuk seluruh karyawan aktif.</DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-3">
          <div className="space-y-1">
            <Label htmlFor="payroll-month">Bulan periode</Label>
            <Input
              id="payroll-month"
              type="month"
              value={periodMonth}
              onChange={(event) => {
                setPeriodMonth(event.target.value)
              }}
            />
          </div>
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
              Buat draf
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function parseAmount(value: string): number | null {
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

function EditPayrollItemDialog({
  periodId,
  item,
  onClose,
  onSaved,
}: {
  periodId: string
  item: PayrollItem
  onClose: () => void
  onSaved: () => void
}) {
  const [baseSalary, setBaseSalary] = useState(String(item.base_salary))
  const [allowances, setAllowances] = useState(String(item.allowances))
  const [overtimePay, setOvertimePay] = useState(String(item.overtime_pay))
  const [deductions, setDeductions] = useState(String(item.deductions))
  const [note, setNote] = useState(item.note ?? '')
  const [formError, setFormError] = useState<string | null>(null)

  const mutation = useMutation({
    mutationFn: (input: UpdatePayrollItemInput) => updatePayrollItem(periodId, item.id, input),
    onSuccess: () => {
      toastInfo('Item payroll diperbarui.')
      onSaved()
    },
  })

  function handleSubmit(event: SubmitEvent) {
    event.preventDefault()
    const base = parseAmount(baseSalary)
    const allow = parseAmount(allowances)
    const overtime = parseAmount(overtimePay)
    const deduct = parseAmount(deductions)
    if (base === null || allow === null || overtime === null || deduct === null) {
      setFormError('Semua nominal harus berupa bilangan bulat non-negatif.')
      return
    }
    setFormError(null)
    mutation.mutate({
      base_salary: base,
      allowances: allow,
      overtime_pay: overtime,
      deductions: deduct,
      note: note.trim() === '' ? null : note.trim(),
    })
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
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Ubah komponen gaji: {item.user_name ?? item.user_id}</DialogTitle>
          <DialogDescription>Sesuaikan nominal untuk periode ini sebelum finalisasi.</DialogDescription>
        </DialogHeader>
        <form onSubmit={handleSubmit} className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <Label htmlFor="item-base">Gaji Pokok (IDR)</Label>
              <Input
                id="item-base"
                inputMode="numeric"
                value={baseSalary}
                onChange={(event) => {
                  setBaseSalary(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="item-allow">Tunjangan (IDR)</Label>
              <Input
                id="item-allow"
                inputMode="numeric"
                value={allowances}
                onChange={(event) => {
                  setAllowances(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="item-overtime">Lembur (IDR)</Label>
              <Input
                id="item-overtime"
                inputMode="numeric"
                value={overtimePay}
                onChange={(event) => {
                  setOvertimePay(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="item-deduct">Potongan (IDR)</Label>
              <Input
                id="item-deduct"
                inputMode="numeric"
                value={deductions}
                onChange={(event) => {
                  setDeductions(event.target.value)
                }}
              />
            </div>
          </div>
          <div className="space-y-1">
            <Label htmlFor="item-note">Catatan</Label>
            <Textarea
              id="item-note"
              rows={2}
              value={note}
              onChange={(event) => {
                setNote(event.target.value)
              }}
            />
          </div>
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
