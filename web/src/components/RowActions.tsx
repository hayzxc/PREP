import { EllipsisIcon, type LucideIcon } from 'lucide-react'
import { useRef } from 'react'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

export interface RowAction {
  label: string
  icon: LucideIcon
  onSelect: () => void
}

export function RowActions({ name, actions }: { name: string; actions: RowAction[] }) {
  const trigger = useRef<HTMLButtonElement>(null)
  const chosen = useRef<RowAction | null>(null)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button ref={trigger} size="icon-sm" variant="ghost" aria-label={`Aksi untuk ${name}`}>
          <EllipsisIcon aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        className="data-closed:animate-none"
        // A dialog returns focus to whatever had it when it opened, so the action waits until the trigger has focus again.
        onCloseAutoFocus={(event) => {
          event.preventDefault()
          trigger.current?.focus()
          chosen.current?.onSelect()
          chosen.current = null
        }}
      >
        {actions.map((action) => (
          <DropdownMenuItem
            key={action.label}
            onSelect={() => {
              chosen.current = action
            }}
          >
            <action.icon aria-hidden />
            {action.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
