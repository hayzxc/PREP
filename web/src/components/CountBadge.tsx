import { cn } from '@/lib/utils'

export function CountBadge({ className, ...props }: React.ComponentProps<'span'>) {
  return (
    <span
      className={cn(
        'min-w-5 shrink-0 rounded-full bg-primary px-1.5 text-center text-xs leading-5 font-semibold text-primary-foreground',
        className,
      )}
      {...props}
    />
  )
}
