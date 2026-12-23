import { EllipsisIcon } from 'lucide-react'
import { useState } from 'react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'
import type { NavItem, View } from './nav'
import { NavButton, navLabel } from './NavButton'
import type { NavCounts } from './useNavCounts'

const MAX_ITEMS = 4

const tabClass = (current: boolean) =>
  cn(
    'relative flex min-h-12 min-w-0 flex-1 flex-col items-center gap-0.5 pt-1.5 text-[0.6875rem] font-medium text-muted-foreground',
    current && 'font-semibold text-brand',
  )
const iconClass = (current: boolean) => cn('flex h-6 w-10 items-center justify-center rounded-full', current && 'bg-accent')

interface BottomNavProps {
  items: NavItem[]
  counts: NavCounts
  current: View
  onSelect: (view: View) => void
}

export function BottomNav({ items, counts, current, onSelect }: BottomNavProps) {
  const [open, setOpen] = useState(false)
  const main = items.slice(0, MAX_ITEMS)
  const rest = items.slice(MAX_ITEMS)
  const inRest = rest.some((item) => item.view === current)
  return (
    <nav
      aria-label="Menu utama"
      className="flex shrink-0 border-t bg-card px-1 pb-[max(0.375rem,env(safe-area-inset-bottom))] print:hidden"
    >
      {main.map((item) => {
        const selected = item.view === current
        const count = counts[item.view]
        const Icon = item.icon
        return (
          <button
            key={item.view}
            type="button"
            aria-label={navLabel(item, count)}
            aria-current={selected ? 'page' : undefined}
            className={tabClass(selected)}
            onClick={() => {
              onSelect(item.view)
            }}
          >
            <span className={iconClass(selected)}>
              <Icon className="size-4.5" />
            </span>
            <span className="max-w-full truncate">{item.label}</span>
            {count ? (
              <span className="absolute top-0.5 left-[calc(50%+0.375rem)] min-w-4 rounded-full bg-primary px-1 text-center text-[0.6875rem] leading-4 font-semibold text-primary-foreground">
                {count.text}
              </span>
            ) : null}
          </button>
        )
      })}
      {rest.length > 0 ? (
        <Popover open={open} onOpenChange={setOpen}>
          <PopoverTrigger className={tabClass(inRest)} aria-current={inRest ? 'page' : undefined}>
            <span className={iconClass(inRest)}>
              <EllipsisIcon className="size-4.5" />
            </span>
            Lainnya
          </PopoverTrigger>
          <PopoverContent aria-label="Menu lainnya" side="top">
            {rest.map((item) => (
              <NavButton
                key={item.view}
                item={item}
                count={counts[item.view]}
                current={item.view === current}
                onSelect={(view) => {
                  setOpen(false)
                  onSelect(view)
                }}
              />
            ))}
          </PopoverContent>
        </Popover>
      ) : null}
    </nav>
  )
}
