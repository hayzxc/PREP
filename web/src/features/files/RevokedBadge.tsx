import { AccessBadge } from '@/components/StatusBadges'
import { useFileRevoked, type ListedFile } from './revoked'

export function RevokedBadge({ file }: { file: ListedFile }) {
  return useFileRevoked(file) ? <AccessBadge revoked /> : null
}
