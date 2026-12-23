import { useUsers } from '@/api/queries'
import { UserAvatar } from './UserAvatar'

interface PersonAvatarProps {
  userId: string
  name: string
  className?: string
}

export function PersonAvatar(props: PersonAvatarProps) {
  const users = useUsers()
  return <UserAvatar {...props} avatarId={users.data?.find((user) => user.id === props.userId)?.avatar_id} />
}
