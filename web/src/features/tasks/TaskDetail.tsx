import { useMutation, useQueryClient } from '@tanstack/react-query'
import { PaperclipIcon } from 'lucide-react'
import { useRef, useState, type SubmitEvent } from 'react'
import { describeError } from '@/api/errors'
import { addTaskComment, setAssigneeStatus, uploadFile } from '@/api/endpoints'
import { queryKeys, useTask } from '@/api/queries'
import type { Profile, TaskAssignee, TaskStatus } from '@/api/schemas'
import { ErrorNotice, InlineError } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Separator } from '@/components/ui/separator'
import { Textarea } from '@/components/ui/textarea'
import { FileChip } from '@/features/files/FileChip'
import { formatDateTime, priorityLabels, statusLabels } from '@/lib/format'
import { toastError } from '@/stores/toast'
import { useUploadsStore } from '@/stores/uploads'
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

export function StatusBadge({ status }: { status: TaskStatus }) {
  const variant = status === 'done' ? 'secondary' : status === 'cancelled' ? 'outline' : status === 'review' ? 'default' : 'secondary'
  return <Badge variant={variant}>{statusLabels[status]}</Badge>
}

export function TaskDetail({ taskId, me, nameOf }: TaskDetailProps) {
  const client = useQueryClient()
  const task = useTask(taskId)
  const remember = useUploadsStore((state) => state.remember)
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
    uploadFile({ target: { kind: 'task', taskId }, file, body: '', clientMsgId: crypto.randomUUID() })
      .then((result) => {
        remember(result.file)
        return client.invalidateQueries({ queryKey: queryKeys.task(taskId) })
      })
      .catch((error: unknown) => {
        toastError(describeError(error))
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
    <div className="space-y-5 p-6">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <h2 className="text-lg font-semibold break-words">{detail.title}</h2>
          <p className="text-xs text-muted-foreground">
            Dibuat {nameOf(detail.created_by)} pada {formatDateTime(detail.created_at)}
          </p>
        </div>
        {editable ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setEditing(true)
            }}
          >
            Ubah
          </Button>
        ) : null}
      </div>
      <div className="flex flex-wrap gap-2 text-sm">
        <Badge variant={detail.priority === 'high' ? 'destructive' : 'outline'}>Prioritas {priorityLabels[detail.priority]}</Badge>
        <Badge variant="outline">{detail.due_at === null ? 'Tanpa tenggat' : `Tenggat ${formatDateTime(detail.due_at)}`}</Badge>
      </div>
      {detail.description ? <p className="text-sm break-words whitespace-pre-wrap">{detail.description}</p> : null}

      <section>
        <h3 className="mb-2 text-sm font-semibold">Penerima</h3>
        <ul className="divide-y rounded-lg border">
          {detail.assignees.map((assignee) => (
            <li key={assignee.user_id} className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm">
              <span className="min-w-32 flex-1">{assignee.name ?? nameOf(assignee.user_id)}</span>
              <StatusBadge status={assignee.status} />
              {assigneeOverdue(detail, assignee, now) ? <Badge variant="destructive">Terlambat</Badge> : null}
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
          <h3 className="flex-1 text-sm font-semibold">Lampiran</h3>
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

      <Separator />

      <section>
        <h3 className="mb-2 text-sm font-semibold">Komentar</h3>
        <ul className="mb-3 space-y-2">
          {detail.comments.length === 0 ? <li className="text-sm text-muted-foreground">Belum ada komentar.</li> : null}
          {detail.comments.map((item) => (
            <li key={item.id} className="rounded-lg bg-muted/40 px-3 py-2 text-sm">
              <div className="flex items-baseline gap-2">
                <span className="font-medium">{item.user_name ?? nameOf(item.user_id)}</span>
                <span className="text-xs text-muted-foreground">{formatDateTime(item.created_at)}</span>
              </div>
              <p className="break-words whitespace-pre-wrap">{item.body}</p>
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
        <h3 className="mb-2 text-sm font-semibold">Riwayat</h3>
        {history.length === 0 ? (
          <p className="text-sm text-muted-foreground">Belum ada riwayat.</p>
        ) : (
          <ol className="space-y-1.5 text-sm">
            {history.map((entry) => (
              <li key={entry.id} className="border-l-2 pl-3">
                <p>
                  <span className="font-medium">{entry.actor_name ?? nameOf(entry.actor_id)}</span> mengubah status{' '}
                  {nameOf(entry.assignee_id)}: {entry.from_status === null ? 'baru' : statusLabels[entry.from_status]} menjadi{' '}
                  {statusLabels[entry.to_status]}
                </p>
                <p className="text-xs text-muted-foreground">{formatDateTime(entry.created_at)}</p>
                {entry.note ? <p className="text-xs break-words whitespace-pre-wrap">Catatan: {entry.note}</p> : null}
              </li>
            ))}
          </ol>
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
