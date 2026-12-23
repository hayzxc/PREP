import { FileIcon, MessageSquareIcon, MoreVerticalIcon, XIcon } from 'lucide-react'
import type { Message } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { FileMenuItems } from '@/features/files/FileMenuItems'
import { RevokedBadge } from '@/features/files/RevokedBadge'
import { openContextMenuFrom } from '@/lib/contextMenu'
import { formatBytes, formatDateTime } from '@/lib/format'
import { sharedFiles } from './messages'

interface ConversationFilesPanelProps {
  messages: Message[]
  selfId: string
  nameOf: (userId: string) => string
  loaded: boolean
  loadFailed: boolean
  hasOlder: boolean
  loadingOlder: boolean
  onLoadOlder: () => void
  onShowMessage: (messageId: number) => void
  onClose: () => void
}

export function ConversationFilesPanel({
  messages,
  selfId,
  nameOf,
  loaded,
  loadFailed,
  hasOlder,
  loadingOlder,
  onLoadOlder,
  onShowMessage,
  onClose,
}: ConversationFilesPanelProps) {
  let emptyText = 'Belum ada file di percakapan ini.'
  if (!loaded) {
    emptyText = loadFailed ? 'Pesan gagal dimuat, jadi daftar file belum tersedia.' : 'Memuat file...'
  } else if (hasOlder) {
    emptyText = 'Belum ada file di pesan yang sudah dimuat.'
  }
  const entries = loaded ? sharedFiles(messages) : []
  return (
    <aside aria-label="File di percakapan" className="absolute inset-y-0 right-0 z-10 flex w-full shrink-0 flex-col bg-card shadow-float md:w-80 md:border-l xl:static xl:w-72 xl:shadow-none">
      <div className="flex min-h-15 items-center gap-2 border-b py-2 pr-3 pl-4">
        <h3 className="flex-1 text-sm font-semibold">File di percakapan</h3>
        <Button size="icon-sm" variant="ghost" aria-label="Tutup panel file" onClick={onClose}>
          <XIcon />
        </Button>
      </div>
      <div className="flex-1 overflow-y-auto p-2">
        {entries.length === 0 ? (
          <p className="p-2 text-sm text-muted-foreground">{emptyText}</p>
        ) : null}
        <ul className="space-y-0.5">
          {entries.map(({ file, message }) => {
            const own = message.sender_id === selfId
            return (
              <li key={`${String(message.id)}-${file.id}`}>
                <ContextMenu modal={false}>
                  <ContextMenuTrigger asChild>
                    <div className="flex items-center gap-2 rounded-md px-2 py-1.5 hover:bg-secondary data-[state=open]:bg-secondary">
                      <FileIcon className="size-4 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm" title={file.original_name}>
                          {file.original_name}
                        </p>
                        <p className="truncate text-xs text-muted-foreground">
                          {own ? 'Anda' : nameOf(message.sender_id)} - {formatBytes(file.size_bytes)} - {formatDateTime(message.created_at)}
                        </p>
                        <RevokedBadge file={file} />
                      </div>
                      <Button
                        size="icon-xs"
                        variant="ghost"
                        aria-haspopup="menu"
                        aria-label={`Opsi ${file.original_name}`}
                        onClick={(event) => {
                          openContextMenuFrom(event.currentTarget)
                        }}
                      >
                        <MoreVerticalIcon />
                      </Button>
                    </div>
                  </ContextMenuTrigger>
                  <ContextMenuContent>
                    <FileMenuItems file={file} own={own} />
                    <ContextMenuSeparator />
                    <ContextMenuItem
                      onSelect={() => {
                        onShowMessage(message.id)
                      }}
                    >
                      <MessageSquareIcon />
                      Lihat di chat
                    </ContextMenuItem>
                  </ContextMenuContent>
                </ContextMenu>
              </li>
            )
          })}
        </ul>
        {hasOlder ? (
          <Button size="sm" variant="outline" className="mt-2 w-full" disabled={loadingOlder} onClick={onLoadOlder}>
            {loadingOlder ? 'Memuat...' : 'Cari di pesan sebelumnya'}
          </Button>
        ) : null}
      </div>
    </aside>
  )
}
