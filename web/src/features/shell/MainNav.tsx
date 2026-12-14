import type { Role } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { navItemsFor, type View } from './nav'

interface MainNavProps {
  role: Role
  current: View
  onSelect: (view: View) => void
}

export function MainNav({ role, current, onSelect }: MainNavProps) {
  return (
    <nav aria-label="Menu utama" className="flex gap-1">
      {navItemsFor(role).map((item) => (
        <Button
          key={item.view}
          size="sm"
          variant={item.view === current ? 'secondary' : 'ghost'}
          aria-current={item.view === current ? 'page' : undefined}
          onClick={() => {
            onSelect(item.view)
          }}
        >
          {item.label}
        </Button>
      ))}
    </nav>
  )
}
