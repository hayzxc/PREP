import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { useApprovalList, useUserDirectory } from '@/api/queries'
import type { ApprovalScope, Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { formatDateTime } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { ApprovalDetail } from './ApprovalDetail'
import { ApprovalStatusBadge } from './ApprovalStatusBadge'
import { CreateApprovalDialog } from './CreateApprovalDialog'
import { canRequestApproval, scopesFor } from './permissions'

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

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-96 shrink-0 flex-col border-r">
        <div className="flex items-center gap-2 border-b p-3">
          <h1 className="flex-1 font-semibold">Persetujuan</h1>
          {canRequestApproval(me) ? (
            <Button
              size="sm"
              onClick={() => {
                setCreating(true)
              }}
            >
              <PlusIcon />
              Buat pengajuan
            </Button>
          ) : null}
        </div>
        <div className="flex gap-1 border-b px-3 py-2">
          {scopes.map((value) => (
            <Button
              key={value}
              size="xs"
              variant={scope === value ? 'secondary' : 'ghost'}
              aria-pressed={scope === value}
              onClick={() => {
                setScope(value)
              }}
            >
              {scopeLabels[value]}
            </Button>
          ))}
        </div>
        <div className="flex-1 overflow-y-auto">
          {approvals.isError ? (
            <div className="p-3">
              <ErrorNotice error={approvals.error} onRetry={() => void approvals.refetch()} />
            </div>
          ) : null}
          {approvals.isPending ? <p className="p-3 text-sm text-muted-foreground">Memuat pengajuan...</p> : null}
          {approvals.isSuccess && items.length === 0 ? <p className="p-3 text-sm text-muted-foreground">{emptyTexts[scope]}</p> : null}
          <ul className="divide-y">
            {items.map((approval) => (
              <li key={approval.id}>
                <button
                  type="button"
                  className={`w-full space-y-1 px-3 py-2.5 text-left ${selectedId === approval.id ? 'bg-muted' : 'hover:bg-muted/50'}`}
                  onClick={() => {
                    openApproval(approval.id)
                  }}
                >
                  <div className="flex items-center gap-2">
                    <span className="min-w-0 flex-1 truncate text-sm font-medium">{approval.title}</span>
                    <ApprovalStatusBadge status={approval.status} />
                  </div>
                  <p className="truncate text-xs text-muted-foreground">
                    {scope === 'mine'
                      ? `Kepada ${approval.approver_id === null ? 'Admin' : nameOf(approval.approver_id)}`
                      : `Dari ${nameOf(approval.requester_id)}`}
                    {' - '}
                    {formatDateTime(approval.created_at)}
                  </p>
                </button>
              </li>
            ))}
          </ul>
          {approvals.hasNextPage ? (
            <div className="p-3">
              <Button
                size="sm"
                variant="outline"
                className="w-full"
                disabled={approvals.isFetchingNextPage}
                onClick={() => void approvals.fetchNextPage()}
              >
                Muat lebih lama
              </Button>
            </div>
          ) : null}
        </div>
      </aside>
      <div className="min-w-0 flex-1 overflow-y-auto">
        {selectedId !== null ? (
          <ApprovalDetail key={selectedId} approvalId={selectedId} me={me} nameOf={nameOf} />
        ) : (
          <div className="flex h-full items-center justify-center text-sm text-muted-foreground">Pilih pengajuan untuk melihat detail.</div>
        )}
      </div>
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
    </div>
  )
}
