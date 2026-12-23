import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { clockIn, clockOut, type AttendanceScope } from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { useAttendanceList, useTodayAttendance } from '@/api/queries'
import type { AttendanceRecord } from '@/api/schemas'
import { DataTable, type Column } from '@/components/DataTable'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Facts } from '@/components/Facts'
import { PersonCell } from '@/components/PersonCell'
import { AttendanceStatusBadge } from '@/components/StatusBadges'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { formatDate, formatTime } from '@/lib/format'
import { toastError, toastInfo } from '@/stores/toast'

export function TodayAttendanceCard() {
  const client = useQueryClient()
  const today = useTodayAttendance()
  const [note, setNote] = useState('')
  const record = today.data?.record ?? null
  const clockedIn = record?.clock_in_at ?? null
  const clockedOut = record?.clock_out_at ?? null
  const submit = useMutation({
    mutationFn: (action: 'in' | 'out') => (action === 'in' ? clockIn(note) : clockOut(note)),
    onSuccess: (_, action) => {
      toastInfo(action === 'in' ? 'Absen masuk dicatat.' : 'Absen pulang dicatat.')
      setNote('')
      void client.invalidateQueries({ queryKey: ['hris', 'attendance'] })
    },
    onError: (error) => {
      toastError(describeError(error))
      void client.invalidateQueries({ queryKey: ['hris', 'attendance'] })
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>Absensi hari ini{today.data ? `, ${formatDate(today.data.date)}` : ''}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        {today.isError ? <ErrorNotice error={today.error} onRetry={() => void today.refetch()} /> : null}
        <Facts
          items={[
            ['Masuk', clockedIn === null ? '-' : formatTime(clockedIn)],
            ['Pulang', clockedOut === null ? '-' : formatTime(clockedOut)],
          ]}
        />
        {today.data && clockedOut === null ? (
          <div className="flex flex-wrap items-center gap-2">
            <Input
              aria-label="Catatan absensi"
              placeholder="Catatan (opsional)"
              maxLength={500}
              className="max-w-xs"
              value={note}
              onChange={(event) => {
                setNote(event.target.value)
              }}
            />
            <Button
              disabled={submit.isPending}
              onClick={() => {
                submit.mutate(clockedIn === null ? 'in' : 'out')
              }}
            >
              {clockedIn === null ? 'Absen masuk' : 'Absen pulang'}
            </Button>
          </div>
        ) : null}
      </CardContent>
    </Card>
  )
}

function currentMonth(): string {
  const now = new Date()
  return `${String(now.getFullYear())}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

const employee: Column<AttendanceRecord> = {
  header: 'Karyawan',
  cell: (record) => <PersonCell userId={record.user_id} name={record.user_name ?? '-'} />,
  kind: 'lead',
}

const columns: Column<AttendanceRecord>[] = [
  { header: 'Masuk', cell: (record) => (record.clock_in_at === null ? '-' : formatTime(record.clock_in_at)) },
  { header: 'Pulang', cell: (record) => (record.clock_out_at === null ? '-' : formatTime(record.clock_out_at)) },
  { header: 'Status', cell: (record) => <AttendanceStatusBadge status={record.status} /> },
  { header: 'Catatan', cell: (record) => record.note ?? '-', kind: 'long' },
]

export function AttendanceTable({ scope }: { scope: AttendanceScope }) {
  const [month, setMonth] = useState(currentMonth)
  const attendance = useAttendanceList(scope, month)
  const date: Column<AttendanceRecord> = {
    header: 'Tanggal',
    cell: (record) => formatDate(record.date),
    kind: scope === 'mine' ? 'lead' : undefined,
  }

  return (
    <div className="space-y-3">
      <div className="flex items-center gap-2">
        <Label htmlFor={`attendance-month-${scope}`}>Bulan</Label>
        <Input
          id={`attendance-month-${scope}`}
          type="month"
          className="w-44"
          value={month}
          onChange={(event) => {
            if (event.target.value !== '') {
              setMonth(event.target.value)
            }
          }}
        />
      </div>
      {attendance.isPending ? <p className="text-sm text-muted-foreground">Memuat absensi...</p> : null}
      {attendance.isError ? <ErrorNotice error={attendance.error} onRetry={() => void attendance.refetch()} /> : null}
      {attendance.isSuccess ? (
        <DataTable
          label="Absensi"
          columns={scope === 'mine' ? [date, ...columns] : [employee, date, ...columns]}
          rows={attendance.data}
          rowKey={(record) => record.id}
          empty="Belum ada absensi di bulan ini."
        />
      ) : null}
    </div>
  )
}
