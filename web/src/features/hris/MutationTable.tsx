import type { EmployeeMutation } from '@/api/schemas'
import { DataTable } from '@/components/DataTable'
import { formatDate } from '@/lib/format'

interface MutationTableProps {
  mutations: EmployeeMutation[]
  divisionName: (id: string | null) => string
}

export function MutationTable({ mutations, divisionName }: MutationTableProps) {
  return (
    <DataTable
      label="Riwayat mutasi"
      columns={[
        { header: 'Tanggal Efektif', cell: (item) => formatDate(item.effective_date), kind: 'lead' },
        { header: 'Divisi Asal', cell: (item) => divisionName(item.from_division_id) },
        { header: 'Divisi Tujuan', cell: (item) => divisionName(item.to_division_id) },
        { header: 'Jabatan Asal', cell: (item) => item.from_job_title ?? '-' },
        { header: 'Jabatan Tujuan', cell: (item) => item.to_job_title ?? '-' },
        { header: 'Alasan', cell: (item) => item.reason ?? '-', kind: 'long' },
      ]}
      rows={mutations}
      rowKey={(item) => item.id}
      empty="Belum ada riwayat mutasi."
    />
  )
}
