import { useAuditLogs, useUserDirectory } from '@/api/queries'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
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

  if (logs.isError && entries.length === 0) {
    return <ErrorNotice error={logs.error} onRetry={() => void logs.refetch()} />
  }

  return (
    <div className="space-y-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Waktu</TableHead>
            <TableHead>Pelaku</TableHead>
            <TableHead>Aksi</TableHead>
            <TableHead>Target</TableHead>
            <TableHead>Detail</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map((entry) => (
            <TableRow key={entry.id}>
              <TableCell className="whitespace-nowrap">{formatDateTime(entry.created_at)}</TableCell>
              <TableCell>{nameOf(entry.actor_id)}</TableCell>
              <TableCell className="font-mono text-xs">{entry.action}</TableCell>
              <TableCell className="text-xs">
                {entry.target_type}: <span className="font-mono">{entry.target_id}</span>
              </TableCell>
              <TableCell className="max-w-md truncate font-mono text-xs" title={detailText(entry.detail)}>
                {detailText(entry.detail)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {logs.isPending ? <p className="text-sm text-muted-foreground">Memuat audit log...</p> : null}
      {!logs.isPending && entries.length === 0 ? <p className="text-sm text-muted-foreground">Belum ada catatan.</p> : null}
      {logs.isError && entries.length > 0 ? <ErrorNotice error={logs.error} /> : null}
      {logs.hasNextPage ? (
        <Button variant="outline" disabled={logs.isFetchingNextPage} onClick={() => void logs.fetchNextPage()}>
          {logs.isFetchingNextPage ? 'Memuat...' : 'Muat lebih lama'}
        </Button>
      ) : null}
    </div>
  )
}
