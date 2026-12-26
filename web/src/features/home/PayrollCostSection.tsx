import { BanknoteIcon, ReceiptTextIcon, UsersIcon, WalletIcon, type LucideIcon } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { usePayrollPeriods } from '@/api/queries'
import type { PayrollPeriod } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { formatCurrency, formatMonth, formatPercentChange, payrollStatusLabels } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { PayrollByDivision } from './PayrollByDivision'
import { PayrollTrend } from './PayrollTrend'

interface FigureProps {
  icon: LucideIcon
  label: string
  value: string
  hint?: string
  lead?: boolean
}

function Figure({ icon: Icon, label, value, hint, lead = false }: FigureProps) {
  const labelId = useId()
  const muted = lead ? 'text-primary-foreground/75' : 'text-muted-foreground'
  return (
    <div
      role="group"
      aria-labelledby={labelId}
      className={cn('rounded-xl p-4 ring-1 ring-foreground/10', lead ? 'bg-primary text-primary-foreground' : 'bg-card')}
    >
      <div className={cn('flex items-center justify-between gap-2 text-sm', muted)}>
        <p id={labelId}>{label}</p>
        <Icon aria-hidden className="size-4" />
      </div>
      <p className="mt-1 text-2xl font-semibold">{value}</p>
      {hint ? <p className={cn('mt-1 text-xs', muted)}>{hint}</p> : null}
    </div>
  )
}

function changeHint(latest: PayrollPeriod, previous: PayrollPeriod | undefined): string | undefined {
  if (previous === undefined || previous.total_gross === 0) {
    return undefined
  }
  const change = (latest.total_gross - previous.total_gross) / previous.total_gross
  return `${formatPercentChange(change)} dibanding ${formatMonth(previous.period_month)}`
}

function Summary({ latest, previous }: { latest: PayrollPeriod; previous: PayrollPeriod | undefined }) {
  return (
    <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
      <Figure
        lead
        icon={WalletIcon}
        label="Total kotor"
        value={formatCurrency(latest.total_gross)}
        hint={changeHint(latest, previous)}
      />
      <Figure icon={ReceiptTextIcon} label="Potongan" value={formatCurrency(latest.total_gross - latest.total_net)} />
      <Figure icon={BanknoteIcon} label="Total bersih" value={formatCurrency(latest.total_net)} />
      <Figure icon={UsersIcon} label="Karyawan digaji" value={String(latest.item_count)} />
    </div>
  )
}

export function PayrollCostSection() {
  const headingId = useId()
  const setView = useNavStore((state) => state.setView)
  const periods = usePayrollPeriods(true)
  const latest = periods.data?.[0]

  let content: ReactNode
  if (periods.isPending) {
    content = <p className="text-sm text-muted-foreground">Memuat biaya penggajian...</p>
  } else if (periods.isError) {
    content = <ErrorNotice error={periods.error} onRetry={() => void periods.refetch()} />
  } else if (latest === undefined) {
    content = <p className="text-sm text-muted-foreground">Belum ada periode penggajian.</p>
  } else {
    content = (
      <>
        <Summary latest={latest} previous={periods.data[1]} />
        <div className="grid gap-3 lg:grid-cols-2">
          <PayrollTrend periods={periods.data} />
          <PayrollByDivision periodId={latest.id} />
        </div>
      </>
    )
  }

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <h2 id={headingId} className="text-base font-semibold">
            Biaya penggajian
          </h2>
          {latest ? (
            <div role="group" aria-label="Periode terbaru" className="flex items-center gap-2">
              <span className="text-sm text-muted-foreground">{formatMonth(latest.period_month)}</span>
              <Badge variant={latest.status === 'finalized' ? 'secondary' : 'outline'}>
                {payrollStatusLabels[latest.status]}
              </Badge>
            </div>
          ) : null}
        </div>
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            setView('hris')
          }}
        >
          Buka HRIS
        </Button>
      </div>
      {content}
    </section>
  )
}
