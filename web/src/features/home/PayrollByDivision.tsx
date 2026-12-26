import { usePayrollPeriod } from '@/api/queries'
import type { PayrollItem } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatCurrency } from '@/lib/format'

const NO_DIVISION = 'Tanpa divisi'

interface DivisionCost {
  name: string
  gross: number
  employees: number
}

function costByDivision(items: PayrollItem[]): DivisionCost[] {
  const costs = new Map<string | null, DivisionCost>()
  for (const item of items) {
    const division = item.division_name ?? null
    const current = costs.get(division) ?? { name: division ?? NO_DIVISION, gross: 0, employees: 0 }
    costs.set(division, {
      ...current,
      gross: current.gross + item.base_salary + item.allowances + item.overtime_pay,
      employees: current.employees + 1,
    })
  }
  return [...costs.values()].sort((a, b) => b.gross - a.gross || a.name.localeCompare(b.name, 'id'))
}

function DivisionList({ items }: { items: PayrollItem[] }) {
  const costs = costByDivision(items)
  const largest = costs[0]?.gross ?? 0
  if (costs.length === 0) {
    return <p className="text-muted-foreground">Belum ada karyawan di periode ini.</p>
  }
  return (
    <ul aria-label="Total kotor per divisi" className="space-y-3">
      {costs.map((cost) => (
        <li key={cost.name}>
          <div className="flex flex-wrap items-baseline justify-between gap-x-3">
            <p className="min-w-0">
              <span className="font-medium break-words">{cost.name}</span>
              <span className="ml-2 text-xs text-muted-foreground">{cost.employees} karyawan</span>
            </p>
            <p className="ml-auto tabular-nums">{formatCurrency(cost.gross)}</p>
          </div>
          <div aria-hidden className="mt-1.5 h-2 rounded-r-sm bg-muted">
            <div
              className="h-full rounded-r-sm bg-chart-1"
              style={{ width: `${String(largest === 0 ? 0 : (cost.gross / largest) * 100)}%` }}
            />
          </div>
        </li>
      ))}
    </ul>
  )
}

export function PayrollByDivision({ periodId }: { periodId: string }) {
  const detail = usePayrollPeriod(periodId, true)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Total kotor per divisi</CardTitle>
      </CardHeader>
      <CardContent>
        {detail.isPending ? <p className="text-muted-foreground">Memuat biaya per divisi...</p> : null}
        {detail.isError ? <ErrorNotice error={detail.error} onRetry={() => void detail.refetch()} /> : null}
        {detail.isSuccess ? <DivisionList items={detail.data.items} /> : null}
      </CardContent>
    </Card>
  )
}
