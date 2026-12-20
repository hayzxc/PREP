import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { createApproval } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import type { Approval, Profile, User } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { roleLabels } from '@/lib/format'
import { approverCandidates } from './permissions'

interface CreateApprovalDialogProps {
  me: Profile
  users: User[]
  onClose: () => void
  onCreated: (approval: Approval) => void
}

export function CreateApprovalDialog({ me, users, onClose, onCreated }: CreateApprovalDialogProps) {
  const client = useQueryClient()
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [approverId, setApproverId] = useState('')
  const picksApprover = me.role !== 'head'
  const mutation = useMutation({
    mutationFn: () =>
      createApproval({
        title: title.trim(),
        description: description.trim() === '' ? undefined : description.trim(),
        approver_id: picksApprover ? approverId : undefined,
      }),
    onSuccess: (approval) => {
      void client.invalidateQueries({ queryKey: queryKeys.approvals })
      onCreated(approval)
    },
  })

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
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Buat pengajuan</DialogTitle>
          <DialogDescription>
            {picksApprover
              ? 'Hanya Anda dan penyetuju yang Anda pilih yang bisa melihat pengajuan ini.'
              : 'Pengajuan kepala divisi diputuskan oleh admin. Hanya Anda dan admin yang bisa melihatnya.'}
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <div className="space-y-1.5">
            <Label htmlFor="approval-title">Judul</Label>
            <Input
              id="approval-title"
              required
              maxLength={200}
              value={title}
              onChange={(event) => {
                setTitle(event.target.value)
              }}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="approval-description">Keterangan (opsional)</Label>
            <Textarea
              id="approval-description"
              maxLength={10000}
              value={description}
              onChange={(event) => {
                setDescription(event.target.value)
              }}
            />
          </div>
          {picksApprover ? (
            <div className="space-y-1.5">
              <Label htmlFor="approval-approver">Penyetuju</Label>
              <NativeSelect
                id="approval-approver"
                className="w-full"
                required
                value={approverId}
                onChange={(event) => {
                  setApproverId(event.target.value)
                }}
              >
                <NativeSelectOption value="">Pilih penyetuju</NativeSelectOption>
                {approverCandidates(users, me).map((user) => (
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
            <Button type="submit" disabled={title.trim() === '' || (picksApprover && approverId === '') || mutation.isPending}>
              Ajukan
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
