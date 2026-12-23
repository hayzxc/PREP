import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { useTaskList, useUserDirectory } from '@/api/queries'
import type { Profile, Task, TaskStatus } from '@/api/schemas'
import { EmptyState } from '@/components/EmptyState'
import { ErrorNotice } from '@/components/ErrorNotice'
import { ListDetail, ListRow } from '@/components/ListDetail'
import { OverdueBadge, TaskStatusBadge } from '@/components/StatusBadges'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { formatDateTime, priorityLabels } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { CreateTaskDialog } from './TaskDialogs'
import { TaskDetail } from './TaskDetail'
import { assigneeOverdue, isFinal } from './transitions'

type Filter = 'active' | 'all'

const filters: { value: Filter; label: string }[] = [
  { value: 'active', label: 'Berjalan' },
  { value: 'all', label: 'Semua' },
]

function statusCounts(task: Task): [TaskStatus, number][] {
  const counts = new Map<TaskStatus, number>()
  for (const assignee of task.assignees) {
    counts.set(assignee.status, (counts.get(assignee.status) ?? 0) + 1)
  }
  return [...counts.entries()]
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

  const list = (
    <>
      <div className="flex min-h-15 items-center gap-2 py-2 pr-3 pl-4">
        <h1 className="flex-1 text-base font-semibold">{isAdmin ? 'Semua tugas' : manages ? 'Tugas divisi' : 'Tugas saya'}</h1>
        {manages ? (
          <Button
            onClick={() => {
              setCreating(true)
            }}
          >
            <PlusIcon />
            Buat tugas
          </Button>
        ) : null}
      </div>
      <div className="border-b px-3 pb-3">
        <Segmented label="Tampilkan" options={filters} value={filter} onChange={setFilter} />
      </div>
      <div className="flex-1 overflow-y-auto p-2">
        {tasks.isError ? <ErrorNotice error={tasks.error} onRetry={() => void tasks.refetch()} /> : null}
        {tasks.isPending ? <p className="p-2 text-sm text-muted-foreground">Memuat tugas...</p> : null}
        {tasks.isSuccess && items.length === 0 ? (
          <p className="p-2 text-sm text-muted-foreground">
            {filter === 'active' ? 'Tidak ada tugas yang berjalan.' : 'Belum ada tugas.'}
          </p>
        ) : null}
        <ul className="space-y-0.5">
          {items.map((task) => {
            const own = ownStatus(task)
            const overdue = manages
              ? task.assignees.some((assignee) => assigneeOverdue(task, assignee, now))
              : own !== undefined && assigneeOverdue(task, own, now)
            return (
              <ListRow
                key={task.id}
                title={task.title}
                selected={selectedId === task.id}
                badges={
                  <>
                    {manages
                      ? statusCounts(task).map(([status, count]) => <TaskStatusBadge key={status} status={status} count={count} />)
                      : own
                        ? <TaskStatusBadge status={own.status} />
                        : null}
                    {overdue ? <OverdueBadge /> : null}
                  </>
                }
                onOpen={() => {
                  openTask(task.id)
                }}
              >
                {task.due_at === null ? 'Tanpa tenggat' : `Tenggat ${formatDateTime(task.due_at)}`}, prioritas{' '}
                {priorityLabels[task.priority].toLowerCase()}
              </ListRow>
            )
          })}
        </ul>
      </div>
    </>
  )

  return (
    <>
      <ListDetail
        list={list}
        detail={selectedId === null ? null : <TaskDetail key={selectedId} taskId={selectedId} me={me} nameOf={nameOf} />}
        empty={
          <EmptyState title="Pilih tugas">
            <p>Detail, lampiran, dan komentarnya tampil di sini.</p>
          </EmptyState>
        }
        onBack={() => {
          openTask(null)
        }}
      />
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
    </>
  )
}
