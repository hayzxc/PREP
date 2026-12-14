import { describe, expect, it } from 'vitest'
import type { User } from '@/api/schemas'
import { ids } from '@/test/fixtures'
import { buildUserPatch, placementError } from './userPatch'

const staff: User = { id: ids.other, name: 'Budi', role: 'staff', division_id: ids.division, is_active: true }

describe('buildUserPatch', () => {
  it('hanya mengirim field yang berubah', () => {
    expect(buildUserPatch(staff, { name: 'Budi', role: 'staff', divisionId: ids.division, isActive: false })).toEqual({ is_active: false })
  })

  it('mengubah peran menjadi admin wajib mengirim division_id null secara eksplisit', () => {
    const patch = buildUserPatch(staff, { name: 'Budi', role: 'admin', divisionId: ids.division, isActive: true })
    expect(patch).toEqual({ role: 'admin', division_id: null })
    expect('division_id' in patch).toBe(true)
  })

  it('pindah divisi mengirim division_id baru', () => {
    expect(buildUserPatch(staff, { name: 'Budi', role: 'staff', divisionId: ids.otherDivision, isActive: true })).toEqual({
      division_id: ids.otherDivision,
    })
  })

  it('tidak ada perubahan menghasilkan patch kosong', () => {
    expect(buildUserPatch(staff, { name: ' Budi ', role: 'staff', divisionId: ids.division, isActive: true })).toEqual({})
  })
})

describe('placementError', () => {
  it('kepala dan staff wajib punya divisi', () => {
    expect(placementError('staff', null)).not.toBeNull()
    expect(placementError('head', null)).not.toBeNull()
    expect(placementError('admin', null)).toBeNull()
  })
})
