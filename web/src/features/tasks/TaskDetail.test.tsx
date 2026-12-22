import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'
import { setTransportForTest, type ApiResponse } from '@/api/client'
import { createAppQueryClient, queryKeys } from '@/api/queries'
import type { TaskDetail as TaskDetailData } from '@/api/schemas'
import { useToastStore } from '@/stores/toast'
import { makeProfile } from '@/test/app'
import { ids } from '@/test/fixtures'
import { TaskDetail } from './TaskDetail'

const me = makeProfile('head')
const task: TaskDetailData = {
  id: ids.task,
  division_id: ids.division,
  created_by: ids.self,
  title: 'Rekap',
  description: null,
  priority: 'normal',
  due_at: null,
  created_at: '2026-12-14T04:00:00Z',
  assignees: [{ user_id: ids.other, name: 'Budi', status: 'assigned', updated_at: '2026-12-14T04:00:00Z' }],
  comments: [],
  history: [],
  files: [],
}

afterEach(() => {
  setTransportForTest(null)
  useToastStore.getState().clear()
})

it('kegagalan lampiran tugas milik sesi lama tidak tampil di sesi berikutnya', async () => {
  const answers: ((response: ApiResponse) => void)[] = []
  setTransportForTest((req) =>
    req.path === '/files'
      ? new Promise((resolve) => {
          answers.push(resolve)
        })
      : Promise.resolve({ status: 200, body: task }),
  )
  const client = createAppQueryClient()
  client.setQueryData(queryKeys.me, me)
  const view = render(
    <QueryClientProvider client={client}>
      <TaskDetail taskId={ids.task} me={me} nameOf={() => 'Budi'} />
    </QueryClientProvider>,
  )
  const button = await screen.findByRole('button', { name: 'Lampirkan file' })
  const input = view.container.querySelector<HTMLInputElement>('input[type="file"]')
  if (input === null) {
    throw new Error('input file tidak ditemukan')
  }
  await userEvent.upload(input, new File(['isi'], 'laporan.pdf'))
  expect(button.matches(':disabled')).toBe(true)
  client.setQueryData(queryKeys.me, makeProfile('staff', { id: ids.other }))
  answers[0]?.({ status: 500, body: null })
  await waitFor(() => {
    expect(button.matches(':disabled')).toBe(false)
  })
  expect(useToastStore.getState().toasts).toEqual([])
})
