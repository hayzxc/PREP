import type { UploadInput, UploadTarget } from '@/api/endpoints'

type UploadContent = Omit<UploadInput, 'clientMsgId'>

export interface ClientMsgIds {
  idFor: (content: UploadContent) => string
  clear: () => void
}

function targetKey(target: UploadTarget): string[] {
  switch (target.kind) {
    case 'users':
      return [target.kind, ...target.userIds.toSorted()]
    case 'conversation':
      return [target.kind, target.conversationId]
    case 'task':
      return [target.kind, target.taskId]
  }
}

export function createClientMsgIds(): ClientMsgIds {
  let last: { key: string; id: string } | null = null
  return {
    idFor: ({ target, file, body }) => {
      const key = JSON.stringify([targetKey(target), file.name, file.size, file.type, file.lastModified, body])
      if (last?.key !== key) {
        last = { key, id: crypto.randomUUID() }
      }
      return last.id
    },
    clear: () => {
      last = null
    },
  }
}
