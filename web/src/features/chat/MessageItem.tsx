import { ReplyIcon } from 'lucide-react'
import type { Message } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { FileChip } from '@/features/files/FileChip'
import { formatDateTime, formatTime } from '@/lib/format'
import { bodyToPlainText } from './mention'
import { MessageBody } from './MessageBody'
import type { PendingMessage } from './messages'

interface MessageItemProps {
  message: Message
  replied: Message | null
  selfId: string
  nameOf: (userId: string) => string
  onReply: (message: Message) => void
}

export function MessageItem({ message, replied, selfId, nameOf, onReply }: MessageItemProps) {
  const own = message.sender_id === selfId
  return (
    <div className="group flex gap-3 rounded-lg px-2 py-1.5 hover:bg-muted/40">
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <span className={`text-sm font-medium ${own ? 'text-sky-700' : ''}`}>{own ? 'Anda' : nameOf(message.sender_id)}</span>
          <time className="text-xs text-muted-foreground" dateTime={message.created_at} title={formatDateTime(message.created_at)}>
            {formatTime(message.created_at)}
          </time>
        </div>
        {message.reply_to !== null ? (
          <div className="my-1 border-l-2 border-muted-foreground/30 pl-2 text-xs text-muted-foreground">
            {replied ? (
              <>
                <span className="font-medium">{nameOf(replied.sender_id)}</span>: {bodyToPlainText(replied.body, nameOf).slice(0, 120)}
              </>
            ) : (
              'Membalas pesan sebelumnya'
            )}
          </div>
        ) : null}
        {message.body !== '' ? <MessageBody body={message.body} nameOf={nameOf} selfId={selfId} /> : null}
        {message.files.length > 0 ? (
          <div className="mt-1 flex flex-col gap-1">
            {message.files.map((file) => (
              <FileChip key={file.id} file={file} />
            ))}
          </div>
        ) : null}
      </div>
      <Button
        size="icon-xs"
        variant="ghost"
        className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
        aria-label="Balas"
        onClick={() => {
          onReply(message)
        }}
      >
        <ReplyIcon />
      </Button>
    </div>
  )
}

interface PendingItemProps {
  pending: PendingMessage
  selfId: string
  nameOf: (userId: string) => string
  onRetry: (pending: PendingMessage) => void
  onDiscard: (pending: PendingMessage) => void
}

export function PendingItem({ pending, selfId, nameOf, onRetry, onDiscard }: PendingItemProps) {
  return (
    <div className="flex gap-3 rounded-lg px-2 py-1.5 opacity-70">
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <span className="text-sm font-medium text-sky-700">Anda</span>
          <span className="text-xs text-muted-foreground">{pending.status === 'sending' ? 'Mengirim...' : 'Gagal terkirim'}</span>
        </div>
        <MessageBody body={pending.body} nameOf={nameOf} selfId={selfId} />
        {pending.status === 'failed' ? (
          <div className="mt-1 flex items-center gap-2 text-xs">
            {pending.error ? <span className="text-destructive">{pending.error}</span> : null}
            <Button
              size="xs"
              variant="outline"
              onClick={() => {
                onRetry(pending)
              }}
            >
              Kirim ulang
            </Button>
            <Button
              size="xs"
              variant="ghost"
              onClick={() => {
                onDiscard(pending)
              }}
            >
              Buang
            </Button>
          </div>
        ) : null}
      </div>
    </div>
  )
}
