import type { Role, Task, TaskAssignee, TaskStatus } from '@/api/schemas'

export interface StatusAction {
  to: TaskStatus
  label: string
  needsNote: boolean
  tone: 'default' | 'destructive' | 'outline'
}

export interface TaskActor {
  id: string
  role: Role
  divisionId: string | null
}

const staffMoves: Partial<Record<TaskStatus, StatusAction>> = {
  assigned: { to: 'in_progress', label: 'Mulai kerjakan', needsNote: false, tone: 'default' },
  in_progress: { to: 'review', label: 'Serahkan untuk ditinjau', needsNote: false, tone: 'default' },
}

const cancellable: readonly TaskStatus[] = ['assigned', 'in_progress', 'review']

export function managesTask(actor: TaskActor, task: Pick<Task, 'division_id'>): boolean {
  if (actor.role === 'admin') {
    return true
  }
  return actor.role === 'head' && actor.divisionId !== null && actor.divisionId === task.division_id
}

export function availableActions(
  actor: TaskActor,
  task: Pick<Task, 'division_id'>,
  assignee: Pick<TaskAssignee, 'user_id' | 'status'>,
): StatusAction[] {
  if (actor.role === 'staff') {
    if (assignee.user_id !== actor.id) {
      return []
    }
    const move = staffMoves[assignee.status]
    return move ? [move] : []
  }
  if (!managesTask(actor, task)) {
    return []
  }
  const actions: StatusAction[] = []
  if (assignee.status === 'review') {
    actions.push({ to: 'done', label: 'Tandai selesai', needsNote: false, tone: 'default' })
    actions.push({ to: 'in_progress', label: 'Minta revisi', needsNote: true, tone: 'outline' })
  }
  if (cancellable.includes(assignee.status)) {
    actions.push({ to: 'cancelled', label: 'Batalkan', needsNote: false, tone: 'destructive' })
  }
  return actions
}

export function isFinal(status: TaskStatus): boolean {
  return status === 'done' || status === 'cancelled'
}

export function isOverdue(dueAt: string | null, status: TaskStatus, now: Date): boolean {
  if (dueAt === null || isFinal(status)) {
    return false
  }
  return new Date(dueAt).getTime() < now.getTime()
}

export function assigneeOverdue(task: Pick<Task, 'due_at'>, assignee: TaskAssignee, now: Date): boolean {
  return assignee.overdue ?? isOverdue(task.due_at, assignee.status, now)
}

export function canAttachToTask(actor: TaskActor, task: Pick<Task, 'division_id' | 'assignees'>): boolean {
  if (managesTask(actor, task)) {
    return true
  }
  if (actor.role !== 'staff') {
    return false
  }
  const own = task.assignees.find((assignee) => assignee.user_id === actor.id)
  return own !== undefined && !isFinal(own.status)
}

export const TASK_LIMITS = {
  title: 200,
  description: 10000,
  note: 2000,
  comment: 5000,
} as const

export function canEditTask(actor: TaskActor, task: Pick<Task, 'division_id' | 'assignees'>): boolean {
  return managesTask(actor, task) && task.assignees.some((assignee) => !isFinal(assignee.status))
}
