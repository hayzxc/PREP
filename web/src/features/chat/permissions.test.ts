import { describe, expect, it } from 'vitest'
import type { Conversation, User } from '@/api/schemas'
import { ids } from '@/test/fixtures'
import { buildChannelInput, canManageMembers, channelTypesFor, eligibleMembers } from './permissions'

const admin = { role: 'admin' as const, division_id: null }
const head = { role: 'head' as const, division_id: ids.division }
const staff = { role: 'staff' as const, division_id: ids.division }

function channel(overrides: Partial<Conversation>): Conversation {
  return {
    id: ids.conversation,
    type: 'division',
    name: 'Proyek',
    division_id: ids.division,
    is_default: false,
    member_ids: [],
    last_read_message_id: null,
    last_message_id: null,
    unread_count: 0,
    created_at: '2026-12-14T04:56:00Z',
    ...overrides,
  }
}

describe('pembuatan channel sesuai peran', () => {
  it('admin boleh membuat channel divisi dan antar divisi; staff tidak boleh', () => {
    expect(channelTypesFor('admin')).toEqual(['division', 'cross'])
    expect(channelTypesFor('head')).toEqual(['division', 'cross'])
    expect(channelTypesFor('staff')).toEqual([])
  })

  it('admin wajib memilih divisi untuk channel divisi', () => {
    expect(buildChannelInput(admin, 'division', 'Proyek', [], null)).toBe('Pilih divisi untuk channel divisi.')
    expect(buildChannelInput(admin, 'division', 'Proyek', [ids.other], ids.division)).toEqual({
      type: 'division',
      name: 'Proyek',
      member_ids: [ids.other],
      division_id: ids.division,
    })
  })

  it('kepala tidak mengirim division_id karena memakai divisinya sendiri', () => {
    expect(buildChannelInput(head, 'division', ' Proyek ', [], ids.otherDivision)).toEqual({
      type: 'division',
      name: 'Proyek',
      member_ids: [],
    })
  })

  it('channel antar divisi tidak memakai division_id', () => {
    expect(buildChannelInput(admin, 'cross', 'Umum', [], ids.division)).toEqual({ type: 'cross', name: 'Umum', member_ids: [] })
  })

  it('nama kosong ditolak', () => {
    expect(buildChannelInput(head, 'cross', '  ', [], null)).toBe('Nama channel wajib diisi.')
  })
})

describe('calon anggota channel divisi', () => {
  const users: User[] = [
    { id: ids.self, name: 'A', role: 'staff', division_id: ids.division, is_active: true },
    { id: ids.other, name: 'B', role: 'staff', division_id: ids.otherDivision, is_active: true },
    { id: ids.third, name: 'C', role: 'admin', division_id: null, is_active: true },
    { id: ids.task, name: 'D', role: 'staff', division_id: ids.division, is_active: false },
  ]

  it('hanya user aktif divisi itu dan admin', () => {
    expect(eligibleMembers(users, 'division', ids.division).map((user) => user.name)).toEqual(['A', 'C'])
  })

  it('channel antar divisi menerima semua user aktif', () => {
    expect(eligibleMembers(users, 'cross', null).map((user) => user.name)).toEqual(['A', 'B', 'C'])
  })
})

describe('kelola anggota channel', () => {
  it('admin boleh mengelola channel non-default tanpa menjadi anggota', () => {
    expect(canManageMembers(admin, channel({ type: 'cross', division_id: null }))).toBe(true)
    expect(canManageMembers(admin, channel({}))).toBe(true)
  })

  it('channel divisi otomatis dan DM tidak bisa dikelola', () => {
    expect(canManageMembers(admin, channel({ is_default: true }))).toBe(false)
    expect(canManageMembers(admin, channel({ type: 'dm', division_id: null }))).toBe(false)
  })

  it('kepala hanya mengelola channel divisinya', () => {
    expect(canManageMembers(head, channel({}))).toBe(true)
    expect(canManageMembers(head, channel({ division_id: ids.otherDivision }))).toBe(false)
    expect(canManageMembers(head, channel({ type: 'cross', division_id: null }))).toBe(false)
  })

  it('staff tidak mengelola anggota', () => {
    expect(canManageMembers(staff, channel({}))).toBe(false)
  })
})
