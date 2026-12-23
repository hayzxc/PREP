import { UsersRoundIcon } from 'lucide-react'
import { useState } from 'react'
import { useAdminChannels, useDivisions, useUserDirectory } from '@/api/queries'
import type { Conversation, Profile } from '@/api/schemas'
import { ChannelIcon } from '@/components/ChannelIcon'
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice } from '@/components/ErrorNotice'
import { RowActions } from '@/components/RowActions'
import { Button } from '@/components/ui/button'
import { MembersDialog } from '@/features/chat/MembersDialog'
import { NewChannelDialog } from '@/features/chat/NewConversationDialogs'
import { toastInfo } from '@/stores/toast'

function typeLabel(conversation: Conversation): string {
  if (conversation.type === 'cross') {
    return 'Antar divisi'
  }
  return conversation.is_default ? 'Divisi (otomatis)' : 'Divisi'
}

function channelName(channel: Conversation): string {
  return channel.name ?? 'Channel tanpa nama'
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

  const columns: Column<Conversation>[] = [
    {
      header: 'Nama',
      cell: (channel) => (
        <span className="flex items-center gap-2.5">
          <ChannelIcon channelId={channel.id} className="size-8" />
          {channelName(channel)}
        </span>
      ),
      kind: 'lead',
    },
    { header: 'Jenis', cell: typeLabel },
    { header: 'Divisi', cell: (channel) => divisionName(channel.division_id) },
    { header: 'Anggota', cell: (channel) => channel.member_ids.length, kind: 'number' },
  ]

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
      {channels.isPending ? <p className="text-sm text-muted-foreground">Memuat channel...</p> : null}
      {channels.isError ? <ErrorNotice error={channels.error} onRetry={() => void channels.refetch()} /> : null}
      {channels.data ? (
        <DataTable
          label="Channel"
          columns={columns}
          rows={channels.data}
          rowKey={(row) => row.id}
          actions={(row) => (
            <RowActions
              name={channelName(row)}
              actions={[
                {
                  label: row.is_default ? 'Lihat anggota' : 'Kelola anggota',
                  icon: UsersRoundIcon,
                  onSelect: () => {
                    setManagingId(row.id)
                  },
                },
              ]}
            />
          )}
          empty="Belum ada channel."
        />
      ) : null}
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
