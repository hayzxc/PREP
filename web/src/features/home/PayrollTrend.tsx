import type { PayrollPeriod } from '@/api/schemas'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatCompactCurrency, formatCurrency, formatMonth, formatShortMonth, payrollStatusLabels } from '@/lib/format'
import { cn } from '@/lib/utils'

const statusFills = {
  finalized: 'bg-chart-1',
  draft: 'bg-[repeating-linear-gradient(135deg,var(--chart-1)_0_3px,transparent_3px_6px)]',
}

function trendMonths(periods: PayrollPeriod[]) {
  const latest = periods[0]?.period_month ?? ''
  const months = Array.from({ length: 12 }, (_, index) => {
    const date = new Date(`${latest}-01`)
    date.setUTCMonth(date.getUTCMonth() - 11 + index)
    const month = date.toISOString().slice(0, 7)
    return { month, period: periods.find((period) => period.period_month === month) }
  })
  return months.slice(months.findIndex(({ period }) => period !== undefined))
}

export function PayrollTrend({ periods }: { periods: PayrollPeriod[] }) {
  const months = trendMonths(periods)
  const max = Math.max(1, ...months.map(({ period }) => period?.total_gross ?? 0))
  return (
    <Card className="overflow-visible">
      <CardHeader className="flex flex-wrap items-center justify-between gap-2">
        <CardTitle>Total kotor per bulan</CardTitle>
        <ul className="flex gap-4 text-xs text-muted-foreground">
          {(['finalized', 'draft'] as const).map((status) => (
            <li key={status} className="flex items-center gap-1.5">
              <span className={cn('size-2.5 rounded-xs', statusFills[status])} />
              {payrollStatusLabels[status]}
            </li>
          ))}
        </ul>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex gap-2 text-xs text-muted-foreground">
          <div aria-hidden className="flex h-48 flex-col justify-between text-right leading-none tabular-nums">
            {[max, max / 2, 0].map((tick) => (
              <span key={tick}>{formatCompactCurrency(tick)}</span>
            ))}
          </div>
          <ul aria-label="Grafik total kotor per bulan" className="flex min-w-0 flex-1">
            {months.map(({ month, period }, index) => (
              <li key={month} className="min-w-0 flex-1">
                <div className="relative h-48 border-y px-px before:absolute before:inset-x-0 before:top-1/2 before:border-t before:border-border">
                  {period ? (
                    <button
                      type="button"
                      aria-label={`${formatMonth(month)}, ${payrollStatusLabels[period.status]}, total kotor ${formatCurrency(period.total_gross)}, total bersih ${formatCurrency(period.total_net)}`}
                      className="group relative flex size-full items-end justify-center rounded-sm transition-colors hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                    >
                      <span
                        className={cn('w-full max-w-6 rounded-t-sm transition-opacity group-hover:opacity-80', statusFills[period.status])}
                        style={{ height: `${String((period.total_gross / max) * 100)}%` }}
                      />
                      <span
                        className={cn(
                          'pointer-events-none absolute bottom-full z-10 mb-1 hidden rounded-lg bg-popover px-3 py-2 text-left whitespace-nowrap text-popover-foreground shadow-md ring-1 ring-foreground/10 group-hover:block group-focus:block',
                          index < months.length / 2 ? 'left-0' : 'right-0',
                        )}
                      >
                        {formatMonth(month)} · {payrollStatusLabels[period.status]}
                        <span className="block font-semibold">{formatCurrency(period.total_gross)} kotor</span>
                        <span className="block">{formatCurrency(period.total_net)} bersih</span>
                      </span>
                    </button>
                  ) : null}
                </div>
                <p aria-hidden className="mt-1.5 text-center text-[0.625rem] leading-tight sm:text-xs">
                  {formatShortMonth(month)}
                  {index === 0 || month.endsWith('-01') ? <span className="block">{month.slice(0, 4)}</span> : null}
                </p>
              </li>
            ))}
          </ul>
        </div>
        <details>
          <summary className="cursor-pointer text-muted-foreground hover:text-foreground">Lihat sebagai tabel</summary>
          <Table aria-label="Tren total kotor per bulan">
            <TableHeader>
              <TableRow>
                <TableHead>Bulan</TableHead>
                <TableHead>Status</TableHead>
                <TableHead className="text-right">Total kotor</TableHead>
                <TableHead className="text-right">Total bersih</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody className="tabular-nums">
              {months.map(({ month, period }) => (
                <TableRow key={month}>
                  <TableCell>{formatMonth(month)}</TableCell>
                  <TableCell>{period ? payrollStatusLabels[period.status] : 'Tidak ada periode'}</TableCell>
                  <TableCell className="text-right">{period ? formatCurrency(period.total_gross) : '-'}</TableCell>
                  <TableCell className="text-right">{period ? formatCurrency(period.total_net) : '-'}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </details>
      </CardContent>
    </Card>
  )
}
