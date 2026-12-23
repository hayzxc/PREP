import { ArrowLeftIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { useNarrowScreen } from '@/lib/useNarrowScreen'

interface ListDetailProps {
  list: ReactNode
  detail: ReactNode
  empty: ReactNode
  onBack: () => void
}

export function ListDetail({ list, detail, empty, onBack }: ListDetailProps) {
  const narrow = useNarrowScreen()
  const open = detail !== null
  return (
    <div className="flex h-full min-h-0 gap-3 px-2 pb-2 md:pr-3 md:pb-3 md:pl-1">
      {narrow && open ? null : (
        <section className="flex min-h-0 w-full shrink-0 flex-col overflow-hidden rounded-2xl bg-card shadow-card md:w-80 lg:w-96">
          {list}
        </section>
      )}
      {narrow && !open ? null : (
        <section className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden rounded-2xl bg-card shadow-card">
          {narrow ? (
            <div className="border-b px-1.5 py-1">
              <Button variant="ghost" onClick={onBack}>
                <ArrowLeftIcon />
                Kembali ke daftar
              </Button>
            </div>
          ) : null}
          <div className="min-h-0 flex-1 overflow-y-auto">{open ? detail : empty}</div>
        </section>
      )}
    </div>
  )
}

interface ListRowProps {
  title: string
  selected: boolean
  badges: ReactNode
  children: ReactNode
  onOpen: () => void
}

export function ListRow({ title, selected, badges, children, onOpen }: ListRowProps) {
  return (
    <li>
      <button
        type="button"
        aria-current={selected ? 'true' : undefined}
        className={`w-full space-y-1.5 rounded-xl p-3 text-left ${selected ? 'bg-accent forced-colors:outline-2' : 'hover:bg-secondary'}`}
        onClick={onOpen}
      >
        <span className="line-clamp-2 text-sm font-semibold">{title}</span>
        <span className="flex flex-wrap items-center gap-1.5">{badges}</span>
        <span className="block truncate text-xs text-muted-foreground">{children}</span>
      </button>
    </li>
  )
}
