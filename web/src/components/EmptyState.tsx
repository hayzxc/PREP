import type { ReactNode } from 'react'

interface EmptyStateProps {
  title: string
  children?: ReactNode
}

export function EmptyState({ title, children }: EmptyStateProps) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-2 p-6 text-center text-sm text-muted-foreground">
      <svg viewBox="0 0 160 110" fill="none" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" aria-hidden className="mb-1 w-32">
        <path d="M14 98h132" className="stroke-border" />
        <path d="M30 70V34a14 14 0 0 1 14-14h36a14 14 0 0 1 0 28H42z" className="fill-accent stroke-brand" />
        <path d="M50 34h.1M64 34h.1M78 34h.1" strokeWidth="6" className="stroke-brand" />
        <path d="M130 88V62a12 12 0 0 0-12-12H96a12 12 0 0 0 0 24h26z" className="fill-warning-soft stroke-warning" />
        <path d="M98 62h20" className="stroke-warning" />
      </svg>
      <p className="text-base font-semibold text-foreground">{title}</p>
      {children}
    </div>
  )
}
