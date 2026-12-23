import {
  CalendarDaysIcon,
  CalendarOffIcon,
  ChevronRightIcon,
  ListChecksIcon,
  MessageCircleIcon,
  StampIcon,
  TreePalmIcon,
  UsersRoundIcon,
  type LucideIcon,
} from 'lucide-react'
import { useApprovalList, useConversations, useHrisSummary, useLeaveBalance, useLeaves, useTaskList, useUserDirectory } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { PersonAvatar } from '@/components/PersonAvatar'
import { LeaveTypeBadge } from '@/components/StatusBadges'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { LeaveButtons } from '@/features/hris/LeaveDialog'
import { canRequestLeave, managesHr } from '@/features/hris/permissions'
import type { View } from '@/features/shell/nav'
import { assigneeOverdue, isFinal } from '@/features/tasks/transitions'
import { approvalStatusLabels, formatDate, formatDateRange, formatDay, formatToday, leaveTypeLabels } from '@/lib/format'
import { cn } from '@/lib/utils'
import { useNavStore } from '@/stores/nav'

interface TileProps {
  label: string
  value: string | number
  hint?: string
  view: View
  icon: LucideIcon
  tone: string
}

function Tile({ label, value, hint, view, icon: Icon, tone }: TileProps) {
  const setView = useNavStore((state) => state.setView)
  return (
    <button
      type="button"
      className="grid grid-cols-[minmax(0,1fr)_auto] content-start items-start gap-x-2 rounded-2xl bg-card p-4 text-left shadow-card hover:ring-2 hover:ring-ring"
      onClick={() => {
        setView(view)
      }}
    >
      <span className="text-sm text-muted-foreground">{label}</span>
      <span className={cn('flex size-9 items-center justify-center rounded-xl', tone)}>
        <Icon className="size-4.5" aria-hidden />
      </span>
      <span className="col-span-2 text-2xl font-semibold tracking-tight break-words tabular-nums">{value}</span>
      {hint ? <span className="col-span-2 mt-1 text-xs text-muted-foreground">{hint}</span> : null}
    </button>
  )
}

function valueOf(query: { isPending: boolean; isError: boolean }, value: string | number): string | number {
  if (query.isPending) {
    return '...'
  }
  return query.isError ? 'Gagal dimuat' : value
}

function UnreadTile() {
  const conversations = useConversations()
  const waiting = (conversations.data ?? []).filter((item) => item.unread_count > 0)
  const unread = waiting.reduce((total, item) => total + item.unread_count, 0)
  return (
    <Tile
      label="Pesan belum dibaca"
      value={valueOf(conversations, unread)}
      hint={unread > 0 ? `Di ${String(waiting.length)} percakapan` : undefined}
      view="chat"
      icon={MessageCircleIcon}
      tone="bg-identity-1 text-identity-1-foreground"
    />
  )
}

function LatestLeaveTile() {
  const leaves = useLeaves('mine')
  const latest = leaves.data?.[0]
  return (
    <Tile
      label="Cuti/izin terakhir"
      value={valueOf(leaves, latest ? approvalStatusLabels[latest.status] : 'Belum ada')}
      icon={CalendarDaysIcon}
      tone="bg-identity-3 text-identity-3-foreground"
      hint={latest ? `${leaveTypeLabels[latest.leave_type]}, ${formatDateRange(latest.start_date, latest.end_date)}` : undefined}
      view="leave"
    />
  )
}

function LeaveBalanceTile() {
  const balance = useLeaveBalance()
  return (
    <Tile
      label="Sisa cuti tahun ini"
      value={valueOf(balance, `${String(balance.data?.remaining_days ?? 0)} hari`)}
      icon={TreePalmIcon}
      tone="bg-identity-6 text-identity-6-foreground"
      hint={balance.data ? `dari ${String(balance.data.total_days)} hari` : undefined}
      view="leave"
    />
  )
}

function TaskTile({ me }: { me: Profile }) {
  const tasks = useTaskList(me.role === 'admin' ? 'all' : me.role === 'head' ? 'division' : 'mine', true)
  const now = new Date()
  const open = (tasks.data ?? []).filter((task) => task.assignees.some((assignee) => !isFinal(assignee.status)))
  const overdue = open.filter((task) => task.assignees.some((assignee) => assigneeOverdue(task, assignee, now)))
  return (
    <Tile
      label="Tugas berjalan"
      value={valueOf(tasks, open.length)}
      icon={ListChecksIcon}
      tone="bg-identity-2 text-identity-2-foreground"
      hint={tasks.isSuccess ? `${String(overdue.length)} lewat tenggat` : undefined}
      view="tasks"
    />
  )
}

function InboxTile() {
  const inbox = useApprovalList('inbox')
  const items = inbox.data?.pages.flatMap((page) => page.items) ?? []
  const oldest = items.map((item) => item.created_at).sort()[0]
  return (
    <Tile
      label="Perlu diputuskan"
      value={valueOf(inbox, inbox.hasNextPage ? `${String(items.length)}+` : items.length)}
      hint={oldest !== undefined && !inbox.hasNextPage ? `Tertua: ${formatDay(oldest)}` : undefined}
      view="approvals"
      icon={StampIcon}
      tone="bg-identity-5 text-identity-5-foreground"
    />
  )
}

function HrTiles() {
  const summary = useHrisSummary()
  return (
    <>
      <Tile
        label="Tidak masuk hari ini"
        value={valueOf(summary, summary.data?.absent_today.length ?? 0)}
        hint={summary.data ? `Dari ${String(summary.data.active_employees)} karyawan` : undefined}
        view="hris"
        icon={CalendarOffIcon}
        tone="bg-identity-3 text-identity-3-foreground"
      />
      <Tile
        label="Karyawan aktif"
        value={valueOf(summary, summary.data?.active_employees ?? 0)}
        view="hris"
        icon={UsersRoundIcon}
        tone="bg-identity-6 text-identity-6-foreground"
      />
    </>
  )
}

function InboxCard() {
  const inbox = useApprovalList('inbox')
  const { nameOf } = useUserDirectory()
  const openApproval = useNavStore((state) => state.openApproval)
  const items = (inbox.data?.pages.flatMap((page) => page.items) ?? []).slice(0, 5)
  return (
    <Card role="region" aria-labelledby="home-inbox">
      <CardHeader>
        <CardTitle>
          <h2 id="home-inbox">Menunggu keputusan Anda</h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        {inbox.isError ? <ErrorNotice error={inbox.error} onRetry={() => void inbox.refetch()} /> : null}
        {inbox.isSuccess && items.length === 0 ? <p className="text-muted-foreground">Tidak ada pengajuan yang menunggu.</p> : null}
        <ul className="divide-y">
          {items.map((approval) => (
            <li key={approval.id}>
              <button
                type="button"
                className="flex min-h-14 w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-secondary"
                onClick={() => {
                  openApproval(approval.id)
                }}
              >
                <PersonAvatar userId={approval.requester_id} name={nameOf(approval.requester_id)} />
                <span className="min-w-0 flex-1">
                  <span className="block font-medium break-words">{approval.title}</span>
                  <span className="block text-xs text-muted-foreground">Dari {nameOf(approval.requester_id)}</span>
                </span>
                <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" aria-hidden />
              </button>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

function AbsentCard() {
  const summary = useHrisSummary()
  return (
    <Card role="region" aria-labelledby="home-absent">
      <CardHeader>
        <CardTitle>
          <h2 id="home-absent">Tidak masuk hari ini</h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        {summary.isError ? <ErrorNotice error={summary.error} onRetry={() => void summary.refetch()} /> : null}
        {summary.data?.absent_today.length === 0 ? (
          <p className="text-muted-foreground">Tidak ada yang cuti atau izin hari ini.</p>
        ) : null}
        <ul className="divide-y">
          {(summary.data?.absent_today ?? []).map((absence) => (
            <li key={absence.user_id} className="flex min-h-14 items-center gap-3 px-2 py-2">
              <PersonAvatar userId={absence.user_id} name={absence.user_name} />
              <div className="min-w-0 flex-1">
                <p className="font-medium">{absence.user_name}</p>
                <p className="text-xs text-muted-foreground">
                  {[absence.division_name, `sampai ${formatDate(absence.end_date)}`].filter((part) => part !== null).join(', ')}
                </p>
              </div>
              <LeaveTypeBadge type={absence.leave_type} />
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

export function HomePage({ me }: { me: Profile }) {
  const decides = me.role === 'admin' || me.role === 'head'
  const requestsLeave = canRequestLeave(me.role)
  const hr = managesHr(me.role)
  return (
    <div className="h-full space-y-5 overflow-y-auto px-3 pt-2 pb-4 md:pt-4 md:pr-6 md:pb-6 md:pl-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Halo, {me.name}</h1>
          <p className="text-sm text-muted-foreground">{formatToday()}</p>
        </div>
        {requestsLeave ? <LeaveButtons me={me} /> : null}
      </div>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(10rem,100%),1fr))] gap-3">
        {decides ? <InboxTile /> : null}
        <UnreadTile />
        {requestsLeave ? (
          <>
            <LatestLeaveTile />
            <LeaveBalanceTile />
          </>
        ) : null}
        {hr ? <HrTiles /> : null}
        {me.role !== 'hr' ? <TaskTile me={me} /> : null}
      </div>
      {decides || hr ? (
        <div className="grid items-start gap-3 lg:grid-cols-2">
          {decides ? <InboxCard /> : null}
          {hr ? <AbsentCard /> : null}
        </div>
      ) : null}
    </div>
  )
}
