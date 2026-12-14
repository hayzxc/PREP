import { useMutation, useQueryClient } from '@tanstack/react-query'
import { describeError } from '@/api/errors'
import { revokeFile, revokeFileRecipient } from '@/api/endpoints'
import { queryKeys, useFileInfo, useUserDirectory } from '@/api/queries'
import type { FileDownload, FileInfo } from '@/api/schemas'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatBytes, formatDateTime } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { toastError } from '@/stores/toast'
import { startDownload } from './download'

export interface RecipientStatus {
  userId: string
  revokedAt: string | null
  downloadCount: number
  lastDownloadedAt: string | null
}

export function recipientStatuses(file: FileInfo): RecipientStatus[] {
  const downloads = file.downloads ?? []
  return (file.recipients ?? []).map((recipient) => {
    const mine = downloads.filter((download) => download.user_id === recipient.user_id)
    const last = mine.reduce<string | null>(
      (latest, download) => (latest === null || download.downloaded_at > latest ? download.downloaded_at : latest),
      null,
    )
    return {
      userId: recipient.user_id,
      revokedAt: recipient.revoked_at,
      downloadCount: mine.length,
      lastDownloadedAt: last,
    }
  })
}

function sortedDownloads(downloads: FileDownload[]): FileDownload[] {
  return [...downloads].sort((a, b) => b.downloaded_at.localeCompare(a.downloaded_at))
}

export function FileDialog({ selfId }: { selfId: string }) {
  const fileId = useNavStore((state) => state.fileId)
  const openFile = useNavStore((state) => state.openFile)
  if (fileId === null) {
    return null
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          openFile(null)
        }
      }}
    >
      <DialogContent className="sm:max-w-2xl">
        <FileDetail fileId={fileId} selfId={selfId} />
      </DialogContent>
    </Dialog>
  )
}

function FileDetail({ fileId, selfId }: { fileId: string; selfId: string }) {
  const client = useQueryClient()
  const file = useFileInfo(fileId)
  const { nameOf } = useUserDirectory()
  const refresh = () => client.invalidateQueries({ queryKey: queryKeys.file(fileId) })
  const revokeOne = useMutation({
    mutationFn: (userId: string) => revokeFileRecipient(fileId, userId),
    onSuccess: refresh,
  })
  const revokeAll = useMutation({
    mutationFn: () => revokeFile(fileId),
    onSuccess: refresh,
  })

  if (file.isPending) {
    return (
      <DialogHeader>
        <DialogTitle>Detail file</DialogTitle>
        <DialogDescription>Memuat...</DialogDescription>
      </DialogHeader>
    )
  }
  if (file.isError) {
    return (
      <>
        <DialogHeader>
          <DialogTitle>Detail file</DialogTitle>
        </DialogHeader>
        <ErrorNotice error={file.error} />
      </>
    )
  }
  const info = file.data
  const owner = info.owner_id === selfId
  const statuses = recipientStatuses(info)

  return (
    <>
      <DialogHeader>
        <DialogTitle className="break-all">{info.original_name}</DialogTitle>
        <DialogDescription>
          {formatBytes(info.size_bytes)} - {info.mime_type} - dikirim {owner ? 'oleh Anda' : `oleh ${nameOf(info.owner_id)}`} pada{' '}
          {formatDateTime(info.created_at)}
        </DialogDescription>
      </DialogHeader>
      <div className="flex flex-wrap items-center gap-2">
        {info.revoked_at !== null ? <Badge variant="destructive">Akses dicabut {formatDateTime(info.revoked_at)}</Badge> : null}
        <Button
          size="sm"
          disabled={info.revoked_at !== null && !owner}
          onClick={() => {
            startDownload(fileId)
              .then(refresh)
              .catch((error: unknown) => {
                toastError(describeError(error))
              })
          }}
        >
          Unduh
        </Button>
        {owner && info.revoked_at === null ? (
          <Button
            size="sm"
            variant="destructive"
            disabled={revokeAll.isPending}
            onClick={() => {
              if (window.confirm('Cabut akses semua penerima file ini?')) {
                revokeAll.mutate()
              }
            }}
          >
            Cabut semua akses
          </Button>
        ) : null}
      </div>
      <InlineError error={revokeOne.error ?? revokeAll.error} />
      {owner ? (
        <div className="space-y-4">
          {statuses.length > 0 ? (
            <div>
              <h3 className="mb-1 text-sm font-medium">Status penerima</h3>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Penerima</TableHead>
                    <TableHead>Status unduh</TableHead>
                    <TableHead>Akses</TableHead>
                    <TableHead className="text-right">Aksi</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {statuses.map((status) => (
                    <TableRow key={status.userId}>
                      <TableCell>{nameOf(status.userId)}</TableCell>
                      <TableCell>
                        {status.lastDownloadedAt === null
                          ? 'Belum diunduh'
                          : `Sudah diunduh (${String(status.downloadCount)}x), terakhir ${formatDateTime(status.lastDownloadedAt)}`}
                      </TableCell>
                      <TableCell>
                        {status.revokedAt !== null || info.revoked_at !== null ? (
                          <Badge variant="destructive">Dicabut</Badge>
                        ) : (
                          <Badge variant="secondary">Aktif</Badge>
                        )}
                      </TableCell>
                      <TableCell className="text-right">
                        {status.revokedAt === null && info.revoked_at === null ? (
                          <Button
                            size="xs"
                            variant="outline"
                            disabled={revokeOne.isPending}
                            onClick={() => {
                              revokeOne.mutate(status.userId)
                            }}
                          >
                            Cabut
                          </Button>
                        ) : null}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          ) : null}
          <div>
            <h3 className="mb-1 text-sm font-medium">Riwayat unduh</h3>
            {(info.downloads ?? []).length === 0 ? (
              <p className="text-sm text-muted-foreground">Belum ada yang mengunduh.</p>
            ) : (
              <ul className="max-h-48 space-y-1 overflow-y-auto text-sm">
                {sortedDownloads(info.downloads ?? []).map((download, index) => (
                  <li key={`${download.user_id}-${download.downloaded_at}-${String(index)}`}>
                    {nameOf(download.user_id)} - {formatDateTime(download.downloaded_at)}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      ) : null}
    </>
  )
}
