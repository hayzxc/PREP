import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useThemeStore } from './theme'

const bootScript = import.meta.glob('../../public/theme.js')['../../public/theme.js']

function schemeMeta(): HTMLMetaElement {
  const meta = document.createElement('meta')
  meta.name = 'color-scheme'
  meta.content = 'light dark'
  document.head.append(meta)
  return meta
}

let meta: HTMLMetaElement

beforeEach(() => {
  meta = schemeMeta()
})

afterEach(() => {
  useThemeStore.getState().setTheme('system')
  meta.remove()
  localStorage.clear()
  vi.resetModules()
})

describe('UI-03: mode tampilan', () => {
  it('bawaannya mengikuti sistem', () => {
    expect(useThemeStore.getState().theme).toBe('system')
    expect(meta.content).toBe('light dark')
  })

  it('pilihan diterapkan ke halaman dan diingat di perangkat', () => {
    useThemeStore.getState().setTheme('dark')
    expect(meta.content).toBe('dark')
    expect(localStorage.getItem('color-scheme')).toBe('dark')
  })

  it('kembali ke Sistem menghapus pilihan yang diingat', () => {
    useThemeStore.getState().setTheme('light')
    useThemeStore.getState().setTheme('system')
    expect(meta.content).toBe('light dark')
    expect(localStorage.getItem('color-scheme')).toBeNull()
  })

  it('pilihan dari tab lain langsung diikuti', () => {
    localStorage.setItem('color-scheme', 'dark')
    window.dispatchEvent(new StorageEvent('storage', { key: 'color-scheme', newValue: 'dark' }))
    expect(useThemeStore.getState().theme).toBe('dark')
    expect(meta.content).toBe('dark')
  })

  it('pilihan yang diingat diterapkan sebelum aplikasi dimuat', async () => {
    localStorage.setItem('color-scheme', 'dark')
    await bootScript?.()
    expect(meta.content).toBe('dark')
  })

  it('nilai tersimpan yang tidak dikenal diabaikan', async () => {
    localStorage.setItem('color-scheme', 'ungu')
    await bootScript?.()
    expect(meta.content).toBe('light dark')
  })
})
