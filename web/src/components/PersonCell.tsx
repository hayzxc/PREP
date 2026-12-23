import { PersonAvatar } from '@/components/PersonAvatar'

export function PersonCell({ userId, name }: { userId: string; name: string }) {
  return (
    <span className="flex items-center gap-2.5">
      <PersonAvatar userId={userId} name={name} className="size-8" />
      {name}
    </span>
  )
}
