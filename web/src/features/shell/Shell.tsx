import { useMutation, useQueryClient } from '@tanstack/react-query'
import { lazy, Suspense } from 'react'
import { logout } from '@/api/endpoints'
import { ApiError } from '@/api/client'
import { describeError } from '@/api/errors'
import type { Profile } from '@/api/schemas'
import { Button } from '@/components/ui/button'
import { FileDialog } from '@/features/files/FileDialog'
import { NotificationBell } from '@/features/notifications/NotificationBell'
import { roleLabels } from '@/lib/format'
import type { ConnectionStatus } from '@/realtime/connection'
import { resumeRealtime, stopRealtime, useRealtime } from '@/realtime/useRealtime'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { toastError } from '@/stores/toast'
import { MainNav } from './MainNav'
import { canOpen } from './nav'
import { endSession } from './session'

const ChatPage = lazy(() => import('@/features/chat/ChatPage').then((module) => ({ default: module.ChatPage })))
const TasksPage = lazy(() => import('@/features/tasks/TasksPage').then((module) => ({ default: module.TasksPage })))
const FilesPage = lazy(() => import('@/features/files/FilesPage').then((module) => ({ default: module.FilesPage })))
const AdminPage = lazy(() => import('@/features/admin/AdminPage').then((module) => ({ default: module.AdminPage })))

const connectionLabels: Record<ConnectionStatus, string> = {
  connecting: 'Menyambungkan...',
  online: 'Tersambung',
  reconnecting: 'Koneksi terputus, menyambung ulang...',
  stopped: 'Tidak tersambung',
}

export function Shell({ me }: { me: Profile }) {
  const client = useQueryClient()
  const view = useNavStore((state) => state.view)
  const setView = useNavStore((state) => state.setView)
  const connection = useChatStore((state) => state.connection)
  useRealtime(me.id)

  const signOut = useMutation({
    mutationFn: async () => {
      stopRealtime()
      await logout()
    },
    onSuccess: () => {
      endSession(client)
    },
    onError: (error) => {
      if (!(error instanceof ApiError && error.status === 401)) {
        resumeRealtime()
      }
      toastError(describeError(error))
    },
  })

  const current = canOpen(me.role, view) ? view : 'chat'

  return (
    <div className="flex h-screen flex-col">
      <header className="flex items-center gap-4 border-b px-4 py-2">
        <span className="font-semibold">Kantor</span>
        <MainNav role={me.role} current={current} onSelect={setView} />
        <div className="flex-1" />
        <span
          className={`text-xs ${connection === 'online' ? 'text-emerald-600' : 'text-amber-600'}`}
          role="status"
          aria-live="polite"
        >
          {connectionLabels[connection]}
        </span>
        <NotificationBell />
        <div className="text-right text-sm leading-tight">
          <p className="font-medium">{me.name}</p>
          <p className="text-xs text-muted-foreground">{roleLabels[me.role]}</p>
        </div>
        <Button
          size="sm"
          variant="outline"
          disabled={signOut.isPending}
          onClick={() => {
            signOut.mutate()
          }}
        >
          Keluar
        </Button>
      </header>
      <main className="min-h-0 flex-1">
        <Suspense fallback={<p className="p-6 text-sm text-muted-foreground">Memuat...</p>}>
          {current === 'chat' ? <ChatPage me={me} /> : null}
          {current === 'tasks' ? <TasksPage me={me} /> : null}
          {current === 'files' ? <FilesPage me={me} /> : null}
          {current === 'admin' && me.role === 'admin' ? <AdminPage me={me} /> : null}
        </Suspense>
      </main>
      <FileDialog selfId={me.id} />
    </div>
  )
}
