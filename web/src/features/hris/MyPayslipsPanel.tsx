import { PrinterIcon } from 'lucide-react'
import { useState } from 'react'
import { useMyPayslip, useMyPayslips } from '@/api/queries'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Facts } from '@/components/Facts'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { formatCurrency, formatDateTime, formatMonth } from '@/lib/format'
import { bankAccountText } from './employeeText'
import { PeriodList } from './PeriodList'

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
    <div className="grid items-start gap-3 lg:grid-cols-[16rem_minmax(0,1fr)] print:block">
      <PeriodList title="Periode" periods={payslips.data} selectedId={effectiveId} onSelect={setSelectedId} empty="Belum ada slip gaji.">
        {(slip) => <span className="text-xs text-muted-foreground tabular-nums">{formatCurrency(slip.net_salary)}</span>}
      </PeriodList>

      <div>
        {detail.isError ? <ErrorNotice error={detail.error} onRetry={() => void detail.refetch()} /> : null}
        {activeSlip ? (
          <Card className="print:border-0 print:shadow-none">
            <CardHeader className="flex flex-row items-start justify-between gap-4">
              <div>
                <p className="text-sm text-muted-foreground">Slip gaji karyawan</p>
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
              <Facts
                items={[
                  ['Nama Karyawan', activeSlip.employee_name],
                  ['NIK / Kode', activeSlip.employee_code ?? '-'],
                  ['Divisi', activeSlip.division_name ?? '-'],
                  ['Jabatan', activeSlip.job_title ?? '-'],
                  ['Rekening Pembayaran', bankAccountText(activeSlip)],
                ]}
              />

              <div className="grid gap-6 sm:grid-cols-2">
                <div className="space-y-2">
                  <h3 className="font-medium">Penerimaan</h3>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Gaji Pokok</span>
                    <span className="tabular-nums">{formatCurrency(activeSlip.base_salary)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Tunjangan</span>
                    <span className="tabular-nums">{formatCurrency(activeSlip.allowances)}</span>
                  </div>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Lembur</span>
                    <span className="tabular-nums">{formatCurrency(activeSlip.overtime_pay)}</span>
                  </div>
                </div>

                <div className="space-y-2">
                  <h3 className="font-medium">Potongan</h3>
                  <div className="flex justify-between">
                    <span className="text-muted-foreground">Total Potongan</span>
                    <span className="tabular-nums">{formatCurrency(activeSlip.deductions)}</span>
                  </div>
                </div>
              </div>

              <Separator />

              <div className="flex items-center justify-between text-base font-semibold">
                <span>Gaji Bersih (Take Home Pay)</span>
                <span className="tabular-nums">{formatCurrency(activeSlip.net_salary)}</span>
              </div>

              {activeSlip.note ? (
                <div className="rounded-md bg-muted p-3 text-xs text-muted-foreground">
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
