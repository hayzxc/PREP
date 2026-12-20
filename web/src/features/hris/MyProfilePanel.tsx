import { useDivisions, useEmployeeMutations, useMyEmployeeProfile } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { employmentStatusLabels, formatCurrency, formatDate, roleLabels } from '@/lib/format'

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
    <div className="space-y-6">
      <Card>
        <CardHeader className="flex flex-row items-center justify-between gap-2">
          <CardTitle className="text-base">Informasi Karyawan</CardTitle>
          <Badge variant={employee.employment_status === 'active' ? 'secondary' : 'outline'}>
            {employmentStatusLabels[employee.employment_status]}
          </Badge>
        </CardHeader>
        <CardContent>
          <dl className="grid gap-4 text-sm sm:grid-cols-2 lg:grid-cols-3">
            <div>
              <dt className="text-xs text-muted-foreground">Nama</dt>
              <dd className="font-medium">{employee.name}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Email</dt>
              <dd>{employee.email ?? me.email}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Peran</dt>
              <dd>{roleLabels[employee.role]}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">NIK / Kode Karyawan</dt>
              <dd>{employee.employee_code ?? '-'}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Divisi</dt>
              <dd>{employee.division_name ?? divisionName(employee.division_id)}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Jabatan</dt>
              <dd>{employee.job_title ?? '-'}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Tanggal Bergabung</dt>
              <dd>{employee.joined_at ? formatDate(employee.joined_at) : '-'}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Telepon</dt>
              <dd>{employee.phone ?? '-'}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Alamat</dt>
              <dd>{employee.address ?? '-'}</dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Rekening Bank</dt>
              <dd>
                {employee.bank_name || employee.bank_account
                  ? `${employee.bank_name ?? '-'} · ${employee.bank_account ?? '-'}`
                  : '-'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Gaji Pokok</dt>
              <dd className="font-medium">
                {employee.base_salary !== undefined && employee.base_salary !== null ? formatCurrency(employee.base_salary) : '-'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-muted-foreground">Tunjangan Tetap</dt>
              <dd className="font-medium">
                {employee.allowances !== undefined && employee.allowances !== null ? formatCurrency(employee.allowances) : '-'}
              </dd>
            </div>
          </dl>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Riwayat Mutasi Divisi & Jabatan</CardTitle>
        </CardHeader>
        <CardContent>
          {mutations.isPending ? <p className="text-sm text-muted-foreground">Memuat riwayat mutasi...</p> : null}
          {mutations.isError ? <ErrorNotice error={mutations.error} onRetry={() => void mutations.refetch()} /> : null}
          {mutations.data?.length === 0 ? (
            <p className="text-sm text-muted-foreground">Belum ada riwayat mutasi.</p>
          ) : null}
          {(mutations.data?.length ?? 0) > 0 ? (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Tanggal Efektif</TableHead>
                  <TableHead>Divisi Asal</TableHead>
                  <TableHead>Divisi Tujuan</TableHead>
                  <TableHead>Jabatan Asal</TableHead>
                  <TableHead>Jabatan Tujuan</TableHead>
                  <TableHead>Alasan</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(mutations.data ?? []).map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>{formatDate(item.effective_date)}</TableCell>
                    <TableCell>{divisionName(item.from_division_id)}</TableCell>
                    <TableCell>{divisionName(item.to_division_id)}</TableCell>
                    <TableCell>{item.from_job_title ?? '-'}</TableCell>
                    <TableCell>{item.to_job_title ?? '-'}</TableCell>
                    <TableCell>{item.reason ?? '-'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          ) : null}
        </CardContent>
      </Card>
    </div>
  )
}
