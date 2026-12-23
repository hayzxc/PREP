import { ChevronDownIcon, CopyIcon, ReplyIcon } from 'lucide-react'
import { Fragment, useRef } from 'react'
import type { Message } from '@/api/schemas'
import { UserAvatar } from '@/components/UserAvatar'
import { Button } from '@/components/ui/button'
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '@/components/ui/context-menu'
import { FileChip } from '@/features/files/FileChip'
import { FileMenuItems } from '@/features/files/FileMenuItems'
import { openContextMenuFrom } from '@/lib/contextMenu'
import { identityTextClass } from '@/lib/identity'
import { formatDateTime, formatTime } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'
import { bodyToPlainText } from './mention'
import { MessageBody } from './MessageBody'
import { MessageBubble } from './MessageBubble'
import { messagePreview, REVOKED_FILE_TEXT, revokedFileCount, type PendingMessage } from './messages'

async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text)
    toastInfo('Teks disalin.')
  } catch {
    toastError('Teks tidak bisa disalin di browser ini.')
  }
}

interface MessageItemProps {
  message: Message
  continued: boolean
  replied: Message | null
  selfId: string
  avatarId?: string | null
  nameOf: (userId: string) => string
  onReply: (message: Message) => void
}

export function MessageItem({ message, continued, replied, selfId, avatarId, nameOf, onReply }: MessageItemProps) {
  const own = message.sender_id === selfId
  const replying = useRef(false)
  return (
    <ContextMenu modal={false}>
      <ContextMenuTrigger asChild>
        <div
          data-message-id={message.id}
          className={`group flex items-center gap-1 px-2 ${continued ? 'pt-0.5' : 'pt-2'} ${own ? 'flex-row-reverse' : ''}`}
        >
          {own ? null : continued ? (
            <span className="w-7 shrink-0" />
          ) : (
            <UserAvatar
              userId={message.sender_id}
              name={nameOf(message.sender_id)}
              avatarId={avatarId}
              className="size-7 self-start text-[0.625rem]"
            />
          )}
          <MessageBubble
            own={own}
            senderClass={identityTextClass(message.sender_id)}
            sender={own ? 'Anda' : nameOf(message.sender_id)}
            showSender={!continued}
            footer={
              <time dateTime={message.created_at} title={formatDateTime(message.created_at)}>
                {formatTime(message.created_at)}
              </time>
            }
          >
            {message.reply_to !== null ? (
              <div className="my-1 rounded-md border-l-4 border-brand bg-card/60 px-2 py-1 text-xs">
                {replied ? (
                  <>
                    <span className="font-medium">{nameOf(replied.sender_id)}</span>: {messagePreview(replied, nameOf)}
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
            {Array.from({ length: revokedFileCount(message) }, (_, index) => (
              <p key={index} className="text-sm text-bubble-meta italic">
                {REVOKED_FILE_TEXT}
              </p>
            ))}
          </MessageBubble>
          <Button
            size="icon-xs"
            variant="ghost"
            className="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100"
            aria-haspopup="menu"
            aria-label="Opsi pesan"
            onClick={(event) => {
              openContextMenuFrom(event.currentTarget)
            }}
          >
            <ChevronDownIcon />
          </Button>
        </div>
      </ContextMenuTrigger>
      <ContextMenuContent
        onCloseAutoFocus={(event) => {
          if (replying.current) {
            replying.current = false
            event.preventDefault()
          }
        }}
      >
        <ContextMenuItem
          onSelect={() => {
            replying.current = true
            onReply(message)
          }}
        >
          <ReplyIcon />
          Balas
        </ContextMenuItem>
        {message.body !== '' ? (
          <ContextMenuItem
            onSelect={() => {
              void copyText(bodyToPlainText(message.body, nameOf))
            }}
          >
            <CopyIcon />
            Salin teks
          </ContextMenuItem>
        ) : null}
        {message.files.map((file) => (
          <Fragment key={file.id}>
            <ContextMenuSeparator />
            <FileMenuItems file={file} own={own} />
          </Fragment>
        ))}
      </ContextMenuContent>
    </ContextMenu>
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
    <div className="flex justify-end px-2 pt-2">
      <MessageBubble
        own
        sender="Anda"
        showSender={false}
        footer={pending.status === 'sending' ? 'Mengirim...' : 'Gagal terkirim'}
        className={pending.status === 'sending' ? 'opacity-70' : 'ring-1 ring-destructive'}
      >
        <MessageBody body={pending.body} nameOf={nameOf} selfId={selfId} />
        {pending.status === 'failed' ? (
          <div className="mt-1 flex flex-wrap items-center gap-2 text-xs">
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
      </MessageBubble>
    </div>
  )
}
