import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { cancelApproval, decideApproval } from '@/api/endpoints'
import { queryKeys, useApproval } from '@/api/queries'
import type { ApprovalDecision, ApprovalDetail as ApprovalDetailData, Profile } from '@/api/schemas'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Facts } from '@/components/Facts'
import { ApprovalStatusBadge } from '@/components/StatusBadges'
import { Timeline, TimelineItem } from '@/components/Timeline'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { approvalStatusLabels, formatDateTime } from '@/lib/format'
import { approverLabel, canCancel, canDecide } from './permissions'

function historyText(entry: ApprovalDetailData['history'][number]): string {
  if (entry.from_status === null) {
    return 'membuat pengajuan'
  }
  return `mengubah status: ${approvalStatusLabels[entry.from_status]} menjadi ${approvalStatusLabels[entry.to_status]}`
}

interface ApprovalDetailProps {
  approvalId: string
  me: Profile
  nameOf: (userId: string) => string
}

export function ApprovalDetail({ approvalId, me, nameOf }: ApprovalDetailProps) {
  const client = useQueryClient()
  const approval = useApproval(approvalId)
  const [note, setNote] = useState('')
  const [noteError, setNoteError] = useState<string | null>(null)
  const refresh = () => client.invalidateQueries({ queryKey: queryKeys.approvals })
  const decide = useMutation({
    mutationFn: (status: ApprovalDecision) => decideApproval(approvalId, status, note.trim() === '' ? undefined : note.trim()),
    onSettled: refresh,
  })
  const cancel = useMutation({ mutationFn: () => cancelApproval(approvalId), onSettled: refresh })

  if (approval.isPending) {
    return <p className="p-6 text-sm text-muted-foreground">Memuat pengajuan...</p>
  }
  if (approval.isError) {
    return (
      <div className="p-6">
        <ErrorNotice error={approval.error} onRetry={() => void approval.refetch()} />
      </div>
    )
  }
  const detail = approval.data
  const busy = decide.isPending || cancel.isPending

  function submit(status: ApprovalDecision) {
    if (status === 'rejected' && note.trim() === '') {
      setNoteError('Catatan wajib diisi saat menolak.')
      return
    }
    setNoteError(null)
    if (window.confirm(`${status === 'approved' ? 'Setujui' : 'Tolak'} pengajuan ini? Keputusan tidak bisa diubah.`)) {
      decide.mutate(status)
    }
  }

  return (
    <div className="max-w-4xl space-y-6 p-4 md:p-6">
      <div className="flex flex-wrap items-start gap-x-3 gap-y-2">
        <h2 className="min-w-48 flex-1 text-xl font-semibold tracking-tight break-words">{detail.title}</h2>
        <ApprovalStatusBadge status={detail.status} />
      </div>
      <Facts
        items={[
          ['Diajukan oleh', nameOf(detail.requester_id)],
          ['Diajukan pada', formatDateTime(detail.created_at)],
          ['Penyetuju', approverLabel(detail, detail.decided_by, nameOf)],
        ]}
      />
      {detail.description ? <p className="max-w-[70ch] text-sm break-words whitespace-pre-wrap">{detail.description}</p> : null}

      {canDecide(me, detail) ? (
        <section className="space-y-2 rounded-xl bg-muted p-4">
          <h3 className="text-base font-semibold">Keputusan</h3>
          <Label htmlFor="approval-note">Catatan (wajib jika menolak)</Label>
          <Textarea
            id="approval-note"
            maxLength={2000}
            value={note}
            onChange={(event) => {
              setNote(event.target.value)
            }}
          />
          {noteError ? (
            <p role="alert" className="text-sm text-destructive">
              {noteError}
            </p>
          ) : null}
          <div className="flex gap-2">
            <Button
              disabled={busy}
              onClick={() => {
                submit('approved')
              }}
            >
              Setujui
            </Button>
            <Button
              variant="destructive"
              disabled={busy}
              onClick={() => {
                submit('rejected')
              }}
            >
              Tolak
            </Button>
          </div>
        </section>
      ) : null}
      {canCancel(me, detail) ? (
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => {
            if (window.confirm('Batalkan pengajuan ini?')) {
              cancel.mutate()
            }
          }}
        >
          Batalkan pengajuan
        </Button>
      ) : null}
      <InlineError error={decide.error ?? cancel.error} />

      <section>
        <h3 className="mb-2 text-base font-semibold">Riwayat</h3>
        <Timeline>
          {detail.history.map((entry) => (
            <TimelineItem key={entry.id} at={entry.created_at} note={entry.note}>
              {entry.from_status === 'pending' && entry.to_status === 'pending' ? (
                <>
                  Dialihkan oleh <span className="font-medium">{entry.actor_name}</span>
                </>
              ) : (
                <>
                  <span className="font-medium">{entry.actor_name}</span> {historyText(entry)}
                </>
              )}
            </TimelineItem>
          ))}
        </Timeline>
      </section>
    </div>
  )
}
