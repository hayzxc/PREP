import type { ReactNode } from 'react'
import { formatMonth } from '@/lib/format'

interface PeriodListProps<Period> {
  title: string
  action?: ReactNode
  periods: Period[]
  selectedId: string | null
  onSelect: (id: string) => void
  empty: string
  hint?: (period: Period) => string
  children: (period: Period) => ReactNode
}

export function PeriodList<Period extends { id: string; period_month: string }>({
  title,
  action,
  periods,
  selectedId,
  onSelect,
  empty,
  hint,
  children,
}: PeriodListProps<Period>) {
  return (
    <aside className="space-y-2 rounded-2xl bg-card p-2 shadow-card print:hidden">
      <div className="flex min-h-9 items-center justify-between gap-2 pl-2">
        <h2 className="font-semibold">{title}</h2>
        {action}
      </div>
      {periods.length === 0 ? <p className="px-2 pb-2 text-muted-foreground">{empty}</p> : null}
      <ul className="max-h-60 space-y-0.5 overflow-y-auto lg:max-h-none">
        {periods.map((period) => (
          <li key={period.id}>
            <button
              type="button"
              aria-current={period.id === selectedId}
              className="flex min-h-11 w-full items-center justify-between gap-2 rounded-xl px-2.5 py-1.5 text-left hover:bg-secondary focus-visible:-outline-offset-2 aria-current:bg-accent aria-current:text-accent-foreground"
              onClick={() => {
                onSelect(period.id)
              }}
            >
              <span>
                <span className="block font-medium">{formatMonth(period.period_month)}</span>
                {hint ? <span className="block text-xs text-muted-foreground">{hint(period)}</span> : null}
              </span>
              {children(period)}
            </button>
          </li>
        ))}
      </ul>
    </aside>
  )
}
