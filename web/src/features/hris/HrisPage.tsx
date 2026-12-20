import type { Profile } from '@/api/schemas'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { AttendanceTable } from './Attendance'
import { EmployeesPanel } from './EmployeesPanel'
import { LeaveTable } from './LeaveTable'
import { PayrollPanel } from './PayrollPanel'
import { managesHr } from './permissions'

export function HrisPage({ me }: { me: Profile }) {
  const manages = managesHr(me.role)
  return (
    <div className="h-full overflow-y-auto p-6">
      <h1 className="mb-4 text-lg font-semibold">HRIS</h1>
      <Tabs defaultValue="employees">
        <TabsList>
          <TabsTrigger value="employees">Data karyawan</TabsTrigger>
          {manages ? <TabsTrigger value="leaves">Cuti & izin</TabsTrigger> : null}
          <TabsTrigger value="attendance">Absensi</TabsTrigger>
          {manages ? <TabsTrigger value="payroll">Penggajian</TabsTrigger> : null}
        </TabsList>
        <TabsContent value="employees" className="pt-4">
          <EmployeesPanel me={me} />
        </TabsContent>
        {manages ? (
          <TabsContent value="leaves" className="pt-4">
            <LeaveTable me={me} scope="all" />
          </TabsContent>
        ) : null}
        <TabsContent value="attendance" className="pt-4">
          <AttendanceTable scope={manages ? 'all' : 'division'} />
        </TabsContent>
        {manages ? (
          <TabsContent value="payroll" className="pt-4">
            <PayrollPanel />
          </TabsContent>
        ) : null}
      </Tabs>
    </div>
  )
}
