import type { Conversation, User } from '@/api/schemas'
import { ChannelIcon } from '@/components/ChannelIcon'
import { UserAvatar } from '@/components/UserAvatar'
import { useChatStore } from '@/stores/chat'
import { dmPartner } from './permissions'

interface ConversationIconProps {
  conversation: Conversation
  selfId: string
  byId: Map<string, User>
  nameOf: (userId: string) => string
}

export function ConversationIcon({ conversation, selfId, byId, nameOf }: ConversationIconProps) {
  const partner = dmPartner(conversation, selfId)
  const online = useChatStore((state) => partner !== null && state.presence[partner] === true)
  if (partner === null) {
    return <ChannelIcon channelId={conversation.id} />
  }
  return (
    <span className="relative shrink-0">
      <UserAvatar userId={partner} name={nameOf(partner)} avatarId={byId.get(partner)?.avatar_id} />
      <span
        className={`absolute -right-px -bottom-px size-3 rounded-full border-2 ${online ? 'border-card bg-online' : 'border-input bg-card'}`}
        role="img"
        aria-label={online ? 'Online' : 'Offline'}
      />
    </span>
  )
}
