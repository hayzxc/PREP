import { describe, expect, it } from 'vitest'
import type { TaskStatus } from '@/api/schemas'
import { ids } from '@/test/fixtures'
import { availableActions, canAttachToTask, canEditTask, isOverdue, type TaskActor } from './transitions'

const statuses: TaskStatus[] = ['assigned', 'in_progress', 'review', 'done', 'cancelled']
const task = { division_id: ids.division }
const staff: TaskActor = { id: ids.self, role: 'staff', divisionId: ids.division }
const head: TaskActor = { id: ids.third, role: 'head', divisionId: ids.division }
const otherHead: TaskActor = { id: ids.third, role: 'head', divisionId: ids.otherDivision }
const admin: TaskActor = { id: ids.third, role: 'admin', divisionId: null }

function targets(actor: TaskActor, status: TaskStatus, assigneeId = ids.self) {
  return availableActions(actor, task, { user_id: assigneeId, status }).map((action) => action.to)
}

describe('aksi status mengikuti tabel transisi docs/08', () => {
  it('staff penerima: assigned ke in_progress, in_progress ke review, selain itu tidak ada', () => {
    expect(statuses.map((status) => targets(staff, status))).toEqual([['in_progress'], ['review'], [], [], []])
  })

  it('TASK-03: Staff tidak bisa menandai tugasnya done', () => {
    for (const status of statuses) {
      expect(targets(staff, status)).not.toContain('done')
      expect(targets(staff, status)).not.toContain('cancelled')
    }
  })

  it('staff tidak bisa mengubah status penerima lain', () => {
    for (const status of statuses) {
      expect(targets(staff, status, ids.other)).toEqual([])
    }
  })

  it('kepala divisi tugas: review ke done atau revisi, dan pembatalan dari status aktif', () => {
    expect(statuses.map((status) => targets(head, status, ids.other))).toEqual([
      ['cancelled'],
      ['cancelled'],
      ['done', 'in_progress', 'cancelled'],
      [],
      [],
    ])
  })

  it('TASK-02: revisi oleh kepala wajib catatan', () => {
    const revision = availableActions(head, task, { user_id: ids.other, status: 'review' }).find((action) => action.to === 'in_progress')
    expect(revision?.needsNote).toBe(true)
  })

  it('kepala tidak memulai atau menyerahkan pekerjaan staff', () => {
    expect(targets(head, 'assigned', ids.other)).not.toContain('in_progress')
    expect(targets(head, 'in_progress', ids.other)).not.toContain('review')
  })

  it('kepala divisi lain tidak mendapat aksi', () => {
    for (const status of statuses) {
      expect(targets(otherHead, status, ids.other)).toEqual([])
    }
  })

  it('TASK-06: Admin mengelola tugas semua divisi', () => {
    expect(targets(admin, 'review', ids.other)).toEqual(['done', 'in_progress', 'cancelled'])
    expect(targets(admin, 'assigned', ids.other)).toEqual(['cancelled'])
    expect(targets(admin, 'done', ids.other)).toEqual([])
  })
})

describe('terlambat', () => {
  const now = new Date('2026-12-14T10:00:00Z')

  it('terlambat bila tenggat lewat dan status belum final', () => {
    expect(isOverdue('2026-12-14T09:00:00Z', 'in_progress', now)).toBe(true)
  })

  it('tidak terlambat bila selesai, dibatalkan, belum lewat, atau tanpa tenggat', () => {
    expect(isOverdue('2026-12-14T09:00:00Z', 'done', now)).toBe(false)
    expect(isOverdue('2026-12-14T09:00:00Z', 'cancelled', now)).toBe(false)
    expect(isOverdue('2026-12-14T11:00:00Z', 'assigned', now)).toBe(false)
    expect(isOverdue(null, 'assigned', now)).toBe(false)
  })
})

describe('canAttachToTask', () => {
  const assignee = (status: TaskStatus) => ({ user_id: ids.self, status, updated_at: '2026-12-14T04:56:00Z' })

  it('kepala divisi tugas boleh melampirkan', () => {
    expect(canAttachToTask(head, { division_id: ids.division, assignees: [] })).toBe(true)
  })

  it('staff penerima boleh melampirkan selama belum done atau cancelled', () => {
    expect(canAttachToTask(staff, { division_id: ids.division, assignees: [assignee('in_progress')] })).toBe(true)
    expect(canAttachToTask(staff, { division_id: ids.division, assignees: [assignee('done')] })).toBe(false)
    expect(canAttachToTask(staff, { division_id: ids.division, assignees: [assignee('cancelled')] })).toBe(false)
  })

  it('admin boleh melampirkan, kepala divisi lain tidak', () => {
    expect(canAttachToTask(otherHead, { division_id: ids.division, assignees: [] })).toBe(false)
    expect(canAttachToTask(admin, { division_id: ids.division, assignees: [] })).toBe(true)
  })
})

describe('canEditTask', () => {
  const row = (status: TaskStatus) => ({ user_id: ids.other, status, updated_at: '2026-12-14T04:56:00Z' })

  it('kepala divisi boleh mengubah tugas yang masih punya penerima aktif', () => {
    expect(canEditTask(head, { division_id: ids.division, assignees: [row('done'), row('review')] })).toBe(true)
  })

  it('tombol ubah disembunyikan bila semua penerima sudah final', () => {
    expect(canEditTask(head, { division_id: ids.division, assignees: [row('done'), row('cancelled')] })).toBe(false)
  })

  it('admin bisa mengubah tugas, staff dan kepala divisi lain tidak', () => {
    const task = { division_id: ids.division, assignees: [row('assigned')] }
    expect(canEditTask(staff, task)).toBe(false)
    expect(canEditTask(admin, task)).toBe(true)
    expect(canEditTask(otherHead, task)).toBe(false)
  })
})
