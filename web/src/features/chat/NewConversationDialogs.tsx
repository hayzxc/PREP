import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { createChannel, createDirectMessage } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import type { Conversation, Profile, User } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { UserPicker } from '@/components/UserPicker'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { roleLabels } from '@/lib/format'
import { channelTypesFor, eligibleMembers, type ChannelType } from './permissions'

interface DialogProps {
  me: Profile
  users: User[]
  onClose: () => void
  onCreated: (conversation: Conversation) => void
}

function upsertConversation(list: Conversation[] | undefined, conversation: Conversation): Conversation[] {
  return [conversation, ...(list ?? []).filter((item) => item.id !== conversation.id)]
}

export function NewDirectMessageDialog({ me, users, onClose, onCreated }: DialogProps) {
  const client = useQueryClient()
  const [userId, setUserId] = useState('')
  const options = users.filter((user) => user.is_active && user.id !== me.id)
  const mutation = useMutation({
    mutationFn: () => createDirectMessage(userId),
    onSuccess: (conversation) => {
      client.setQueryData<Conversation[]>(queryKeys.conversations, (list) => upsertConversation(list, conversation))
      onCreated(conversation)
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (userId !== '') {
      mutation.mutate()
    }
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
          <DialogTitle>Pesan langsung baru</DialogTitle>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <div className="space-y-1.5">
            <Label htmlFor="dm-user">Kirim ke</Label>
            <NativeSelect
              id="dm-user"
              className="w-full"
              value={userId}
              onChange={(event) => {
                setUserId(event.target.value)
              }}
            >
              <NativeSelectOption value="">Pilih pengguna</NativeSelectOption>
              {options.map((user) => (
                <NativeSelectOption key={user.id} value={user.id}>
                  {user.name} ({roleLabels[user.role]})
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </div>
          <InlineError error={mutation.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={userId === '' || mutation.isPending}>
              Mulai
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const channelTypeLabels: Record<ChannelType, string> = {
  division: 'Channel divisi',
  cross: 'Channel antar divisi',
}

export function NewChannelDialog({ me, users, onClose, onCreated }: DialogProps) {
  const client = useQueryClient()
  const types = channelTypesFor(me.role)
  const [type, setType] = useState<ChannelType>(types[0] ?? 'cross')
  const [name, setName] = useState('')
  const [memberIds, setMemberIds] = useState<string[]>([])
  const candidates = eligibleMembers(users, type, me.division_id).filter((user) => me.role === 'admin' || user.id !== me.id)
  const mutation = useMutation({
    mutationFn: () =>
      createChannel({
        type,
        name: name.trim(),
        member_ids: memberIds.filter((id) => candidates.some((user) => user.id === id)),
      }),
    onSuccess: (conversation) => {
      void client.invalidateQueries({ queryKey: queryKeys.conversations })
      onCreated(conversation)
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (name.trim() !== '') {
      mutation.mutate()
    }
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
          <DialogTitle>Channel baru</DialogTitle>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          {types.length > 1 ? (
            <div className="space-y-1.5">
              <Label htmlFor="channel-type">Jenis</Label>
              <NativeSelect
                id="channel-type"
                className="w-full"
                value={type}
                onChange={(event) => {
                  const next = types.find((item) => item === event.target.value)
                  if (next) {
                    setType(next)
                    setMemberIds([])
                  }
                }}
              >
                {types.map((item) => (
                  <NativeSelectOption key={item} value={item}>
                    {channelTypeLabels[item]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">{channelTypeLabels[type]}</p>
          )}
          <div className="space-y-1.5">
            <Label htmlFor="channel-name">Nama channel</Label>
            <Input
              id="channel-name"
              required
              maxLength={100}
              value={name}
              onChange={(event) => {
                setName(event.target.value)
              }}
            />
          </div>
          <div className="space-y-1.5">
            <Label>Anggota</Label>
            <UserPicker users={candidates} selected={memberIds} onChange={setMemberIds} />
            {me.role === 'head' ? <p className="text-xs text-muted-foreground">Anda otomatis ikut sebagai anggota.</p> : null}
            {me.role === 'admin' ? (
              <p className="text-xs text-muted-foreground">Admin tidak otomatis menjadi anggota channel.</p>
            ) : null}
          </div>
          <InlineError error={mutation.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={name.trim() === '' || mutation.isPending}>
              Buat
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
