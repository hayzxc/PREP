import { useMutation, useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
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
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Textarea } from '@/components/ui/textarea'
import { formatCurrency, formatDateTime, formatMonth, payrollStatusLabels } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'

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
    <div className="grid gap-6 lg:grid-cols-[280px_1fr]">
      <aside className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-medium text-muted-foreground">Periode Payroll</h2>
          <Button
            size="xs"
            onClick={() => {
              setCreating(true)
            }}
          >
            <PlusIcon />
            Buat periode
          </Button>
        </div>
        {periods.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">Belum ada periode payroll.</p>
        ) : (
          <ul className="divide-y rounded-lg border">
            {periods.data.map((period) => (
              <li key={period.id}>
                <button
                  type="button"
                  className={`flex w-full items-center justify-between px-3 py-2.5 text-left text-sm ${
                    effectiveId === period.id ? 'bg-muted font-medium' : 'hover:bg-muted/50'
                  }`}
                  onClick={() => {
                    setSelectedId(period.id)
                  }}
                >
                  <div>
                    <p>{formatMonth(period.period_month)}</p>
                    <p className="text-xs text-muted-foreground">{period.item_count} karyawan</p>
                  </div>
                  <Badge variant={period.status === 'finalized' ? 'secondary' : 'outline'}>
                    {payrollStatusLabels[period.status]}
                  </Badge>
                </button>
              </li>
            ))}
          </ul>
        )}
      </aside>

      <div>
        {detail.isError ? <ErrorNotice error={detail.error} onRetry={() => void detail.refetch()} /> : null}
        {detail.data ? (
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
              <div>
                <div className="flex items-center gap-2">
                  <CardTitle className="text-base">Payroll {formatMonth(detail.data.period_month)}</CardTitle>
                  <Badge variant={detail.data.status === 'finalized' ? 'secondary' : 'outline'}>
                    {payrollStatusLabels[detail.data.status]}
                  </Badge>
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
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Karyawan</TableHead>
                    <TableHead>Divisi</TableHead>
                    <TableHead>Gaji Pokok</TableHead>
                    <TableHead>Tunjangan</TableHead>
                    <TableHead>Lembur</TableHead>
                    <TableHead>Potongan</TableHead>
                    <TableHead>Gaji Bersih</TableHead>
                    {detail.data.status === 'draft' ? <TableHead className="text-right">Aksi</TableHead> : null}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {detail.data.items.map((item) => (
                    <TableRow key={item.id}>
                      <TableCell className="font-medium">{item.user_name ?? item.user_id}</TableCell>
                      <TableCell>{item.division_name ?? '-'}</TableCell>
                      <TableCell>{formatCurrency(item.base_salary)}</TableCell>
                      <TableCell>{formatCurrency(item.allowances)}</TableCell>
                      <TableCell>{formatCurrency(item.overtime_pay)}</TableCell>
                      <TableCell>{formatCurrency(item.deductions)}</TableCell>
                      <TableCell className="font-medium">{formatCurrency(item.net_salary)}</TableCell>
                      {detail.data.status === 'draft' ? (
                        <TableCell className="text-right">
                          <Button
                            size="xs"
                            variant="outline"
                            onClick={() => {
                              setEditingItem(item)
                            }}
                          >
                            Ubah
                          </Button>
                        </TableCell>
                      ) : null}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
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
