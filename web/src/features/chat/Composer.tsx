import { PaperclipIcon, SendHorizontalIcon, XIcon } from 'lucide-react'
import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import type { User } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { activeMentionQuery, encodeMentions, type MentionPick } from './mention'

export const MAX_MESSAGE_LENGTH = 4000
const TYPING_THROTTLE_MS = 3000

export interface ReplyTarget {
  id: number
  senderName: string
  preview: string
}

interface ComposerProps {
  members: User[]
  replyTo: ReplyTarget | null
  onCancelReply: () => void
  onSend: (body: string) => void
  onAttach: (file: File, body: string) => void
  onTyping: () => void
  uploading: string | null
}

export function Composer({ members, replyTo, onCancelReply, onSend, onAttach, onTyping, uploading }: ComposerProps) {
  const [text, setText] = useState('')
  const [picks, setPicks] = useState<MentionPick[]>([])
  const [query, setQuery] = useState<string | null>(null)
  const [highlight, setHighlight] = useState(0)
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const fileRef = useRef<HTMLInputElement>(null)
  const lastTyping = useRef(0)

  useEffect(() => {
    if (replyTo !== null) {
      textareaRef.current?.focus()
    }
  }, [replyTo])

  const suggestions =
    query === null
      ? []
      : members.filter((member) => member.name.toLowerCase().includes(query.toLowerCase())).slice(0, 6)

  function encoded(): string {
    return encodeMentions(text, picks)
  }

  function reset() {
    setText('')
    setPicks([])
    setQuery(null)
  }

  function updateQuery(value: string, cursor: number) {
    const next = activeMentionQuery(value.slice(0, cursor))
    setQuery(next)
    setHighlight(0)
  }

  function choose(member: User) {
    const area = textareaRef.current
    const cursor = area?.selectionStart ?? text.length
    const before = text.slice(0, cursor)
    const after = text.slice(cursor)
    const start = before.lastIndexOf('@')
    const inserted = `@${member.name} `
    const next = before.slice(0, start) + inserted + after
    setText(next)
    setPicks((current) => [...current.filter((pick) => pick.userId !== member.id), { userId: member.id, name: member.name }])
    setQuery(null)
    const position = start + inserted.length
    window.requestAnimationFrame(() => {
      area?.focus()
      area?.setSelectionRange(position, position)
    })
  }

  function submit() {
    const body = encoded()
    if (body.trim() === '' || body.length > MAX_MESSAGE_LENGTH) {
      return
    }
    onSend(body)
    reset()
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (suggestions.length > 0) {
      if (event.key === 'ArrowDown') {
        event.preventDefault()
        setHighlight((value) => (value + 1) % suggestions.length)
        return
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault()
        setHighlight((value) => (value - 1 + suggestions.length) % suggestions.length)
        return
      }
      if (event.key === 'Enter' || event.key === 'Tab') {
        const member = suggestions[highlight]
        if (member) {
          event.preventDefault()
          choose(member)
          return
        }
      }
      if (event.key === 'Escape') {
        setQuery(null)
        return
      }
    }
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault()
      submit()
    }
  }

  const length = encoded().length
  const tooLong = length > MAX_MESSAGE_LENGTH

  return (
    <div className="px-2 pb-2 md:px-3 md:pb-3">
      {replyTo ? (
        <div className="mb-2 flex items-start gap-2 rounded-lg border-l-4 border-brand bg-muted px-2 py-1 text-xs">
          <div className="min-w-0 flex-1">
            <span className="font-medium">Membalas {replyTo.senderName}</span>
            <p className="truncate text-muted-foreground">{replyTo.preview}</p>
          </div>
          <Button size="icon-xs" variant="ghost" aria-label="Batal membalas" onClick={onCancelReply}>
            <XIcon />
          </Button>
        </div>
      ) : null}
      {uploading !== null ? <p className="mb-2 text-xs text-muted-foreground">Mengunggah {uploading}...</p> : null}
      <div className="relative flex items-end gap-1 rounded-2xl border border-input bg-card p-1 focus-within:border-ring focus-within:ring-1 focus-within:ring-ring">
        {suggestions.length > 0 ? (
          <ul
            role="listbox"
            aria-label="Sebut anggota"
            className="absolute bottom-full left-10 z-10 mb-1 w-64 overflow-hidden rounded-xl border bg-popover p-1 shadow-float"
          >
            {suggestions.map((member, index) => (
              <li key={member.id} role="option" aria-selected={index === highlight}>
                <button
                  type="button"
                  className={`min-h-9 w-full rounded-lg px-3 text-left text-sm pointer-coarse:min-h-11 ${index === highlight ? 'bg-accent text-accent-foreground' : ''}`}
                  onMouseDown={(event) => {
                    event.preventDefault()
                    choose(member)
                  }}
                >
                  {member.name}
                </button>
              </li>
            ))}
          </ul>
        ) : null}
        <input
          ref={fileRef}
          type="file"
          className="hidden"
          onChange={(event) => {
            const file = event.target.files?.[0]
            event.target.value = ''
            if (file) {
              onAttach(file, encoded())
              reset()
            }
          }}
        />
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label="Lampirkan file"
          disabled={uploading !== null || tooLong}
          onClick={() => fileRef.current?.click()}
        >
          <PaperclipIcon />
        </Button>
        <Textarea
          ref={textareaRef}
          rows={1}
          value={text}
          placeholder="Tulis pesan, @ untuk menyebut"
          aria-label="Tulis pesan"
          className="max-h-40 min-h-9 flex-1 resize-none border-0 bg-transparent px-1.5 focus-visible:outline-none pointer-coarse:min-h-11 pointer-coarse:py-2.5"
          onKeyDown={onKeyDown}
          onChange={(event) => {
            setText(event.target.value)
            updateQuery(event.target.value, event.target.selectionStart)
            const now = Date.now()
            if (now - lastTyping.current > TYPING_THROTTLE_MS) {
              lastTyping.current = now
              onTyping()
            }
          }}
        />
        <Button type="button" size="icon" aria-label="Kirim" disabled={text.trim() === '' || tooLong} onClick={submit}>
          <SendHorizontalIcon />
        </Button>
      </div>
      {length > MAX_MESSAGE_LENGTH - 200 ? (
        <p className={`mt-1 text-right text-xs ${tooLong ? 'text-destructive' : 'text-muted-foreground'}`}>
          {length}/{MAX_MESSAGE_LENGTH}
        </p>
      ) : null}
    </div>
  )
}
