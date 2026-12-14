import type { Task, TaskAssignee } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { availableActions, type StatusAction, type TaskActor } from './transitions'

interface StatusActionsProps {
  actor: TaskActor
  task: Pick<Task, 'division_id'>
  assignee: Pick<TaskAssignee, 'user_id' | 'status'>
  disabled: boolean
  onAction: (action: StatusAction) => void
}

export function StatusActions({ actor, task, assignee, disabled, onAction }: StatusActionsProps) {
  const actions = availableActions(actor, task, assignee)
  if (actions.length === 0) {
    return null
  }
  return (
    <div className="flex flex-wrap gap-1.5">
      {actions.map((action) => (
        <Button
          key={`${action.to}-${action.label}`}
          size="xs"
          variant={action.tone}
          disabled={disabled}
          onClick={() => {
            onAction(action)
          }}
        >
          {action.label}
        </Button>
      ))}
    </div>
  )
}
