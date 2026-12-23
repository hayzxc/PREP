import { PanelLeftCloseIcon, PanelLeftOpenIcon } from 'lucide-react'
import { useState } from 'react'
import { cn } from '@/lib/utils'
import type { NavItem, View } from './nav'
import { NavButton } from './NavButton'
import type { NavCounts } from './useNavCounts'

interface MainNavProps {
  items: NavItem[]
  counts: NavCounts
  current: View
  onSelect: (view: View) => void
}

export function MainNav({ items, counts, current, onSelect }: MainNavProps) {
  const [collapsed, setCollapsed] = useState(() => window.innerWidth < 1024)
  const FoldIcon = collapsed ? PanelLeftOpenIcon : PanelLeftCloseIcon
  return (
    <nav
      aria-label="Menu utama"
      className={cn('flex shrink-0 flex-col gap-0.5 overflow-y-auto px-2 pt-1 pb-3 print:hidden', collapsed ? 'w-16' : 'w-58')}
    >
      {items.map((item) => (
        <NavButton
          key={item.view}
          item={item}
          count={counts[item.view]}
          current={item.view === current}
          collapsed={collapsed}
          onSelect={onSelect}
        />
      ))}
      <button
        type="button"
        aria-label={collapsed ? 'Lebarkan menu' : 'Ciutkan menu'}
        title={collapsed ? 'Lebarkan menu' : undefined}
        className={cn(
          'mt-auto flex min-h-10 items-center gap-3 rounded-lg px-3 text-sm text-muted-foreground hover:bg-secondary hover:text-foreground pointer-coarse:min-h-11',
          collapsed && 'justify-center px-0',
        )}
        onClick={() => {
          setCollapsed(!collapsed)
        }}
      >
        <FoldIcon className="size-4.5 shrink-0" />
        {collapsed ? null : 'Ciutkan menu'}
      </button>
    </nav>
  )
}
