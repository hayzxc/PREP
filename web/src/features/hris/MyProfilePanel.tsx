import { useDivisions, useEmployeeMutations, useMyEmployeeProfile } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Facts } from '@/components/Facts'
import { EmploymentStatusBadge } from '@/components/StatusBadges'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { formatDate, roleLabels } from '@/lib/format'
import { amountText, bankAccountText } from './employeeText'
import { MutationTable } from './MutationTable'

export function MyProfilePanel({ me }: { me: Profile }) {
  const profile = useMyEmployeeProfile()
  const mutations = useEmployeeMutations(me.id)
  const divisions = useDivisions()

  const divisionName = (divisionId: string | null) => {
    if (divisionId === null) {
      return '-'
    }
    return divisions.data?.find((division) => division.id === divisionId)?.name ?? 'Tidak dikenal'
  }

  if (profile.isPending) {
    return <p className="text-sm text-muted-foreground">Memuat profil kepegawaian...</p>
  }

  if (profile.isError) {
    return <ErrorNotice error={profile.error} onRetry={() => void profile.refetch()} />
  }

  const employee = profile.data

  return (
    <div className="space-y-3">
      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-2">
          <CardTitle className="text-base">Informasi Karyawan</CardTitle>
          <EmploymentStatusBadge status={employee.employment_status} />
        </CardHeader>
        <CardContent>
          <Facts
            items={[
              ['Nama', employee.name],
              ['Email', employee.email ?? me.email],
              ['Peran', roleLabels[employee.role]],
              ['NIK / Kode Karyawan', employee.employee_code ?? '-'],
              ['Divisi', employee.division_name ?? divisionName(employee.division_id)],
              ['Jabatan', employee.job_title ?? '-'],
              ['Tanggal Bergabung', employee.joined_at ? formatDate(employee.joined_at) : '-'],
              ['Telepon', employee.phone ?? '-'],
              ['Alamat', employee.address ?? '-'],
              ['Rekening Bank', bankAccountText(employee)],
              ['Gaji Pokok', amountText(employee.base_salary)],
              ['Tunjangan Tetap', amountText(employee.allowances)],
            ]}
          />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Riwayat Mutasi Divisi & Jabatan</CardTitle>
        </CardHeader>
        <CardContent>
          {mutations.isPending ? <p className="text-sm text-muted-foreground">Memuat riwayat mutasi...</p> : null}
          {mutations.isError ? <ErrorNotice error={mutations.error} onRetry={() => void mutations.refetch()} /> : null}
          {mutations.data ? <MutationTable mutations={mutations.data} divisionName={divisionName} /> : null}
        </CardContent>
      </Card>
    </div>
  )
}
