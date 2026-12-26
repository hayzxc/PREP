import { useState } from 'react'
import type { PayrollPeriod } from '@/api/schemas'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatCompactCurrency, formatCurrency, formatMonth, formatShortMonth, payrollStatusLabels } from '@/lib/format'
import { cn } from '@/lib/utils'

const MAX_MONTHS = 12
const TICK_TARGET = 4

interface TrendMonth {
  month: string
  period: PayrollPeriod | undefined
}

function monthIndex(yearMonth: string): number {
  return Number(yearMonth.slice(0, 4)) * 12 + Number(yearMonth.slice(5, 7)) - 1
}

function monthFromIndex(index: number): string {
  return `${String(Math.floor(index / 12)).padStart(4, '0')}-${String((index % 12) + 1).padStart(2, '0')}`
}

function trendMonths(periods: PayrollPeriod[]): TrendMonth[] {
  const byMonth = new Map(periods.map((period) => [monthIndex(period.period_month), period]))
  const last = Math.max(...byMonth.keys())
  const first = Math.min(...[...byMonth.keys()].filter((index) => index > last - MAX_MONTHS))
  return Array.from({ length: last - first + 1 }, (_, offset) => ({
    month: monthFromIndex(first + offset),
    period: byMonth.get(first + offset),
  }))
}

function axisTicks(max: number): number[] {
  if (max === 0) {
    return [0]
  }
  const rough = max / TICK_TARGET
  const magnitude = 10 ** Math.floor(Math.log10(rough))
  const step = ([1, 2, 5].find((factor) => factor * magnitude >= rough) ?? 10) * magnitude
  return Array.from({ length: Math.ceil(max / step) + 1 }, (_, index) => index * step)
}

function barColor(period: PayrollPeriod): string {
  return period.status === 'finalized' ? 'bg-primary' : 'bg-primary/50'
}

function Legend() {
  return (
    <ul className="flex gap-4 text-xs text-muted-foreground">
      <li className="flex items-center gap-1.5">
        <span className="size-2.5 rounded-xs bg-primary" />
        {payrollStatusLabels.finalized}
      </li>
      <li className="flex items-center gap-1.5">
        <span className="size-2.5 rounded-xs bg-primary/50" />
        {payrollStatusLabels.draft}
      </li>
    </ul>
  )
}

function Tooltip({ period, height, position }: { period: PayrollPeriod; height: number; position: number }) {
  return (
    <div
      role="tooltip"
      className={cn(
        'pointer-events-none absolute z-10 mb-2 rounded-lg bg-popover px-3 py-2 text-xs whitespace-nowrap text-popover-foreground shadow-md ring-1 ring-foreground/10',
        position < 1 / 3 ? 'left-0' : position > 2 / 3 ? 'right-0' : 'left-1/2 -translate-x-1/2',
      )}
      style={{ bottom: `${String(height)}%` }}
    >
      <p className="text-muted-foreground">
        {formatMonth(period.period_month)} · {payrollStatusLabels[period.status]}
      </p>
      <p className="mt-1">
        <span className="font-semibold">{formatCurrency(period.total_gross)}</span> kotor
      </p>
      <p>
        <span className="font-semibold">{formatCurrency(period.total_net)}</span> bersih
      </p>
    </div>
  )
}

function Column({ period, height, position }: { period: PayrollPeriod; height: number; position: number }) {
  const [active, setActive] = useState(false)
  const show = () => {
    setActive(true)
  }
  const hide = () => {
    setActive(false)
  }
  return (
    <>
      <button
        type="button"
        aria-label={`${formatMonth(period.period_month)}, ${payrollStatusLabels[period.status]}, total kotor ${formatCurrency(period.total_gross)}, total bersih ${formatCurrency(period.total_net)}`}
        className="flex size-full items-end justify-center rounded-sm hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        onPointerEnter={show}
        onPointerLeave={hide}
        onFocus={show}
        onBlur={hide}
        onClick={show}
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            hide()
          }
        }}
      >
        <span className={cn('w-full max-w-6 rounded-t-sm', barColor(period))} style={{ height: `${String(height)}%` }} />
      </button>
      {active ? <Tooltip period={period} height={height} position={position} /> : null}
    </>
  )
}

function Chart({ months }: { months: TrendMonth[] }) {
  const ticks = axisTicks(Math.max(...months.map(({ period }) => period?.total_gross ?? 0)))
  const top = ticks.at(-1) ?? 0
  const heightOf = (value: number) => (top === 0 ? 0 : (value / top) * 100)
  return (
    <div className="flex gap-2 pt-2 text-xs text-muted-foreground">
      <div aria-hidden className="grid h-48 tabular-nums">
        {ticks.map((tick) => (
          <span
            key={tick}
            className="col-start-1 row-start-1 h-0 self-end text-right leading-none whitespace-nowrap"
            style={{ marginBottom: `${String(heightOf(tick) * 0.12)}rem` }}
          >
            <span className="block -translate-y-1/2">{formatCompactCurrency(tick)}</span>
          </span>
        ))}
      </div>
      <div className="relative min-w-0 flex-1">
        <div aria-hidden className="absolute inset-x-0 top-0 h-48">
          {ticks.map((tick) => (
            <span
              key={tick}
              className={cn('absolute inset-x-0 border-t', tick === 0 ? 'border-foreground/25' : 'border-border')}
              style={{ bottom: `${String(heightOf(tick))}%` }}
            />
          ))}
        </div>
        <ul aria-label="Grafik total kotor per bulan" className="relative flex">
          {months.map(({ month, period }, index) => (
            <li key={month} className="min-w-0 flex-1">
              <div className="relative h-48 px-px">
                {period ? (
                  <Column period={period} height={heightOf(period.total_gross)} position={(index + 0.5) / months.length} />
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
    </div>
  )
}

function TrendTable({ months }: { months: TrendMonth[] }) {
  return (
    <details className="text-sm">
      <summary className="cursor-pointer text-muted-foreground hover:text-foreground">Lihat sebagai tabel</summary>
      <Table aria-label="Tren total kotor per bulan" className="mt-2">
        <TableHeader>
          <TableRow>
            <TableHead>Bulan</TableHead>
            <TableHead>Status</TableHead>
            <TableHead className="text-right">Total kotor</TableHead>
            <TableHead className="text-right">Total bersih</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {months.map(({ month, period }) => (
            <TableRow key={month}>
              <TableCell>{formatMonth(month)}</TableCell>
              <TableCell>{period ? payrollStatusLabels[period.status] : 'Tidak ada periode'}</TableCell>
              <TableCell className="text-right tabular-nums">{period ? formatCurrency(period.total_gross) : '-'}</TableCell>
              <TableCell className="text-right tabular-nums">{period ? formatCurrency(period.total_net) : '-'}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </details>
  )
}

export function PayrollTrend({ periods }: { periods: PayrollPeriod[] }) {
  const months = trendMonths(periods)
  return (
    <Card className="overflow-visible">
      <CardHeader className="flex flex-wrap items-center justify-between gap-2">
        <CardTitle>Total kotor per bulan</CardTitle>
        {months.some(({ period }) => period?.status === 'draft') ? <Legend /> : null}
      </CardHeader>
      <CardContent className="space-y-4">
        <Chart months={months} />
        <TrendTable months={months} />
      </CardContent>
    </Card>
  )
}
