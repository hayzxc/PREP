import { describe, expect, it } from 'vitest'
import type { User } from '@/api/schemas'
import { makeProfile, people } from '@/test/app'
import { ids } from '@/test/fixtures'
import { leaveApproverCandidates } from './permissions'

describe('penyetuju cuti', () => {
  it('HRIS-10: hanya kepala divisi sendiri dan admin yang bisa dipilih', () => {
    const otherHead: User = { id: ids.task, name: 'Andi', role: 'head', division_id: ids.otherDivision, is_active: true }
    const names = leaveApproverCandidates([...people, otherHead], makeProfile('staff')).map((user) => user.name)
    expect(names).toEqual(['Budi', 'Citra'])
  })
})
