import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ids } from '@/test/fixtures'
import { StatusActions } from './StatusActions'
import type { TaskActor } from './transitions'

const task = { division_id: ids.division }
const staff: TaskActor = { id: ids.self, role: 'staff', divisionId: ids.division }
const head: TaskActor = { id: ids.third, role: 'head', divisionId: ids.division }

function buttonNames(): string[] {
  return screen.queryAllByRole('button').map((button) => button.textContent)
}

describe('tombol aksi status tugas', () => {
  it('staff dengan status assigned hanya melihat Mulai kerjakan', () => {
    render(<StatusActions actor={staff} task={task} assignee={{ user_id: ids.self, status: 'assigned' }} disabled={false} onAction={vi.fn()} />)
    expect(buttonNames()).toEqual(['Mulai kerjakan'])
  })

  it('staff dengan status review tidak melihat tombol apa pun', () => {
    render(<StatusActions actor={staff} task={task} assignee={{ user_id: ids.self, status: 'review' }} disabled={false} onAction={vi.fn()} />)
    expect(buttonNames()).toEqual([])
  })

  it('kepala melihat Tandai selesai, Minta revisi, dan Batalkan untuk status review', () => {
    render(<StatusActions actor={head} task={task} assignee={{ user_id: ids.other, status: 'review' }} disabled={false} onAction={vi.fn()} />)
    expect(buttonNames()).toEqual(['Tandai selesai', 'Minta revisi', 'Batalkan'])
  })

  it('kepala tidak melihat aksi untuk status final', () => {
    render(<StatusActions actor={head} task={task} assignee={{ user_id: ids.other, status: 'done' }} disabled={false} onAction={vi.fn()} />)
    expect(buttonNames()).toEqual([])
  })

  it('klik tombol meneruskan transisi yang dipilih', async () => {
    const onAction = vi.fn()
    render(<StatusActions actor={staff} task={task} assignee={{ user_id: ids.self, status: 'in_progress' }} disabled={false} onAction={onAction} />)
    await userEvent.click(screen.getByRole('button', { name: 'Serahkan untuk ditinjau' }))
    expect(onAction).toHaveBeenCalledWith(expect.objectContaining({ to: 'review', needsNote: false }))
  })
})
