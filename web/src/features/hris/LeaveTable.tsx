import { useMutation, useQueryClient } from '@tanstack/react-query'
import { cancelApproval, type LeaveScope } from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { hrisQueryKeys, queryKeys, useLeaves, useUserDirectory } from '@/api/queries'
import type { LeaveRequest, Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { ApprovalStatusBadge } from '@/features/approvals/ApprovalStatusBadge'
import { formatDateRange, leaveTypeLabels } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'
import { canCancelLeave } from './permissions'

function approverName(leave: LeaveRequest, nameOf: (userId: string) => string): string {
  const userId = leave.reviewed_by ?? leave.approver_id
  return userId === null ? 'Admin' : nameOf(userId)
}

export function LeaveTable({ me, scope }: { me: Profile; scope: LeaveScope }) {
  const client = useQueryClient()
  const leaves = useLeaves(scope)
  const { nameOf } = useUserDirectory()
  const cancel = useMutation({
    mutationFn: (approvalId: string) => cancelApproval(approvalId),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: hrisQueryKeys.allLeaves })
      void client.invalidateQueries({ queryKey: queryKeys.approvals })
      toastInfo('Pengajuan dibatalkan.')
    },
    onError: (error) => {
      toastError(describeError(error))
    },
  })

  if (leaves.isPending) {
    return <p className="text-sm text-muted-foreground">Memuat pengajuan...</p>
  }
  if (leaves.isError) {
    return <ErrorNotice error={leaves.error} onRetry={() => void leaves.refetch()} />
  }
  if (leaves.data.length === 0) {
    return <p className="text-sm text-muted-foreground">Belum ada pengajuan cuti atau izin.</p>
  }

  return (
    <Table>
      <TableHeader>
        <TableRow>
          {scope === 'all' ? <TableHead>Karyawan</TableHead> : null}
          <TableHead>Jenis</TableHead>
          <TableHead>Tanggal</TableHead>
          <TableHead>Durasi</TableHead>
          <TableHead>Alasan</TableHead>
          <TableHead>Penyetuju</TableHead>
          <TableHead>Status</TableHead>
          {scope === 'mine' ? <TableHead className="text-right">Aksi</TableHead> : null}
        </TableRow>
      </TableHeader>
      <TableBody>
        {leaves.data.map((leave) => {
          const approvalId = canCancelLeave(me, leave) ? leave.approval_id : null
          return (
            <TableRow key={leave.id}>
              {scope === 'all' ? <TableCell className="font-medium">{leave.user_name}</TableCell> : null}
              <TableCell>{leaveTypeLabels[leave.leave_type]}</TableCell>
              <TableCell>{formatDateRange(leave.start_date, leave.end_date)}</TableCell>
              <TableCell>{leave.days_count} hari</TableCell>
              <TableCell className="max-w-xs whitespace-normal">
                {leave.reason}
                {leave.review_note !== null ? <p className="text-xs text-muted-foreground">Catatan: {leave.review_note}</p> : null}
              </TableCell>
              <TableCell>{approverName(leave, nameOf)}</TableCell>
              <TableCell>
                <ApprovalStatusBadge status={leave.status} />
              </TableCell>
              {scope === 'mine' ? (
                <TableCell className="text-right">
                  {approvalId !== null ? (
                    <Button
                      size="xs"
                      variant="outline"
                      disabled={cancel.isPending}
                      onClick={() => {
                        cancel.mutate(approvalId)
                      }}
                    >
                      Batalkan
                    </Button>
                  ) : null}
                </TableCell>
              ) : null}
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
