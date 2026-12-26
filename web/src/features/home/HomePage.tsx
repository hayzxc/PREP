import { useApprovalList, useConversations, useHrisSummary, useLeaveBalance, useLeaves, useTaskList, useUserDirectory } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { LeaveButtons } from '@/features/hris/LeaveDialog'
import { canRequestLeave, managesHr } from '@/features/hris/permissions'
import type { View } from '@/features/shell/nav'
import { assigneeOverdue, isFinal } from '@/features/tasks/transitions'
import { approvalStatusLabels, formatDate, formatDateRange, leaveTypeLabels } from '@/lib/format'
import { useNavStore } from '@/stores/nav'
import { PayrollCostSection } from './PayrollCostSection'

interface TileProps {
  label: string
  value: string | number
  hint?: string
  view: View
}

function Tile({ label, value, hint, view }: TileProps) {
  const setView = useNavStore((state) => state.setView)
  return (
    <button
      type="button"
      className="flex flex-col rounded-xl bg-card p-4 text-left ring-1 ring-foreground/10 hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
      onClick={() => {
        setView(view)
      }}
    >
      <span className="block text-sm text-muted-foreground">{label}</span>
      <span className="mt-1 block text-2xl font-semibold">{value}</span>
      {hint ? <span className="mt-1 block text-xs text-muted-foreground">{hint}</span> : null}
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
  const unread = (conversations.data ?? []).reduce((total, item) => total + item.unread_count, 0)
  return <Tile label="Pesan belum dibaca" value={valueOf(conversations, unread)} view="chat" />
}

function LatestLeaveTile() {
  const leaves = useLeaves('mine')
  const latest = leaves.data?.[0]
  return (
    <Tile
      label="Cuti/izin terakhir"
      value={valueOf(leaves, latest ? approvalStatusLabels[latest.status] : 'Belum ada')}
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
      hint={tasks.isSuccess ? `${String(overdue.length)} lewat tenggat` : undefined}
      view="tasks"
    />
  )
}

function InboxTile() {
  const inbox = useApprovalList('inbox')
  const count = inbox.data?.pages.flatMap((page) => page.items).length ?? 0
  return <Tile label="Perlu diputuskan" value={valueOf(inbox, inbox.hasNextPage ? `${String(count)}+` : count)} view="approvals" />
}

function HrTiles() {
  const summary = useHrisSummary()
  return (
    <>
      <Tile label="Tidak masuk hari ini" value={valueOf(summary, summary.data?.absent_today.length ?? 0)} view="hris" />
      <Tile label="Karyawan aktif" value={valueOf(summary, summary.data?.active_employees ?? 0)} view="hris" />
    </>
  )
}

function InboxCard() {
  const inbox = useApprovalList('inbox')
  const { nameOf } = useUserDirectory()
  const openApproval = useNavStore((state) => state.openApproval)
  const items = (inbox.data?.pages.flatMap((page) => page.items) ?? []).slice(0, 5)
  return (
    <Card>
      <CardHeader>
        <CardTitle>Menunggu keputusan Anda</CardTitle>
      </CardHeader>
      <CardContent>
        {inbox.isError ? <ErrorNotice error={inbox.error} onRetry={() => void inbox.refetch()} /> : null}
        {inbox.isSuccess && items.length === 0 ? <p className="text-muted-foreground">Tidak ada pengajuan yang menunggu.</p> : null}
        <ul className="divide-y">
          {items.map((approval) => (
            <li key={approval.id}>
              <button
                type="button"
                className="w-full rounded-md px-2 py-2 text-left hover:bg-muted/50"
                onClick={() => {
                  openApproval(approval.id)
                }}
              >
                <span className="block font-medium">{approval.title}</span>
                <span className="block text-xs text-muted-foreground">Dari {nameOf(approval.requester_id)}</span>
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
    <Card>
      <CardHeader>
        <CardTitle>Tidak masuk hari ini</CardTitle>
      </CardHeader>
      <CardContent>
        {summary.isError ? <ErrorNotice error={summary.error} onRetry={() => void summary.refetch()} /> : null}
        {summary.data?.absent_today.length === 0 ? (
          <p className="text-muted-foreground">Tidak ada yang cuti atau izin hari ini.</p>
        ) : null}
        <ul className="divide-y">
          {(summary.data?.absent_today ?? []).map((absence) => (
            <li key={absence.user_id} className="px-2 py-2">
              <p className="font-medium">{absence.user_name}</p>
              <p className="text-xs text-muted-foreground">
                {[absence.division_name, leaveTypeLabels[absence.leave_type], `sampai ${formatDate(absence.end_date)}`]
                  .filter((part) => part !== null)
                  .join(', ')}
              </p>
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
    <div className="h-full space-y-6 overflow-y-auto p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-lg font-semibold">Halo, {me.name}</h1>
        {requestsLeave ? <LeaveButtons me={me} /> : null}
      </div>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5">
        {decides ? <InboxTile /> : null}
        <UnreadTile />
        {requestsLeave ? <LatestLeaveTile /> : null}
        {requestsLeave ? <LeaveBalanceTile /> : null}
        {hr ? <HrTiles /> : null}
        {me.role !== 'hr' ? <TaskTile me={me} /> : null}
      </div>
      {decides || hr ? (
        <div className="grid gap-4 lg:grid-cols-2">
          {decides ? <InboxCard /> : null}
          {hr ? <AbsentCard /> : null}
        </div>
      ) : null}
      {hr ? <PayrollCostSection /> : null}
    </div>
  )
}
