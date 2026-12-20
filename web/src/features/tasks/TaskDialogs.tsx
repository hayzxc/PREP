import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { createTask, updateTask, type UpdateTaskInput } from '@/api/endpoints'
import { queryKeys, useDivisions } from '@/api/queries'
import { taskPrioritySchema, type Task, type TaskPriority, type User } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { UserPicker } from '@/components/UserPicker'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { fromDateTimeLocal, priorityLabels, toDateTimeLocal } from '@/lib/format'
import { TASK_LIMITS } from './transitions'

interface TaskFieldsProps {
  title: string
  setTitle: (value: string) => void
  description: string
  setDescription: (value: string) => void
  priority: TaskPriority
  setPriority: (value: TaskPriority) => void
  due: string
  setDue: (value: string) => void
}

function TaskFields({ title, setTitle, description, setDescription, priority, setPriority, due, setDue }: TaskFieldsProps) {
  return (
    <>
      <div className="space-y-1.5">
        <Label htmlFor="task-title">Judul</Label>
        <Input
          id="task-title"
          required
          maxLength={TASK_LIMITS.title}
          value={title}
          onChange={(event) => {
            setTitle(event.target.value)
          }}
        />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="task-description">Deskripsi</Label>
        <Textarea
          id="task-description"
          maxLength={TASK_LIMITS.description}
          value={description}
          onChange={(event) => {
            setDescription(event.target.value)
          }}
        />
      </div>
      <div className="grid grid-cols-2 gap-3">
        <div className="space-y-1.5">
          <Label htmlFor="task-priority">Prioritas</Label>
          <NativeSelect
            id="task-priority"
            className="w-full"
            value={priority}
            onChange={(event) => {
              const parsed = taskPrioritySchema.safeParse(event.target.value)
              if (parsed.success) {
                setPriority(parsed.data)
              }
            }}
          >
            {taskPrioritySchema.options.map((option) => (
              <NativeSelectOption key={option} value={option}>
                {priorityLabels[option]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="task-due">Tenggat</Label>
          <Input
            id="task-due"
            type="datetime-local"
            value={due}
            onChange={(event) => {
              setDue(event.target.value)
            }}
          />
        </div>
      </div>
    </>
  )
}

interface CreateTaskDialogProps {
  staff: User[]
  anyDivision: boolean
  onClose: () => void
  onCreated: (task: Task) => void
}

export function CreateTaskDialog({ staff, anyDivision, onClose, onCreated }: CreateTaskDialogProps) {
  const client = useQueryClient()
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [priority, setPriority] = useState<TaskPriority>('normal')
  const [due, setDue] = useState('')
  const [assigneeIds, setAssigneeIds] = useState<string[]>([])
  const [formError, setFormError] = useState<string | null>(null)
  const divisions = useDivisions()
  const [divisionId, setDivisionId] = useState('')
  const candidates = anyDivision ? staff.filter((user) => user.division_id === divisionId) : staff
  const mutation = useMutation({
    mutationFn: () =>
      createTask({
        title: title.trim(),
        description: description.trim() === '' ? undefined : description.trim(),
        priority,
        due_at: fromDateTimeLocal(due) ?? undefined,
        assignee_ids: assigneeIds,
      }),
    onSuccess: (task) => {
      void client.invalidateQueries({ queryKey: queryKeys.tasks })
      onCreated(task)
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (assigneeIds.length === 0) {
      setFormError('Pilih minimal satu staff.')
      return
    }
    setFormError(null)
    mutation.mutate()
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Buat tugas</DialogTitle>
          <DialogDescription>
            {anyDivision ? 'Penerima: staff aktif di divisi yang Anda pilih.' : 'Penerima: staff aktif di divisi Anda.'}
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <TaskFields
            title={title}
            setTitle={setTitle}
            description={description}
            setDescription={setDescription}
            priority={priority}
            setPriority={setPriority}
            due={due}
            setDue={setDue}
          />
          {anyDivision ? (
            <div className="space-y-1.5">
              <Label htmlFor="task-division">Divisi</Label>
              <NativeSelect
                id="task-division"
                className="w-full"
                value={divisionId}
                onChange={(event) => {
                  setDivisionId(event.target.value)
                  setAssigneeIds([])
                }}
              >
                <NativeSelectOption value="">Pilih divisi</NativeSelectOption>
                {(divisions.data ?? []).map((division) => (
                  <NativeSelectOption key={division.id} value={division.id}>
                    {division.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
          ) : null}
          <div className="space-y-1.5">
            <Label>Penerima</Label>
            <UserPicker
              users={candidates}
              selected={assigneeIds}
              onChange={setAssigneeIds}
              emptyText={anyDivision && divisionId === '' ? 'Pilih divisi dulu.' : 'Tidak ada staff aktif di divisi ini.'}
            />
          </div>
          {formError ? (
            <p role="alert" className="text-sm text-destructive">
              {formError}
            </p>
          ) : null}
          <InlineError error={mutation.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={title.trim() === '' || mutation.isPending}>
              Buat
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function buildTaskPatch(
  task: Pick<Task, 'title' | 'description' | 'priority' | 'due_at'>,
  values: { title: string; description: string; priority: TaskPriority; dueAt: string | null },
): UpdateTaskInput {
  const patch: UpdateTaskInput = {}
  const title = values.title.trim()
  const description = values.description.trim() === '' ? null : values.description.trim()
  if (title !== task.title) {
    patch.title = title
  }
  if (description !== task.description) {
    patch.description = description
  }
  if (values.priority !== task.priority) {
    patch.priority = values.priority
  }
  const currentDue = task.due_at === null ? null : new Date(task.due_at).getTime()
  const nextDue = values.dueAt === null ? null : new Date(values.dueAt).getTime()
  if (currentDue !== nextDue) {
    patch.due_at = values.dueAt
  }
  return patch
}

export function EditTaskDialog({ task, onClose }: { task: Task; onClose: () => void }) {
  const client = useQueryClient()
  const [title, setTitle] = useState(task.title)
  const [description, setDescription] = useState(task.description ?? '')
  const [priority, setPriority] = useState<TaskPriority>(task.priority)
  const [due, setDue] = useState(toDateTimeLocal(task.due_at))
  const patch = buildTaskPatch(task, { title, description, priority, dueAt: fromDateTimeLocal(due) })
  const mutation = useMutation({
    mutationFn: () => updateTask(task.id, patch),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: queryKeys.tasks })
      onClose()
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (Object.keys(patch).length === 0) {
      onClose()
      return
    }
    mutation.mutate()
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Ubah tugas</DialogTitle>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <TaskFields
            title={title}
            setTitle={setTitle}
            description={description}
            setDescription={setDescription}
            priority={priority}
            setPriority={setPriority}
            due={due}
            setDue={setDue}
          />
          <InlineError error={mutation.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={title.trim() === '' || mutation.isPending}>
              Simpan
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

interface RevisionDialogProps {
  assigneeName: string
  pending: boolean
  error: unknown
  onSubmit: (note: string) => void
  onClose: () => void
}

export function RevisionDialog({ assigneeName, pending, error, onSubmit, onClose }: RevisionDialogProps) {
  const [note, setNote] = useState('')

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (note.trim() !== '') {
      onSubmit(note.trim())
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Minta revisi</DialogTitle>
          <DialogDescription>Status {assigneeName} kembali ke Dikerjakan. Catatan revisi wajib diisi.</DialogDescription>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <div className="space-y-1.5">
            <Label htmlFor="revision-note">Catatan revisi</Label>
            <Textarea
              id="revision-note"
              maxLength={TASK_LIMITS.note}
              required
              value={note}
              onChange={(event) => {
                setNote(event.target.value)
              }}
            />
          </div>
          <InlineError error={error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Batal
            </Button>
            <Button type="submit" disabled={note.trim() === '' || pending}>
              Kirim revisi
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
