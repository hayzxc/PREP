import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { renderWithApi } from '@/test/app'
import html from '../../../index.html?raw'
import { LoginPage } from './LoginPage'

afterEach(() => {
  setTransportForTest(null)
})

describe('UI-04: identitas PRERP', () => {
  it('halaman login menampilkan nama PRERP', () => {
    renderWithApi(<LoginPage />, {})
    expect(screen.getByText('PRERP')).toBeTruthy()
    expect(screen.getByRole('heading', { name: 'Masuk' })).toBeTruthy()
  })

  it('judul tab dan ikonnya PRERP', () => {
    expect(html).toContain('<title>PRERP</title>')
    expect(html).toContain('href="/favicon.svg"')
  })
})
