import { useState } from 'react'
import { useAdminChannels, useDivisions, useUserDirectory } from '@/api/queries'
import type { Conversation, Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { MembersDialog } from '@/features/chat/MembersDialog'
import { NewChannelDialog } from '@/features/chat/NewConversationDialogs'
import { toastInfo } from '@/stores/toast'

function typeLabel(conversation: Conversation): string {
  if (conversation.type === 'cross') {
    return 'Antar divisi'
  }
  return conversation.is_default ? 'Divisi (otomatis)' : 'Divisi'
}

export function ChannelsPanel({ me }: { me: Profile }) {
  const channels = useAdminChannels(true)
  const divisions = useDivisions()
  const { users, byId } = useUserDirectory()
  const [managingId, setManagingId] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const managing = channels.data?.find((channel) => channel.id === managingId) ?? null
  const divisionName = (id: string | null) =>
    id === null ? '-' : (divisions.data?.find((division) => division.id === id)?.name ?? 'Tidak dikenal')

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Admin mengelola anggota channel tanpa menjadi anggota dan tidak bisa membaca isi pesannya.
      </p>
      <Button
        onClick={() => {
          setCreating(true)
        }}
      >
        Buat channel
      </Button>
      {channels.isError ? (
        <ErrorNotice error={channels.error} onRetry={() => void channels.refetch()} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Nama</TableHead>
              <TableHead>Jenis</TableHead>
              <TableHead>Divisi</TableHead>
              <TableHead>Anggota</TableHead>
              <TableHead className="text-right">Aksi</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(channels.data ?? []).map((channel) => (
              <TableRow key={channel.id}>
                <TableCell>{channel.name ?? 'Channel tanpa nama'}</TableCell>
                <TableCell>
                  <Badge variant={channel.is_default ? 'secondary' : 'outline'}>{typeLabel(channel)}</Badge>
                </TableCell>
                <TableCell>{divisionName(channel.division_id)}</TableCell>
                <TableCell>{channel.member_ids.length}</TableCell>
                <TableCell className="text-right">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      setManagingId(channel.id)
                    }}
                  >
                    {channel.is_default ? 'Lihat anggota' : 'Kelola anggota'}
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {channels.isPending ? <p className="text-sm text-muted-foreground">Memuat channel...</p> : null}
      {managing ? (
        <MembersDialog
          conversation={managing}
          me={me}
          byId={byId}
          onClose={() => {
            setManagingId(null)
          }}
        />
      ) : null}
      {creating ? (
        <NewChannelDialog
          me={me}
          users={users}
          onClose={() => {
            setCreating(false)
          }}
          onCreated={(conversation) => {
            setCreating(false)
            toastInfo(`Channel ${conversation.name ?? ''} dibuat.`)
          }}
        />
      ) : null}
    </div>
  )
}
