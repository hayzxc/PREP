import { useMutation, useQueryClient } from '@tanstack/react-query'
import { WifiOffIcon } from 'lucide-react'
import { lazy, Suspense } from 'react'
import { logout } from '@/api/endpoints'
import { ApiError } from '@/api/client'
import { describeError } from '@/api/errors'
import type { Profile } from '@/api/schemas'
import { Logo } from '@/components/Logo'
import { FileDialog } from '@/features/files/FileDialog'
import { NotificationBell } from '@/features/notifications/NotificationBell'
import { useNarrowScreen } from '@/lib/useNarrowScreen'
import type { ConnectionStatus } from '@/realtime/connection'
import { resumeRealtime, stopRealtime, useRealtime } from '@/realtime/useRealtime'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { toastError } from '@/stores/toast'
import { AccountMenu } from './AccountMenu'
import { BottomNav } from './BottomNav'
import { MainNav } from './MainNav'
import { navItemsFor, resolveView } from './nav'
import { QuickSearch } from './QuickSearch'
import { SearchDialog } from './SearchDialog'
import { endSession } from './session'
import { useNavCounts } from './useNavCounts'

const HomePage = lazy(() => import('@/features/home/HomePage').then((module) => ({ default: module.HomePage })))
const LeavePage = lazy(() => import('@/features/hris/LeavePage').then((module) => ({ default: module.LeavePage })))
const HrisPage = lazy(() => import('@/features/hris/HrisPage').then((module) => ({ default: module.HrisPage })))
const ProfilePage = lazy(() => import('@/features/profile/ProfilePage').then((module) => ({ default: module.ProfilePage })))
const ChatPage = lazy(() => import('@/features/chat/ChatPage').then((module) => ({ default: module.ChatPage })))
const TasksPage = lazy(() => import('@/features/tasks/TasksPage').then((module) => ({ default: module.TasksPage })))
const ApprovalsPage = lazy(() =>
  import('@/features/approvals/ApprovalsPage').then((module) => ({ default: module.ApprovalsPage })),
)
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
  const narrow = useNarrowScreen()
  const counts = useNavCounts(me.role)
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

  const current = resolveView(me.role, view)
  const items = navItemsFor(me.role)

  return (
    <div className="flex h-dvh flex-col">
      <header className="flex h-14 shrink-0 items-center gap-1.5 px-3 md:gap-2 md:px-4 print:hidden">
        <span className="flex flex-1 items-center gap-2.5 text-lg font-semibold tracking-tight">
          <Logo />
          PRERP
        </span>
        {narrow ? (
          <SearchDialog me={me} />
        ) : (
          <div className="w-full max-w-96">
            <QuickSearch me={me} />
          </div>
        )}
        <div className="flex items-center justify-end gap-1.5 md:flex-1 md:gap-2">
          <NotificationBell />
          <AccountMenu
            me={me}
            connectionLabel={connectionLabels[connection]}
            current={current}
            signingOut={signOut.isPending}
            onSelect={setView}
            onSignOut={() => {
              signOut.mutate()
            }}
          />
        </div>
      </header>
      <p
        role="status"
        className={
          connection === 'reconnecting'
            ? 'flex shrink-0 items-center justify-center gap-2 bg-warning-soft px-4 py-1.5 text-sm text-warning print:hidden'
            : 'sr-only'
        }
      >
        <WifiOffIcon className="size-4 shrink-0" aria-hidden />
        {connectionLabels[connection]}
      </p>
      <div className="flex min-h-0 flex-1">
        {narrow ? null : <MainNav items={items} counts={counts} current={current} onSelect={setView} />}
        <main className="min-w-0 flex-1">
          <Suspense fallback={<p className="p-6 text-sm text-muted-foreground">Memuat...</p>}>
            {current === 'home' ? <HomePage me={me} /> : null}
            {current === 'leave' ? <LeavePage me={me} /> : null}
            {current === 'hris' ? <HrisPage me={me} /> : null}
            {current === 'profile' ? <ProfilePage me={me} /> : null}
            {current === 'chat' ? <ChatPage me={me} /> : null}
            {current === 'tasks' ? <TasksPage me={me} /> : null}
            {current === 'approvals' ? <ApprovalsPage me={me} /> : null}
            {current === 'admin' && me.role === 'admin' ? <AdminPage me={me} /> : null}
          </Suspense>
        </main>
      </div>
      {narrow ? <BottomNav items={items} counts={counts} current={current} onSelect={setView} /> : null}
      <FileDialog selfId={me.id} />
    </div>
  )
}
