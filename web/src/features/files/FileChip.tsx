import { useQueryClient } from '@tanstack/react-query'
import { DownloadIcon, FileIcon, InfoIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { formatBytes } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { downloadFile } from './actions'
import type { ListedFile } from './revoked'
import { RevokedBadge } from './RevokedBadge'

export function FileChip({ file }: { file: ListedFile }) {
  const client = useQueryClient()
  const openFile = useNavStore((state) => state.openFile)

  return (
    <div className="flex max-w-sm items-center gap-2 rounded-lg border bg-background text-foreground px-2 py-1.5 text-sm">
      <FileIcon className="size-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate" title={file.original_name}>
        {file.original_name}
      </span>
      <RevokedBadge file={file} />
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
