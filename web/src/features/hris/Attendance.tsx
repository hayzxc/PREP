import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { clockIn, clockOut, type AttendanceScope } from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { useAttendanceList, useTodayAttendance } from '@/api/queries'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { attendanceStatusLabels, formatDate, formatTime } from '@/lib/format'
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
        <p>
          Masuk: <span className="font-medium">{clockedIn === null ? '-' : formatTime(clockedIn)}</span>, pulang:{' '}
          <span className="font-medium">{clockedOut === null ? '-' : formatTime(clockedOut)}</span>
        </p>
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

export function AttendanceTable({ scope }: { scope: AttendanceScope }) {
  const [month, setMonth] = useState(currentMonth)
  const attendance = useAttendanceList(scope, month)
  const rows = attendance.data ?? []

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
      {attendance.isSuccess && rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">Belum ada absensi di bulan ini.</p>
      ) : null}
      {rows.length > 0 ? (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Tanggal</TableHead>
              {scope === 'mine' ? null : <TableHead>Karyawan</TableHead>}
              <TableHead>Masuk</TableHead>
              <TableHead>Pulang</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Catatan</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((record) => (
              <TableRow key={record.id}>
                <TableCell>{formatDate(record.date)}</TableCell>
                {scope === 'mine' ? null : <TableCell className="font-medium">{record.user_name ?? '-'}</TableCell>}
                <TableCell>{record.clock_in_at === null ? '-' : formatTime(record.clock_in_at)}</TableCell>
                <TableCell>{record.clock_out_at === null ? '-' : formatTime(record.clock_out_at)}</TableCell>
                <TableCell>
                  <Badge variant="secondary">{attendanceStatusLabels[record.status]}</Badge>
                </TableCell>
                <TableCell className="whitespace-normal">{record.note ?? '-'}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : null}
    </div>
  )
}
