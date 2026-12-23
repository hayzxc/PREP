import { LogOutIcon } from 'lucide-react'
import { useState } from 'react'
import type { Profile } from '@/api/schemas'
import { ThemeSwitch } from '@/components/ThemeSwitch'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Separator } from '@/components/ui/separator'
import { UserAvatar } from '@/components/UserAvatar'
import { roleLabels } from '@/lib/format'
import { profileItem, type View } from './nav'
import { NavButton } from './NavButton'

interface AccountMenuProps {
  me: Profile
  connectionLabel: string
  current: View
  signingOut: boolean
  onSelect: (view: View) => void
  onSignOut: () => void
}

export function AccountMenu({ me, connectionLabel, current, signingOut, onSelect, onSignOut }: AccountMenuProps) {
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        aria-label={`Menu akun ${me.name}`}
        className="flex size-9 items-center justify-center rounded-full pointer-coarse:size-11"
      >
        <UserAvatar userId={me.id} name={me.name} avatarId={me.avatar_id} />
      </PopoverTrigger>
      <PopoverContent aria-label="Menu akun">
        <div className="flex items-center gap-3 p-2">
          <UserAvatar userId={me.id} name={me.name} avatarId={me.avatar_id} className="size-12 text-base" />
          <div className="min-w-0">
            <p className="truncate font-semibold">{me.name}</p>
            <p className="text-xs text-muted-foreground">{roleLabels[me.role]}</p>
            <p className="text-xs text-muted-foreground">{connectionLabel}</p>
          </div>
        </div>
        <Separator className="my-1.5" />
        <NavButton
          item={profileItem}
          current={current === 'profile'}
          onSelect={(view) => {
            setOpen(false)
            onSelect(view)
          }}
        />
        <p className="px-3 pt-2 pb-1 text-xs font-medium text-muted-foreground">Mode tampilan</p>
        <div className="px-1 pb-1">
          <ThemeSwitch />
        </div>
        <Separator className="my-1.5" />
        <button
          type="button"
          disabled={signingOut}
          className="flex min-h-10 w-full items-center gap-3 rounded-lg px-3 text-left hover:bg-secondary disabled:opacity-50 pointer-coarse:min-h-11"
          onClick={onSignOut}
        >
          <LogOutIcon className="size-4.5 text-muted-foreground" />
          Keluar
        </button>
      </PopoverContent>
    </Popover>
  )
}
