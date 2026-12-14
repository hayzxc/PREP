import { useId, useState } from 'react'
import type { User } from '@/api/schemas'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { roleLabels } from '@/lib/format'

interface UserPickerProps {
  users: User[]
  selected: string[]
  onChange: (ids: string[]) => void
  emptyText?: string
}

export function UserPicker({ users, selected, onChange, emptyText = 'Tidak ada pengguna yang bisa dipilih.' }: UserPickerProps) {
  const [filter, setFilter] = useState('')
  const baseId = useId()
  const needle = filter.trim().toLowerCase()
  const visible = needle === '' ? users : users.filter((user) => user.name.toLowerCase().includes(needle))
  const chosen = new Set(selected)

  function toggle(id: string, checked: boolean) {
    onChange(checked ? [...selected.filter((item) => item !== id), id] : selected.filter((item) => item !== id))
  }

  return (
    <div className="space-y-2">
      <Input
        placeholder="Cari nama"
        value={filter}
        onChange={(event) => {
          setFilter(event.target.value)
        }}
      />
      <div className="max-h-56 overflow-y-auto rounded-lg border">
        {visible.length === 0 ? (
          <p className="p-3 text-sm text-muted-foreground">{emptyText}</p>
        ) : (
          visible.map((user) => {
            const inputId = `${baseId}-${user.id}`
            return (
              <label key={user.id} htmlFor={inputId} className="flex cursor-pointer items-center gap-2 border-b px-3 py-2 text-sm last:border-b-0">
                <Checkbox
                  id={inputId}
                  checked={chosen.has(user.id)}
                  onCheckedChange={(checked) => {
                    toggle(user.id, checked === true)
                  }}
                />
                <span className="flex-1">{user.name}</span>
                <span className="text-xs text-muted-foreground">{roleLabels[user.role]}</span>
              </label>
            )
          })
        )}
      </div>
      <p className="text-xs text-muted-foreground">{selected.length} dipilih</p>
    </div>
  )
}
