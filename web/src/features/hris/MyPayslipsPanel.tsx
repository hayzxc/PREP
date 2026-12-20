import { PrinterIcon } from 'lucide-react'
import { useState } from 'react'
import { useMyPayslip, useMyPayslips } from '@/api/queries'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { formatCurrency, formatDateTime, formatMonth } from '@/lib/format'

export function MyPayslipsPanel() {
  const payslips = useMyPayslips()
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const effectiveId = selectedId ?? payslips.data?.[0]?.id ?? null
  const detail = useMyPayslip(effectiveId)

  if (payslips.isPending) {
    return <p className="text-sm text-muted-foreground">Memuat daftar slip gaji...</p>
  }

  if (payslips.isError) {
    return <ErrorNotice error={payslips.error} onRetry={() => void payslips.refetch()} />
  }

  if (payslips.data.length === 0) {
    return <p className="text-sm text-muted-foreground">Belum ada slip gaji yang diterbitkan.</p>
  }

  const activeSlip = detail.data ?? payslips.data.find((item) => item.id === effectiveId) ?? null

  return (
    <div className="grid gap-6 lg:grid-cols-[280px_1fr]">
      <aside className="space-y-2 print:hidden">
        <h2 className="text-sm font-medium text-muted-foreground">Periode Slip Gaji</h2>
        <ul className="divide-y rounded-lg border">
          {payslips.data.map((slip) => (
            <li key={slip.id}>
              <button
                type="button"
                className={`flex w-full items-center justify-between px-3 py-2.5 text-left text-sm ${
                  effectiveId === slip.id ? 'bg-muted font-medium' : 'hover:bg-muted/50'
                }`}
                onClick={() => {
                  setSelectedId(slip.id)
                }}
              >
                <span>{formatMonth(slip.period_month)}</span>
                <span className="text-xs text-muted-foreground">{formatCurrency(slip.net_salary)}</span>
              </button>
            </li>
          ))}
        </ul>
      </aside>

      <div>
        {detail.isError ? <ErrorNotice error={detail.error} onRetry={() => void detail.refetch()} /> : null}
        {activeSlip ? (
          <Card className="print:border-0 print:shadow-none">
            <CardHeader className="flex flex-row items-start justify-between gap-4">
              <div>
                <p className="text-xs uppercase tracking-wider text-muted-foreground">Slip Gaji Karyawan</p>
                <CardTitle className="mt-1 text-lg">{formatMonth(activeSlip.period_month)}</CardTitle>
                <p className="text-xs text-muted-foreground">Diterbitkan {formatDateTime(activeSlip.finalized_at)}</p>
              </div>
              <Button
                size="sm"
                variant="outline"
                className="print:hidden"
                onClick={() => {
                  window.print()
                }}
              >
                <PrinterIcon />
                Cetak slip gaji
              </Button>
            </CardHeader>
            <CardContent className="space-y-6 text-sm">
              <dl className="grid gap-3 rounded-lg border p-4 sm:grid-cols-2">
                <div>
                  <dt className="text-xs text-muted-foreground">Nama Karyawan</dt>
                  <dd className="font-medium">{activeSlip.employee_name}</dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">NIK / Kode</dt>
                  <dd>{activeSlip.employee_code ?? '-'}</dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Divisi</dt>
                  <dd>{activeSlip.division_name ?? '-'}</dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">Jabatan</dt>
                  <dd>{activeSlip.job_title ?? '-'}</dd>
                </div>
                <div className="sm:col-span-2">
                  <dt className="text-xs text-muted-foreground">Rekening Pembayaran</dt>
                  <dd>
                    {activeSlip.bank_name || activeSlip.bank_account
                      ? `${activeSlip.bank_name ?? '-'} · ${activeSlip.bank_account ?? '-'}`
                      : '-'}
                  </dd>
                </div>
              </dl>

              <div className="grid gap-6 sm:grid-cols-2">
                <div className="space-y-2">
                  <h3 className="font-medium">Penerimaan</h3>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Gaji Pokok</span>
                    <span>{formatCurrency(activeSlip.base_salary)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Tunjangan</span>
                    <span>{formatCurrency(activeSlip.allowances)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Lembur</span>
                    <span>{formatCurrency(activeSlip.overtime_pay)}</span>
                  </div>
                </div>

                <div className="space-y-2">
                  <h3 className="font-medium">Potongan</h3>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Total Potongan</span>
                    <span>{formatCurrency(activeSlip.deductions)}</span>
                  </div>
                </div>
              </div>

              <Separator />

              <div className="flex items-center justify-between text-base font-semibold">
                <span>Gaji Bersih (Take Home Pay)</span>
                <span>{formatCurrency(activeSlip.net_salary)}</span>
              </div>

              {activeSlip.note ? (
                <div className="rounded-md bg-muted/50 p-3 text-xs text-muted-foreground">
                  <span className="font-medium text-foreground">Catatan: </span>
                  {activeSlip.note}
                </div>
              ) : null}
            </CardContent>
          </Card>
        ) : null}
      </div>
    </div>
  )
}
