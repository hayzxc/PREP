import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { useApprovalList, useUserDirectory } from '@/api/queries'
import type { ApprovalScope, Profile } from '@/api/schemas'
import { EmptyState } from '@/components/EmptyState'
import { ErrorNotice } from '@/components/ErrorNotice'
import { ListDetail, ListRow } from '@/components/ListDetail'
import { ApprovalStatusBadge } from '@/components/StatusBadges'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { formatDateTime } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { ApprovalDetail } from './ApprovalDetail'
import { CreateApprovalDialog } from './CreateApprovalDialog'
import { approverLabel, canRequestApproval, scopesFor } from './permissions'

const scopeLabels: Record<ApprovalScope, string> = {
  inbox: 'Perlu diputuskan',
  mine: 'Pengajuan saya',
  decided: 'Riwayat keputusan',
}

const emptyTexts: Record<ApprovalScope, string> = {
  inbox: 'Tidak ada pengajuan yang menunggu keputusan Anda.',
  mine: 'Anda belum membuat pengajuan.',
  decided: 'Belum ada pengajuan dari orang lain yang selesai.',
}

export function ApprovalsPage({ me }: { me: Profile }) {
  const scopes = scopesFor(me)
  const [scope, setScope] = useState<ApprovalScope>(scopes[0] ?? 'mine')
  const [creating, setCreating] = useState(false)
  const approvals = useApprovalList(scope)
  const { users, nameOf } = useUserDirectory()
  const selectedId = useNavStore((state) => state.approvalId)
  const openApproval = useNavStore((state) => state.openApproval)
  const items = approvals.data?.pages.flatMap((page) => page.items) ?? []

  const list = (
    <>
      <div className="flex min-h-15 items-center gap-2 py-2 pr-3 pl-4">
        <h1 className="flex-1 text-base font-semibold">Persetujuan</h1>
        {canRequestApproval(me) ? (
          <Button
            onClick={() => {
              setCreating(true)
            }}
          >
            <PlusIcon />
            Buat pengajuan
          </Button>
        ) : null}
      </div>
      <div className="border-b px-3 pb-3">
        <Segmented
          label="Tampilkan"
          options={scopes.map((value) => ({ value, label: scopeLabels[value] }))}
          value={scope}
          onChange={setScope}
        />
      </div>
      <div className="flex-1 overflow-y-auto p-2">
        {approvals.isError ? <ErrorNotice error={approvals.error} onRetry={() => void approvals.refetch()} /> : null}
        {approvals.isPending ? <p className="p-2 text-sm text-muted-foreground">Memuat pengajuan...</p> : null}
        {approvals.isSuccess && items.length === 0 ? <p className="p-2 text-sm text-muted-foreground">{emptyTexts[scope]}</p> : null}
        <ul className="space-y-0.5">
          {items.map((approval) => (
            <ListRow
              key={approval.id}
              title={approval.title}
              selected={selectedId === approval.id}
              badges={<ApprovalStatusBadge status={approval.status} />}
              onOpen={() => {
                openApproval(approval.id)
              }}
            >
              {scope === 'mine'
                ? `Kepada ${approverLabel(approval, approval.decided_by, nameOf)}`
                : `Dari ${nameOf(approval.requester_id)}`}
              , {formatDateTime(approval.created_at)}
            </ListRow>
          ))}
        </ul>
        {approvals.hasNextPage ? (
          <Button
            variant="outline"
            className="mt-2 w-full"
            disabled={approvals.isFetchingNextPage}
            onClick={() => void approvals.fetchNextPage()}
          >
            Muat lebih lama
          </Button>
        ) : null}
      </div>
    </>
  )

  return (
    <>
      <ListDetail
        list={list}
        detail={selectedId === null ? null : <ApprovalDetail key={selectedId} approvalId={selectedId} me={me} nameOf={nameOf} />}
        empty={
          <EmptyState title="Pilih pengajuan">
            <p>Isi dan riwayat keputusannya tampil di sini.</p>
          </EmptyState>
        }
        onBack={() => {
          openApproval(null)
        }}
      />
      {creating ? (
        <CreateApprovalDialog
          me={me}
          users={users}
          onClose={() => {
            setCreating(false)
          }}
          onCreated={(approval) => {
            setCreating(false)
            setScope('mine')
            openApproval(approval.id)
          }}
        />
      ) : null}
    </>
  )
}
