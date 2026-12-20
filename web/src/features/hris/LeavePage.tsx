import type { Profile } from '@/api/schemas'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { AttendanceTable, TodayAttendanceCard } from './Attendance'
import { LeaveBalanceText } from './LeaveBalanceText'
import { LeaveButtons } from './LeaveDialog'
import { LeaveTable } from './LeaveTable'

export function LeavePage({ me }: { me: Profile }) {
  return (
    <div className="h-full space-y-6 overflow-y-auto p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold">Cuti & Izin</h1>
          <LeaveBalanceText />
        </div>
        <LeaveButtons me={me} />
      </div>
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
    </div>
  )
}
