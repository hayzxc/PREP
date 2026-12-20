import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { MainNav } from './MainNav'
import { canOpen, navItemsFor, resolveView } from './nav'

describe('menu utama', () => {
  it('admin melihat menu Admin', () => {
    render(<MainNav role="admin" current="chat" onSelect={vi.fn()} />)
    expect(screen.getByRole('button', { name: 'Admin' })).toBeTruthy()
  })

  it('menu Admin tidak tampil untuk kepala divisi', () => {
    render(<MainNav role="head" current="chat" onSelect={vi.fn()} />)
    expect(screen.queryByRole('button', { name: 'Admin' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Tugas' })).toBeTruthy()
  })

  it('menu Admin tidak tampil untuk staff', () => {
    render(<MainNav role="staff" current="chat" onSelect={vi.fn()} />)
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
    expect(labels('staff')).toEqual(['Beranda', 'Chat', 'Cuti & Izin', 'Tugas', 'Profil'])
    expect(labels('head')).toEqual(['Beranda', 'Chat', 'Cuti & Izin', 'Tugas', 'Persetujuan', 'HRIS', 'Profil'])
    expect(labels('hr')).toEqual(['Beranda', 'Chat', 'Cuti & Izin', 'HRIS', 'Profil'])
    expect(labels('admin')).toEqual(['Beranda', 'Chat', 'Tugas', 'Persetujuan', 'HRIS', 'Admin', 'Profil'])
  })

  it('notifikasi persetujuan membawa staff ke Cuti & Izin, halaman lain yang tertutup ke Beranda', () => {
    expect(resolveView('staff', 'approvals')).toBe('leave')
    expect(resolveView('head', 'approvals')).toBe('approvals')
    expect(resolveView('staff', 'hris')).toBe('home')
    expect(resolveView('admin', 'leave')).toBe('home')
  })
})
