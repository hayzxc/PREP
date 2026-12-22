import { Badge } from '@/components/ui/badge'
import { useFileRevoked, type ListedFile } from './revoked'

export function RevokedBadge({ file }: { file: ListedFile }) {
  return useFileRevoked(file) ? <Badge variant="destructive">Akses dicabut</Badge> : null
}
