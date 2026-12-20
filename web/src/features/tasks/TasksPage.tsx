import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { useTaskList, useUserDirectory } from '@/api/queries'
import type { Profile, Task, TaskStatus } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { formatDateTime, priorityLabels, statusLabels } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { CreateTaskDialog } from './TaskDialogs'
import { StatusBadge, TaskDetail } from './TaskDetail'
import { assigneeOverdue, isFinal } from './transitions'

type Filter = 'active' | 'all'

function statusSummary(task: Task): string {
  const counts = new Map<TaskStatus, number>()
  for (const assignee of task.assignees) {
    counts.set(assignee.status, (counts.get(assignee.status) ?? 0) + 1)
  }
  return [...counts.entries()].map(([status, count]) => `${String(count)} ${statusLabels[status].toLowerCase()}`).join(', ')
}

export function TasksPage({ me }: { me: Profile }) {
  const isAdmin = me.role === 'admin'
  const manages = isAdmin || me.role === 'head'
  const tasks = useTaskList(isAdmin ? 'all' : manages ? 'division' : 'mine', true)
  const { users, nameOf } = useUserDirectory()
  const selectedId = useNavStore((state) => state.taskId)
  const openTask = useNavStore((state) => state.openTask)
  const [creating, setCreating] = useState(false)
  const [filter, setFilter] = useState<Filter>('active')
  const now = new Date()

  const staff = users.filter((user) => user.role === 'staff' && user.is_active && (isAdmin || user.division_id === me.division_id))

  const ownStatus = (task: Task) => task.assignees.find((assignee) => assignee.user_id === me.id)
  const relevant = (task: Task) =>
    manages ? task.assignees.some((assignee) => !isFinal(assignee.status)) : !isFinal(ownStatus(task)?.status ?? 'done')
  const items = (tasks.data ?? [])
    .filter((task) => filter === 'all' || relevant(task))
    .sort((a, b) => (a.due_at ?? '9999').localeCompare(b.due_at ?? '9999'))

  return (
    <div className="flex h-full min-h-0">
      <aside className="flex w-96 shrink-0 flex-col border-r">
        <div className="flex items-center gap-2 border-b p-3">
          <h1 className="flex-1 font-semibold">{isAdmin ? 'Semua tugas' : manages ? 'Tugas divisi' : 'Tugas saya'}</h1>
          {manages ? (
            <Button
              size="sm"
              onClick={() => {
                setCreating(true)
              }}
            >
              <PlusIcon />
              Buat tugas
            </Button>
          ) : null}
        </div>
        <div className="flex gap-1 border-b px-3 py-2">
          {(['active', 'all'] as const).map((value) => (
            <Button
              key={value}
              size="xs"
              variant={filter === value ? 'secondary' : 'ghost'}
              onClick={() => {
                setFilter(value)
              }}
            >
              {value === 'active' ? 'Berjalan' : 'Semua'}
            </Button>
          ))}
        </div>
        <div className="flex-1 overflow-y-auto">
          {tasks.isError ? (
            <div className="p-3">
              <ErrorNotice error={tasks.error} onRetry={() => void tasks.refetch()} />
            </div>
          ) : null}
          {tasks.isPending ? <p className="p-3 text-sm text-muted-foreground">Memuat tugas...</p> : null}
          {!tasks.isPending && items.length === 0 ? <p className="p-3 text-sm text-muted-foreground">Tidak ada tugas.</p> : null}
          <ul className="divide-y">
            {items.map((task) => {
              const own = ownStatus(task)
              const overdue = manages
                ? task.assignees.some((assignee) => assigneeOverdue(task, assignee, now))
                : own !== undefined && assigneeOverdue(task, own, now)
              return (
                <li key={task.id}>
                  <button
                    type="button"
                    className={`w-full space-y-1 px-3 py-2.5 text-left ${selectedId === task.id ? 'bg-muted' : 'hover:bg-muted/50'}`}
                    onClick={() => {
                      openTask(task.id)
                    }}
                  >
                    <div className="flex items-center gap-2">
                      <span className="min-w-0 flex-1 truncate text-sm font-medium">{task.title}</span>
                      {overdue ? <Badge variant="destructive">Terlambat</Badge> : null}
                    </div>
                    <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                      <span>{priorityLabels[task.priority]}</span>
                      <span>{task.due_at === null ? 'Tanpa tenggat' : formatDateTime(task.due_at)}</span>
                      {manages ? <span>{statusSummary(task)}</span> : own ? <StatusBadge status={own.status} /> : null}
                    </div>
                  </button>
                </li>
              )
            })}
          </ul>
        </div>
      </aside>
      <div className="min-w-0 flex-1 overflow-y-auto">
        {selectedId !== null ? (
          <TaskDetail key={selectedId} taskId={selectedId} me={me} nameOf={nameOf} />
        ) : (
          <div className="flex h-full items-center justify-center text-sm text-muted-foreground">Pilih tugas untuk melihat detail.</div>
        )}
      </div>
      {creating ? (
        <CreateTaskDialog
          staff={staff}
          anyDivision={isAdmin}
          onClose={() => {
            setCreating(false)
          }}
          onCreated={(task) => {
            setCreating(false)
            openTask(task.id)
          }}
        />
      ) : null}
    </div>
  )
}
