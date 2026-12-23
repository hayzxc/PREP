import { useState } from 'react'
import { avatarUrl } from '@/api/endpoints'
import { identityClass } from '@/lib/identity'
import { cn } from '@/lib/utils'

interface UserAvatarProps {
  userId: string
  name: string
  avatarId: string | null | undefined
  className?: string
}

function initialsOf(name: string): string {
  const words = name.trim().split(/\s+/)
  const letters = words.length > 1 ? [words[0], words[words.length - 1]] : [words[0]]
  return letters
    .map((word) => word?.charAt(0) ?? '')
    .join('')
    .toUpperCase()
}

export function UserAvatar({ userId, name, avatarId, className }: UserAvatarProps) {
  const [brokenId, setBrokenId] = useState<string | null>(null)
  if (avatarId !== null && avatarId !== undefined && avatarId !== brokenId) {
    return (
      <img
        src={avatarUrl(userId, avatarId)}
        alt=""
        className={cn('size-9 shrink-0 rounded-full bg-muted object-cover', className)}
        onError={() => {
          setBrokenId(avatarId)
        }}
      />
    )
  }
  return (
    <span
      aria-hidden
      className={cn(
        'flex size-9 shrink-0 items-center justify-center rounded-full text-xs font-semibold',
        identityClass(userId),
        className,
      )}
    >
      {initialsOf(name)}
    </span>
  )
}
