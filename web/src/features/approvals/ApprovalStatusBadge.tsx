import type { ApprovalStatus } from '@/api/schemas'
import { Badge } from '@/components/ui/badge'
import { approvalStatusLabels } from '@/lib/format'

const variants = { pending: 'default', approved: 'secondary', rejected: 'destructive', cancelled: 'outline' } as const

export function ApprovalStatusBadge({ status }: { status: ApprovalStatus }) {
  return <Badge variant={variants[status]}>{approvalStatusLabels[status]}</Badge>
}
