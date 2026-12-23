import { HashIcon, SearchIcon } from 'lucide-react'
import { useId, useState, type KeyboardEvent, type ReactNode } from 'react'
import { describeError } from '@/api/errors'
import { useConversations, useUsers } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { UserAvatar } from '@/components/UserAvatar'
import { useOpenDirectMessage } from '@/features/chat/directMessage'
import { roleLabels } from '@/lib/format'
import { identityClass } from '@/lib/identity'
import { cn } from '@/lib/utils'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { toastError } from '@/stores/toast'
import { navItemsFor, profileItem } from './nav'

const MAX_RESULTS = 8
const LABEL = 'Cari menu, orang, atau channel'

interface Entry {
  key: string
  label: string
  hint?: string
  glyph: ReactNode
  open: () => void
}

function useEntries(me: Profile): Entry[] {
  const conversations = useConversations()
  const users = useUsers()
  const setView = useNavStore((state) => state.setView)
  const setActive = useChatStore((state) => state.setActiveConversation)

  function openConversation(id: string) {
    setActive(id)
    setView('chat')
  }

  const direct = useOpenDirectMessage(
    (conversation) => {
      openConversation(conversation.id)
    },
    (error) => {
      toastError(describeError(error))
    },
  )

  const menus = [...navItemsFor(me.role), profileItem].map(({ view, label, icon: Icon }): Entry => ({
    key: view,
    label,
    glyph: (
      <span className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-secondary text-muted-foreground">
        <Icon className="size-4" />
      </span>
    ),
    open: () => {
      setView(view)
    },
  }))
  const people = (users.data ?? [])
    .filter((user) => user.is_active && user.id !== me.id)
    .map((user): Entry => ({
      key: user.id,
      label: user.name,
      hint: roleLabels[user.role],
      glyph: <UserAvatar userId={user.id} name={user.name} avatarId={user.avatar_id} className="size-7 text-[0.6875rem]" />,
      open: () => {
        direct.mutate(user.id)
      },
    }))
  const channels = (conversations.data ?? [])
    .filter((conversation) => conversation.type !== 'dm')
    .map((conversation): Entry => ({
      key: conversation.id,
      label: conversation.name ?? 'Channel tanpa nama',
      hint: 'Channel',
      glyph: (
        <span className={cn('flex size-7 shrink-0 items-center justify-center rounded-lg', identityClass(conversation.id))}>
          <HashIcon className="size-4" />
        </span>
      ),
      open: () => {
        openConversation(conversation.id)
      },
    }))
  return [...menus, ...people, ...channels]
}

interface QuickSearchProps {
  me: Profile
  /** Results stay in the page flow instead of floating, for use inside a dialog. */
  inline?: boolean
  onDone?: () => void
}

export function QuickSearch({ me, inline = false, onDone }: QuickSearchProps) {
  const id = useId()
  const [text, setText] = useState('')
  const [marked, setMarked] = useState(0)
  const entries = useEntries(me)
  const wanted = text.trim().toLowerCase()
  const open = wanted !== ''
  const results = open ? entries.filter((entry) => entry.label.toLowerCase().includes(wanted)).slice(0, MAX_RESULTS) : []
  const optionId = (index: number) => `${id}-${String(index)}`

  function clear() {
    setText('')
    setMarked(0)
  }

  function choose(entry: Entry) {
    clear()
    entry.open()
    onDone?.()
  }

  function handleKey(event: KeyboardEvent) {
    if (event.key === 'Escape' && open) {
      event.preventDefault()
      event.stopPropagation()
      clear()
      return
    }
    if (results.length === 0) {
      return
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault()
      setMarked((marked + 1) % results.length)
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      setMarked((marked - 1 + results.length) % results.length)
    } else if (event.key === 'Enter') {
      event.preventDefault()
      const entry = results[marked]
      if (entry) {
        choose(entry)
      }
    }
  }

  return (
    <div className="relative w-full">
      <SearchIcon className="pointer-events-none absolute top-2.5 left-3 size-4 pointer-coarse:top-3.5 text-muted-foreground" />
      <input
        type="text"
        role="combobox"
        aria-label={LABEL}
        aria-expanded={results.length > 0}
        aria-controls={`${id}-list`}
        aria-autocomplete="list"
        aria-activedescendant={results.length > 0 ? optionId(marked) : undefined}
        autoComplete="off"
        placeholder={LABEL}
        className="h-9 w-full rounded-full border border-input bg-card pr-3 pl-9.5 text-sm placeholder:text-muted-foreground pointer-coarse:h-11 pointer-coarse:text-base"
        value={text}
        onChange={(event) => {
          setText(event.target.value)
          setMarked(0)
        }}
        onKeyDown={handleKey}
        onBlur={inline ? undefined : clear}
      />
      {open ? (
        <div
          className={cn(
            inline ? 'mt-3' : 'absolute inset-x-0 top-full z-40 mt-1.5 rounded-xl border bg-popover p-1.5 shadow-float',
          )}
          onMouseDown={(event) => {
            event.preventDefault()
          }}
        >
          {results.length === 0 ? (
            <p role="status" className="px-2 py-1.5 text-sm text-muted-foreground">
              Tidak ada yang cocok.
            </p>
          ) : null}
          <ul id={`${id}-list`} role="listbox" aria-label="Hasil pencarian">
            {results.map((entry, index) => (
              <li
                key={entry.key}
                id={optionId(index)}
                role="option"
                aria-selected={index === marked}
                className={cn(
                  'flex min-h-10 cursor-pointer items-center gap-2.5 rounded-lg px-2 text-sm hover:bg-secondary pointer-coarse:min-h-12',
                  index === marked && 'bg-accent text-accent-foreground hover:bg-accent',
                )}
                onClick={() => {
                  choose(entry)
                }}
              >
                {entry.glyph}
                <span className="min-w-0 flex-1 truncate">{entry.label}</span>
                {entry.hint ? <span className="shrink-0 text-xs text-muted-foreground">{entry.hint}</span> : null}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </div>
  )
}
