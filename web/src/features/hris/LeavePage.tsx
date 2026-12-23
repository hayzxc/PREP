import type { Profile } from '@/api/schemas'
import { Page } from '@/components/Page'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { AttendanceTable, TodayAttendanceCard } from './Attendance'
import { LeaveBalanceText } from './LeaveBalanceText'
import { LeaveButtons } from './LeaveDialog'
import { LeaveTable } from './LeaveTable'

export function LeavePage({ me }: { me: Profile }) {
  return (
    <Page title="Cuti & Izin" subtitle={<LeaveBalanceText />} actions={<LeaveButtons me={me} />}>
      <Card>
        <CardHeader>
          <CardTitle>Pengajuan saya</CardTitle>
        </CardHeader>
        <CardContent>
          <LeaveTable me={me} scope="mine" />
        </CardContent>
      </Card>
      <TodayAttendanceCard />
      <Card>
        <CardHeader>
          <CardTitle>Riwayat absensi</CardTitle>
        </CardHeader>
        <CardContent>
          <AttendanceTable scope="mine" />
        </CardContent>
      </Card>
    </Page>
  )
}
