import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { addConversationMember, removeConversationMember } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import type { Conversation, Profile, User } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { roleLabels } from '@/lib/format'
import { useChatStore } from '@/stores/chat'
import { canManageMembers, eligibleMembers } from './permissions'

interface MembersDialogProps {
  conversation: Conversation
  me: Profile
  byId: Map<string, User>
  onClose: () => void
}

export function MembersDialog({ conversation, me, byId, onClose }: MembersDialogProps) {
  const client = useQueryClient()
  const presence = useChatStore((state) => state.presence)
  const manage = canManageMembers(me, conversation)
  const [candidate, setCandidate] = useState('')
  const memberSet = new Set(conversation.member_ids)
  const channelType = conversation.type === 'division' ? 'division' : 'cross'
  const candidates = eligibleMembers([...byId.values()], channelType, conversation.division_id).filter(
    (user) => !memberSet.has(user.id),
  )

  const add = useMutation({
    mutationFn: (userId: string) => addConversationMember(conversation.id, userId),
    onSuccess: () => {
      setCandidate('')
      void client.invalidateQueries({ queryKey: queryKeys.conversations })
      void client.invalidateQueries({ queryKey: queryKeys.adminChannels })
    },
  })
  const remove = useMutation({
    mutationFn: (userId: string) => removeConversationMember(conversation.id, userId),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: queryKeys.conversations })
      void client.invalidateQueries({ queryKey: queryKeys.adminChannels })
    },
  })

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
          <DialogTitle>Anggota {conversation.name ?? 'channel'}</DialogTitle>
          <DialogDescription>
            {conversation.is_default
              ? 'Anggota channel divisi otomatis diatur sistem: semua user divisi itu.'
              : manage
                ? 'Anda bisa menambah atau mengeluarkan anggota.'
                : 'Hanya admin atau kepala divisi pemilik channel yang bisa mengubah anggota.'}
          </DialogDescription>
        </DialogHeader>
        <ul className="max-h-72 divide-y overflow-y-auto rounded-lg border">
          {conversation.member_ids.map((id) => {
            const user = byId.get(id)
            return (
              <li key={id} className="flex items-center gap-2 px-3 py-2 text-sm">
                <span
                  className={`size-2 rounded-full ${presence[id] === true ? 'bg-emerald-500' : 'bg-muted-foreground/30'}`}
                  aria-label={presence[id] === true ? 'Online' : 'Offline'}
                />
                <span className="flex-1">
                  {user?.name ?? 'Pengguna tidak dikenal'}
                  {id === me.id ? ' (Anda)' : ''}
                </span>
                <span className="text-xs text-muted-foreground">{user ? roleLabels[user.role] : ''}</span>
                {manage ? (
                  <Button
                    size="xs"
                    variant="ghost"
                    disabled={remove.isPending}
                    onClick={() => {
                      remove.mutate(id)
                    }}
                  >
                    Keluarkan
                  </Button>
                ) : null}
              </li>
            )
          })}
        </ul>
        {manage ? (
          <div className="flex items-center gap-2">
            <NativeSelect
              aria-label="Pilih anggota baru"
              className="flex-1"
              value={candidate}
              onChange={(event) => {
                setCandidate(event.target.value)
              }}
            >
              <NativeSelectOption value="">Pilih pengguna</NativeSelectOption>
              {candidates.map((user) => (
                <NativeSelectOption key={user.id} value={user.id}>
                  {user.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
            <Button
              disabled={candidate === '' || add.isPending}
              onClick={() => {
                add.mutate(candidate)
              }}
            >
              Tambah
            </Button>
          </div>
        ) : null}
        <InlineError error={add.error ?? remove.error} />
      </DialogContent>
    </Dialog>
  )
}
