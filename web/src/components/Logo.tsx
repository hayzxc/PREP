import { cn } from '@/lib/utils'

export function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" aria-hidden className={cn('size-8 shrink-0', className)}>
      <rect width="32" height="32" rx="9" className="fill-primary" />
      <path
        d="M8.5 27V12.6a6.4 6.4 0 0 1 6.4-6.4h3.2a6.4 6.4 0 0 1 0 12.8h-4.3v3.4z"
        className="fill-primary-foreground"
      />
      <path d="M14.4 12.6h4" strokeWidth="3.4" strokeLinecap="round" className="stroke-primary" />
    </svg>
  )
}
