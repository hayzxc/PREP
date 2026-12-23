import { HashIcon } from 'lucide-react'
import { identityClass } from '@/lib/identity'
import { cn } from '@/lib/utils'

export function ChannelIcon({ channelId, className }: { channelId: string; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn('flex size-9 shrink-0 items-center justify-center rounded-xl', identityClass(channelId), className)}
    >
      <HashIcon className="size-1/2" />
    </span>
  )
}
