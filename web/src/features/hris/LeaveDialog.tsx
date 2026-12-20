import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { createLeave } from '@/api/endpoints'
import { hrisQueryKeys, queryKeys, useUserDirectory } from '@/api/queries'
import type { LeaveType, Profile } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { leaveTypeLabels, roleLabels } from '@/lib/format'
import { toastInfo } from '@/stores/toast'
import { LeaveBalanceText } from './LeaveBalanceText'
import { leaveApproverCandidates } from './permissions'

type LeaveKind = 'leave' | 'absence'

const absenceTypes: readonly LeaveType[] = ['sick', 'other']

function LeaveDialog({ me, kind, onClose }: { me: Profile; kind: LeaveKind; onClose: () => void }) {
  const client = useQueryClient()
  const { users } = useUserDirectory()
  const [type, setType] = useState<LeaveType>(kind === 'leave' ? 'annual' : 'sick')
  const [startDate, setStartDate] = useState('')
  const [endDate, setEndDate] = useState('')
  const [reason, setReason] = useState('')
  const [approverId, setApproverId] = useState('')
  const picksApprover = me.role !== 'head'
  const mutation = useMutation({
    mutationFn: () =>
      createLeave({
        leave_type: type,
        start_date: startDate,
        end_date: endDate,
        reason: reason.trim(),
        approver_id: picksApprover ? approverId : undefined,
      }),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: hrisQueryKeys.allLeaves })
      void client.invalidateQueries({ queryKey: queryKeys.approvals })
      toastInfo('Pengajuan dikirim.')
      onClose()
    },
  })
  const incomplete = startDate === '' || endDate === '' || reason.trim() === '' || (picksApprover && approverId === '')

  function submit(event: SubmitEvent) {
    event.preventDefault()
    mutation.mutate()
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{kind === 'leave' ? 'Ajukan cuti' : 'Ajukan izin tidak masuk'}</DialogTitle>
          <DialogDescription>
            {picksApprover ? 'Pengajuan dikirim ke penyetuju yang Anda pilih.' : 'Pengajuan kepala divisi diputuskan oleh admin.'}
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          {kind === 'leave' ? <LeaveBalanceText /> : null}
          {kind === 'absence' ? (
            <div className="space-y-1.5">
              <Label htmlFor="leave-type">Jenis izin</Label>
              <NativeSelect
                id="leave-type"
                className="w-full"
                value={type}
                onChange={(event) => {
                  const next = absenceTypes.find((option) => option === event.target.value)
                  if (next) {
                    setType(next)
                  }
                }}
              >
                {absenceTypes.map((option) => (
                  <NativeSelectOption key={option} value={option}>
                    {leaveTypeLabels[option]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
          ) : null}
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1.5">
              <Label htmlFor="leave-start">Tanggal mulai</Label>
              <Input
                id="leave-start"
                type="date"
                required
                value={startDate}
                onChange={(event) => {
                  const next = event.target.value
                  setStartDate(next)
                  if (endDate < next) {
                    setEndDate(next)
                  }
                }}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="leave-end">Tanggal selesai</Label>
              <Input
                id="leave-end"
                type="date"
                required
                min={startDate === '' ? undefined : startDate}
                value={endDate}
                onChange={(event) => {
                  setEndDate(event.target.value)
                }}
              />
            </div>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="leave-reason">Alasan</Label>
            <Textarea
              id="leave-reason"
              required
              maxLength={2000}
              value={reason}
              onChange={(event) => {
                setReason(event.target.value)
              }}
            />
          </div>
          {picksApprover ? (
            <div className="space-y-1.5">
              <Label htmlFor="leave-approver">Penyetuju</Label>
              <NativeSelect
                id="leave-approver"
                className="w-full"
                required
                value={approverId}
                onChange={(event) => {
                  setApproverId(event.target.value)
                }}
              >
                <NativeSelectOption value="">Pilih penyetuju</NativeSelectOption>
                {leaveApproverCandidates(users, me).map((user) => (
                  <NativeSelectOption key={user.id} value={user.id}>
                    {`${user.name} (${roleLabels[user.role]})`}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
          ) : null}
          <InlineError error={mutation.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={incomplete || mutation.isPending}>
              Ajukan
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function LeaveButtons({ me }: { me: Profile }) {
  const [kind, setKind] = useState<LeaveKind | null>(null)
  return (
    <div className="flex flex-wrap gap-2">
      <Button
        size="sm"
        onClick={() => {
          setKind('leave')
        }}
      >
        Ajukan cuti
      </Button>
      <Button
        size="sm"
        variant="outline"
        onClick={() => {
          setKind('absence')
        }}
      >
        Ajukan izin
      </Button>
      {kind !== null ? (
        <LeaveDialog
          me={me}
          kind={kind}
          onClose={() => {
            setKind(null)
          }}
        />
      ) : null}
    </div>
  )
}
