import { useQueryClient } from '@tanstack/react-query'
import { DownloadIcon, FileIcon, InfoIcon } from 'lucide-react'
import type { FileRef } from '@/api/schemas'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatBytes } from '@/lib/format'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { downloadFile } from './actions'

export function FileChip({ file }: { file: FileRef }) {
  const client = useQueryClient()
  const revoked = useChatStore((state) => state.revokedFiles[file.id] === true)
  const openFile = useNavStore((state) => state.openFile)

  return (
    <div className="flex max-w-sm items-center gap-2 rounded-lg border bg-background text-foreground px-2 py-1.5 text-sm">
      <FileIcon className="size-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate" title={file.original_name}>
        {file.original_name}
      </span>
      {revoked ? <Badge variant="destructive">Akses dicabut</Badge> : null}
      <span className="shrink-0 text-xs text-muted-foreground">{formatBytes(file.size_bytes)}</span>
      <Button
        size="icon-xs"
        variant="ghost"
        aria-label={`Unduh ${file.original_name}`}
        onClick={() => {
          downloadFile(client, file.id)
        }}
      >
        <DownloadIcon />
      </Button>
      <Button
        size="icon-xs"
        variant="ghost"
        aria-label={`Info ${file.original_name}`}
        onClick={() => {
          openFile(file.id)
        }}
      >
        <InfoIcon />
      </Button>
    </div>
  )
}
