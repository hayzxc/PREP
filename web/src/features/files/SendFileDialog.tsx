import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState, type SubmitEvent } from 'react'
import { uploadFile } from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { queryKeys } from '@/api/queries'
import type { Profile, User } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { UserPicker } from '@/components/UserPicker'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { catchUpLoaded } from '@/features/chat/sync'
import { formatBytes } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'

interface SendFileDialogProps {
  me: Profile
  users: User[]
  onClose: () => void
}

export function SendFileDialog({ me, users, onClose }: SendFileDialogProps) {
  const client = useQueryClient()
  const [recipientIds, setRecipientIds] = useState<string[]>([])
  const [body, setBody] = useState('')
  const [file, setFile] = useState<File | null>(null)
  const [formError, setFormError] = useState<string | null>(null)
  const recipients = users.filter((user) => user.is_active && user.id !== me.id)

  const mounted = useRef(false)
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
    }
  }, [])

  const mutation = useMutation({
    mutationFn: (input: { file: File; userIds: string[] }) =>
      uploadFile({ target: { kind: 'users', userIds: input.userIds }, file: input.file, body, clientMsgId: crypto.randomUUID() }),
    onSuccess: (result, input) => {
      toastInfo(`${result.file.original_name} terkirim ke ${String(input.userIds.length)} orang.`)
      void client.invalidateQueries({ queryKey: queryKeys.conversations })
      void catchUpLoaded(me.id)
      if (mounted.current) {
        onClose()
      }
    },
    onError: (error) => {
      if (!mounted.current) {
        toastError(describeError(error))
      }
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (recipientIds.length === 0) {
      setFormError('Pilih minimal satu penerima.')
      return
    }
    if (file === null) {
      setFormError('Pilih file yang akan dikirim.')
      return
    }
    setFormError(null)
    mutation.mutate({ file, userIds: recipientIds })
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
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Kirim file ke beberapa orang</DialogTitle>
          <DialogDescription>Tiap penerima mendapat file ini lewat pesan langsung. File dipindai virus sebelum dikirim.</DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
          <fieldset className="space-y-4" disabled={mutation.isPending}>
            <UserPicker users={recipients} selected={recipientIds} onChange={setRecipientIds} />
            <div className="space-y-1.5">
              <Label htmlFor="send-file-body">Pesan pendamping (opsional)</Label>
              <Textarea
                id="send-file-body"
                maxLength={4000}
                value={body}
                onChange={(event) => {
                  setBody(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="send-file-file">File</Label>
              <Input
                id="send-file-file"
                type="file"
                onChange={(event) => {
                  setFile(event.target.files?.[0] ?? null)
                }}
              />
              {file ? <p className="text-xs text-muted-foreground">{formatBytes(file.size)}</p> : null}
            </div>
          </fieldset>
          {mutation.isPending ? (
            <p className="text-xs text-muted-foreground">Dialog boleh ditutup. Pengiriman tetap berjalan selama aplikasi terbuka.</p>
          ) : null}
          {formError ? (
            <p role="alert" className="text-sm text-destructive">
              {formError}
            </p>
          ) : null}
          <InlineError error={mutation.error} />
          <Button type="submit" disabled={mutation.isPending}>
            {mutation.isPending ? 'Mengunggah dan memindai...' : 'Kirim'}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
