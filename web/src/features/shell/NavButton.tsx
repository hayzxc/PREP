import { cn } from '@/lib/utils'
import type { NavItem, View } from './nav'
import type { NavCount } from './useNavCounts'

export function navLabel(item: NavItem, count: NavCount | undefined): string {
  return count ? `${item.label} ${count.text} ${count.unit}` : item.label
}

interface NavButtonProps {
  item: NavItem
  count?: NavCount | undefined
  current: boolean
  collapsed?: boolean
  onSelect: (view: View) => void
}

export function NavButton({ item, count, current, collapsed = false, onSelect }: NavButtonProps) {
  const Icon = item.icon
  return (
    <button
      type="button"
      aria-label={navLabel(item, count)}
      aria-current={current ? 'page' : undefined}
      title={collapsed ? item.label : undefined}
      className={cn(
        'relative flex min-h-10 w-full items-center gap-3 rounded-lg px-3 text-left text-sm hover:bg-secondary pointer-coarse:min-h-11',
        current &&
          'bg-accent font-semibold text-accent-foreground before:absolute before:inset-y-2.5 before:left-0 before:w-0.75 before:rounded-full before:bg-current hover:bg-accent forced-colors:outline-2',
        collapsed && 'justify-center px-0',
      )}
      onClick={() => {
        onSelect(item.view)
      }}
    >
      <Icon className={cn('size-4.5 shrink-0', !current && 'text-muted-foreground')} />
      {collapsed ? null : <span className="min-w-0 flex-1 truncate">{item.label}</span>}
      {count ? (
        <span
          className={cn(
            'min-w-5 rounded-full bg-primary px-1.5 text-center text-xs leading-5 font-semibold text-primary-foreground',
            collapsed && 'absolute top-0.5 right-0.5 min-w-4 px-1 text-[0.6875rem] leading-4',
          )}
        >
          {count.text}
        </span>
      ) : null}
    </button>
  )
}
