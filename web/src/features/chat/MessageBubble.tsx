import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

interface MessageBubbleProps {
  own: boolean
  sender: string
  senderClass?: string
  showSender: boolean
  footer: ReactNode
  className?: string
  children: ReactNode
}

export function MessageBubble({ own, sender, senderClass, showSender, footer, className, children }: MessageBubbleProps) {
  return (
    <div
      data-bubble={own ? 'own' : 'other'}
      className={cn(
        'max-w-[min(82%,38rem)] min-w-0 rounded-2xl px-3 py-2 ring-ring group-data-[state=open]:ring-2',
        own ? 'rounded-tr-sm bg-bubble-own' : 'rounded-tl-sm bg-bubble-other',
        className,
      )}
    >
      <p className={showSender && !own ? cn('mb-0.5 text-xs font-semibold', senderClass) : 'sr-only'}>{sender}</p>
      {children}
      <div className="mt-0.5 text-right text-[0.6875rem] leading-none text-bubble-meta">{footer}</div>
    </div>
  )
}
