import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { Role } from '@/api/schemas'
import { MainNav } from './MainNav'
import { canOpen, navItemsFor, resolveView } from './nav'

function show(role: Role) {
  render(<MainNav items={navItemsFor(role)} counts={{}} current="chat" onSelect={vi.fn()} />)
}

describe('menu utama', () => {
  it('admin melihat menu Admin', () => {
    show('admin')
    expect(screen.getByRole('button', { name: 'Admin' })).toBeTruthy()
  })

  it('menu Admin tidak tampil untuk kepala divisi', () => {
    show('head')
    expect(screen.queryByRole('button', { name: 'Admin' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Tugas' })).toBeTruthy()
  })

  it('menu Admin tidak tampil untuk staff', () => {
    show('staff')
    expect(screen.queryByRole('button', { name: 'Admin' })).toBeNull()
  })

  it('non-admin tidak bisa membuka halaman admin meski state navigasi menunjuk ke sana', () => {
    expect(canOpen('staff', 'admin')).toBe(false)
    expect(canOpen('head', 'admin')).toBe(false)
    expect(canOpen('admin', 'admin')).toBe(true)
  })

  it('menu File tidak ada karena file dikelola di Chat', () => {
    for (const role of ['admin', 'hr', 'head', 'staff'] as const) {
      expect(navItemsFor(role).map((item) => item.label)).not.toContain('File')
    }
  })

  it('tiap peran mendapat menu sesuai pekerjaannya', () => {
    const labels = (role: 'admin' | 'hr' | 'head' | 'staff') => navItemsFor(role).map((item) => item.label)
    expect(labels('staff')).toEqual(['Chat', 'Beranda', 'Cuti & Izin', 'Tugas'])
    expect(labels('head')).toEqual(['Chat', 'Beranda', 'Cuti & Izin', 'Tugas', 'Persetujuan', 'HRIS'])
    expect(labels('hr')).toEqual(['Chat', 'Beranda', 'Cuti & Izin', 'HRIS'])
    expect(labels('admin')).toEqual(['Chat', 'Beranda', 'Tugas', 'Persetujuan', 'HRIS', 'Admin'])
  })

  it('notifikasi persetujuan membawa staff ke Cuti & Izin, halaman lain yang tertutup ke Beranda', () => {
    expect(resolveView('staff', 'approvals')).toBe('leave')
    expect(resolveView('head', 'approvals')).toBe('approvals')
    expect(resolveView('staff', 'hris')).toBe('home')
    expect(resolveView('admin', 'leave')).toBe('home')
  })

  it('Profil bisa dibuka semua peran lewat menu akun', () => {
    for (const role of ['admin', 'hr', 'head', 'staff'] as const) {
      expect(resolveView(role, 'profile')).toBe('profile')
    }
  })
})
