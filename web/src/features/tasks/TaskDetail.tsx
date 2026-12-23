import { useMutation, useQueryClient } from '@tanstack/react-query'
import { PaperclipIcon } from 'lucide-react'
import { useRef, useState, type SubmitEvent } from 'react'
import { describeError } from '@/api/errors'
import { addTaskComment, setAssigneeStatus, uploadFile } from '@/api/endpoints'
import { queryKeys, useTask } from '@/api/queries'
import type { Profile, TaskAssignee, TaskStatus } from '@/api/schemas'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Facts } from '@/components/Facts'
import { PersonAvatar } from '@/components/PersonAvatar'
import { OverdueBadge, TaskStatusBadge } from '@/components/StatusBadges'
import { Timeline, TimelineItem } from '@/components/Timeline'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { FileChip } from '@/features/files/FileChip'
import { trackSession } from '@/features/shell/session'
import { formatDateTime, priorityLabels, statusLabels } from '@/lib/format'
import { toastError } from '@/stores/toast'
import { StatusActions } from './StatusActions'
import { EditTaskDialog, RevisionDialog } from './TaskDialogs'
import { assigneeOverdue, canAttachToTask, canEditTask, TASK_LIMITS, type StatusAction } from './transitions'

interface TaskDetailProps {
  taskId: string
  me: Profile
  nameOf: (userId: string) => string
}

interface StatusChange {
  userId: string
  status: TaskStatus
  note?: string
}

export function TaskDetail({ taskId, me, nameOf }: TaskDetailProps) {
  const client = useQueryClient()
  const task = useTask(taskId)
  const [editing, setEditing] = useState(false)
  const [revising, setRevising] = useState<TaskAssignee | null>(null)
  const [comment, setComment] = useState('')
  const [uploading, setUploading] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)
  const actor = { id: me.id, role: me.role, divisionId: me.division_id }

  const refresh = () => client.invalidateQueries({ queryKey: queryKeys.tasks })
  const changeStatus = useMutation({
    mutationFn: (change: StatusChange) => setAssigneeStatus(taskId, change.userId, change.status, change.note),
    onSuccess: () => {
      setRevising(null)
      void refresh()
    },
    onError: (error) => {
      if (revising === null) {
        toastError(describeError(error))
      }
    },
  })
  const addComment = useMutation({
    mutationFn: () => addTaskComment(taskId, comment.trim()),
    onSuccess: () => {
      setComment('')
      void client.invalidateQueries({ queryKey: queryKeys.task(taskId) })
    },
  })

  if (task.isPending) {
    return <p className="p-6 text-sm text-muted-foreground">Memuat tugas...</p>
  }
  if (task.isError) {
    return (
      <div className="p-6">
        <ErrorNotice error={task.error} onRetry={() => void task.refetch()} />
      </div>
    )
  }
  const detail = task.data
  const editable = canEditTask(actor, detail)
  const now = new Date()

  function act(assignee: TaskAssignee, action: StatusAction) {
    if (action.needsNote) {
      changeStatus.reset()
      setRevising(assignee)
      return
    }
    if (action.to === 'cancelled' && !window.confirm(`Batalkan tugas untuk ${assignee.name ?? nameOf(assignee.user_id)}?`)) {
      return
    }
    changeStatus.mutate({ userId: assignee.user_id, status: action.to })
  }

  function attach(file: File) {
    setUploading(true)
    const sameSession = trackSession(client)
    uploadFile({ target: { kind: 'task', taskId }, file, body: '', clientMsgId: crypto.randomUUID() })
      .then(() => client.invalidateQueries({ queryKey: queryKeys.task(taskId) }))
      .catch((error: unknown) => {
        if (sameSession()) {
          toastError(describeError(error))
        }
      })
      .finally(() => {
        setUploading(false)
      })
  }

  function submitComment(event: SubmitEvent) {
    event.preventDefault()
    if (comment.trim() !== '') {
      addComment.mutate()
    }
  }

  const history = [...detail.history].sort((a, b) => b.created_at.localeCompare(a.created_at) || b.id - a.id)

  return (
    <div className="max-w-4xl space-y-6 p-4 md:p-6">
      <div className="flex items-start gap-3">
        <h2 className="min-w-0 flex-1 text-xl font-semibold tracking-tight break-words">{detail.title}</h2>
        {editable ? (
          <Button
            variant="outline"
            onClick={() => {
              setEditing(true)
            }}
          >
            Ubah
          </Button>
        ) : null}
      </div>
      <Facts
        items={[
          ['Prioritas', priorityLabels[detail.priority]],
          ['Tenggat', detail.due_at === null ? 'Tanpa tenggat' : formatDateTime(detail.due_at)],
          ['Dibuat oleh', nameOf(detail.created_by)],
          ['Dibuat pada', formatDateTime(detail.created_at)],
        ]}
      />
      {detail.description ? <p className="max-w-[70ch] text-sm break-words whitespace-pre-wrap">{detail.description}</p> : null}

      <section>
        <h3 className="mb-2 text-base font-semibold">Penerima</h3>
        <ul className="divide-y">
          {detail.assignees.map((assignee) => (
            <li key={assignee.user_id} className="flex flex-wrap items-center gap-x-3 gap-y-2 py-2.5 text-sm">
              <PersonAvatar userId={assignee.user_id} name={assignee.name ?? nameOf(assignee.user_id)} />
              <div className="min-w-32 flex-1">
                <p className="font-medium">{assignee.name ?? nameOf(assignee.user_id)}</p>
                <p className="mt-1 flex flex-wrap gap-1.5">
                  <TaskStatusBadge status={assignee.status} />
                  {assigneeOverdue(detail, assignee, now) ? <OverdueBadge /> : null}
                </p>
              </div>
              <StatusActions
                actor={actor}
                task={detail}
                assignee={assignee}
                disabled={changeStatus.isPending}
                onAction={(action) => {
                  act(assignee, action)
                }}
              />
            </li>
          ))}
        </ul>
      </section>

      <section>
        <div className="mb-2 flex items-center gap-2">
          <h3 className="flex-1 text-base font-semibold">Lampiran</h3>
          {canAttachToTask(actor, detail) ? (
            <>
              <input
                ref={fileRef}
                type="file"
                className="hidden"
                onChange={(event) => {
                  const file = event.target.files?.[0]
                  event.target.value = ''
                  if (file) {
                    attach(file)
                  }
                }}
              />
              <Button size="sm" variant="outline" disabled={uploading} onClick={() => fileRef.current?.click()}>
                <PaperclipIcon />
                {uploading ? 'Mengunggah...' : 'Lampirkan file'}
              </Button>
            </>
          ) : null}
        </div>
        {detail.files.length === 0 ? (
          <p className="text-sm text-muted-foreground">Belum ada lampiran.</p>
        ) : (
          <div className="flex flex-col gap-1">
            {detail.files.map((file) => (
              <FileChip key={file.id} file={file} />
            ))}
          </div>
        )}
      </section>

      <section>
        <h3 className="mb-2 text-base font-semibold">Komentar</h3>
        <ul className="mb-3 space-y-2">
          {detail.comments.length === 0 ? <li className="text-sm text-muted-foreground">Belum ada komentar.</li> : null}
          {detail.comments.map((item) => (
            <li key={item.id} className="flex items-start gap-2 text-sm">
              <PersonAvatar userId={item.user_id} name={item.user_name ?? nameOf(item.user_id)} className="size-7 text-[0.625rem]" />
              <div className="min-w-0 rounded-2xl rounded-tl-sm bg-bubble-other px-3 py-2">
                <div className="flex flex-wrap items-baseline gap-x-2">
                  <span className="font-medium">{item.user_name ?? nameOf(item.user_id)}</span>
                  <span className="text-xs text-bubble-meta">{formatDateTime(item.created_at)}</span>
                </div>
                <p className="break-words whitespace-pre-wrap">{item.body}</p>
              </div>
            </li>
          ))}
        </ul>
        <form className="space-y-2" onSubmit={submitComment}>
          <Textarea
            aria-label="Tulis komentar"
            maxLength={TASK_LIMITS.comment}
            placeholder="Tulis komentar"
            value={comment}
            onChange={(event) => {
              setComment(event.target.value)
            }}
          />
          <InlineError error={addComment.error} />
          <Button type="submit" size="sm" disabled={comment.trim() === '' || addComment.isPending}>
            Kirim komentar
          </Button>
        </form>
      </section>

      <section>
        <h3 className="mb-2 text-base font-semibold">Riwayat</h3>
        {history.length === 0 ? (
          <p className="text-sm text-muted-foreground">Belum ada riwayat.</p>
        ) : (
          <Timeline>
            {history.map((entry) => (
              <TimelineItem key={entry.id} at={entry.created_at} note={entry.note}>
                <span className="font-medium">{entry.actor_name ?? nameOf(entry.actor_id)}</span> mengubah status{' '}
                {nameOf(entry.assignee_id)}: {entry.from_status === null ? 'baru' : statusLabels[entry.from_status]} menjadi{' '}
                {statusLabels[entry.to_status]}
              </TimelineItem>
            ))}
          </Timeline>
        )}
      </section>

      {editing ? (
        <EditTaskDialog
          task={detail}
          onClose={() => {
            setEditing(false)
          }}
        />
      ) : null}
      {revising ? (
        <RevisionDialog
          assigneeName={revising.name ?? nameOf(revising.user_id)}
          pending={changeStatus.isPending}
          error={changeStatus.error}
          onSubmit={(note) => {
            changeStatus.mutate({ userId: revising.user_id, status: 'in_progress', note })
          }}
          onClose={() => {
            setRevising(null)
          }}
        />
      ) : null}
    </div>
  )
}
