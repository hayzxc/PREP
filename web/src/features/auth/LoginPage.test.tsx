import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { renderWithApi } from '@/test/app'
import html from '../../../index.html?raw'
import { LoginPage } from './LoginPage'

afterEach(() => {
  setTransportForTest(null)
})

describe('UI-04: identitas PREP', () => {
  it('halaman login menampilkan nama PREP', () => {
    renderWithApi(<LoginPage />, {})
    expect(screen.getByText('PREP')).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Masuk' })).toBeTruthy()
  })

  it('judul tab dan ikonnya PREP', () => {
    expect(html).toContain('<title>PREP</title>')
    expect(html).toContain('href="/favicon.svg"')
  })
})
