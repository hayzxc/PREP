import { useAuditLogs, useUserDirectory } from '@/api/queries'
import type { AuditEntry } from '@/api/schemas'
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { formatDateTime } from '@/lib/format'

function detailText(detail: unknown): string {
  if (detail === null || detail === undefined) {
    return '-'
  }
  return JSON.stringify(detail)
}

export function AuditPanel() {
  const logs = useAuditLogs()
  const { nameOf } = useUserDirectory()
  const entries = logs.data?.pages.flatMap((page) => page.items) ?? []

  const columns: Column<AuditEntry>[] = [
    { header: 'Waktu', cell: (entry) => formatDateTime(entry.created_at), kind: 'lead' },
    { header: 'Pelaku', cell: (entry) => nameOf(entry.actor_id) },
    { header: 'Aksi', cell: (entry) => <span className="font-mono text-xs">{entry.action}</span> },
    {
      header: 'Target',
      cell: (entry) => (
        <span className="text-xs">
          {entry.target_type}: <span className="font-mono">{entry.target_id}</span>
        </span>
      ),
    },
    {
      header: 'Detail',
      cell: (entry) => (
        <span className="block max-w-md truncate font-mono text-xs @max-xl/table:whitespace-normal" title={detailText(entry.detail)}>
          {detailText(entry.detail)}
        </span>
      ),
    },
  ]

  if (logs.isError && entries.length === 0) {
    return <ErrorNotice error={logs.error} onRetry={() => void logs.refetch()} />
  }

  return (
    <div className="space-y-3">
      {logs.isPending ? (
        <p className="text-sm text-muted-foreground">Memuat audit log...</p>
      ) : (
        <DataTable label="Audit log" columns={columns} rows={entries} rowKey={(entry) => String(entry.id)} empty="Belum ada catatan." />
      )}
      {logs.isError && entries.length > 0 ? <ErrorNotice error={logs.error} /> : null}
      {logs.hasNextPage ? (
        <Button variant="outline" disabled={logs.isFetchingNextPage} onClick={() => void logs.fetchNextPage()}>
          {logs.isFetchingNextPage ? 'Memuat...' : 'Muat lebih lama'}
        </Button>
      ) : null}
    </div>
  )
}
