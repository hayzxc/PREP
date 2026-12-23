import { useMutation, useQueryClient } from '@tanstack/react-query'
import { cancelApproval, type LeaveScope } from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { hrisQueryKeys, queryKeys, useLeaves, useUserDirectory } from '@/api/queries'
import type { LeaveRequest, Profile } from '@/api/schemas'
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { PersonCell } from '@/components/PersonCell'
import { ApprovalStatusBadge, LeaveTypeBadge } from '@/components/StatusBadges'
import { approverLabel } from '@/features/approvals/permissions'
import { formatDateRange } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'
import { canCancelLeave } from './permissions'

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

  const columns: Column<LeaveRequest>[] = [
    { header: 'Jenis', cell: (leave) => <LeaveTypeBadge type={leave.leave_type} />, kind: scope === 'mine' ? 'lead' : undefined },
    { header: 'Tanggal', cell: (leave) => formatDateRange(leave.start_date, leave.end_date) },
    { header: 'Durasi', cell: (leave) => `${String(leave.days_count)} hari` },
    {
      header: 'Alasan',
      cell: (leave) => (
        <>
          {leave.reason}
          {leave.review_note !== null ? <p className="text-xs text-muted-foreground">Catatan: {leave.review_note}</p> : null}
        </>
      ),
      kind: 'long',
    },
    { header: 'Penyetuju', cell: (leave) => approverLabel(leave, leave.reviewed_by, nameOf) },
    { header: 'Status', cell: (leave) => <ApprovalStatusBadge status={leave.status} /> },
  ]
  const employee: Column<LeaveRequest> = {
    header: 'Karyawan',
    cell: (leave) => <PersonCell userId={leave.user_id} name={leave.user_name} />,
    kind: 'lead',
  }

  function cancelButton(leave: LeaveRequest) {
    const approvalId = canCancelLeave(me, leave) ? leave.approval_id : null
    return approvalId === null ? null : (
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
    )
  }

  return (
    <DataTable
      label="Pengajuan cuti dan izin"
      columns={scope === 'all' ? [employee, ...columns] : columns}
      rows={leaves.data}
      rowKey={(leave) => leave.id}
      actions={scope === 'mine' ? cancelButton : undefined}
      empty="Belum ada pengajuan cuti atau izin."
    />
  )
}
