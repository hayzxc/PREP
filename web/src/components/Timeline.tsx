import type { ReactNode } from 'react'
import { formatDateTime } from '@/lib/format'

export function Timeline({ children }: { children: ReactNode }) {
  return (
    <ol aria-label="Riwayat" className="text-sm">
      {children}
    </ol>
  )
}

interface TimelineItemProps {
  at: string
  note: string | null
  children: ReactNode
}

export function TimelineItem({ at, note, children }: TimelineItemProps) {
  return (
    <li className="relative pb-4 pl-6 before:absolute before:top-1.5 before:left-1 before:size-2.5 before:rounded-full before:bg-brand not-last:after:absolute not-last:after:top-5 not-last:after:bottom-0 not-last:after:left-2 not-last:after:border-l-2 not-last:after:border-border">
      <p>{children}</p>
      <p className="text-xs text-muted-foreground">{formatDateTime(at)}</p>
      {note ? <p className="mt-1 break-words whitespace-pre-wrap">Catatan: {note}</p> : null}
    </li>
  )
}
