import { useQueryClient } from '@tanstack/react-query'
import { DownloadIcon, FileIcon, InfoIcon } from 'lucide-react'
import { describeError } from '@/api/errors'
import { queryKeys } from '@/api/queries'
import type { FileRef } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { formatBytes } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { toastError } from '@/stores/toast'
import { startDownload } from './download'

export function FileChip({ file }: { file: FileRef }) {
  const client = useQueryClient()
  const openFile = useNavStore((state) => state.openFile)

  function download() {
    startDownload(file.id)
      .then(() => client.invalidateQueries({ queryKey: queryKeys.file(file.id) }))
      .catch((error: unknown) => {
        toastError(describeError(error))
      })
  }

  return (
    <div className="flex max-w-sm items-center gap-2 rounded-lg border bg-muted/30 px-2 py-1.5 text-sm">
      <FileIcon className="size-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate" title={file.original_name}>
        {file.original_name}
      </span>
      <span className="shrink-0 text-xs text-muted-foreground">{formatBytes(file.size_bytes)}</span>
      <Button size="icon-xs" variant="ghost" aria-label={`Unduh ${file.original_name}`} onClick={download}>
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
