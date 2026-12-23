import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'
import { useThemeStore } from '@/stores/theme'
import { ThemeSwitch } from './ThemeSwitch'

afterEach(() => {
  useThemeStore.getState().setTheme('system')
})

it('UI-03: pengguna memilih Sistem, Terang, atau Gelap', async () => {
  render(<ThemeSwitch />)
  expect(screen.getAllByRole('radio').map((radio) => radio.getAttribute('aria-label') ?? radio.textContent)).toEqual([
    'Sistem',
    'Terang',
    'Gelap',
  ])
  expect(screen.getByRole('radio', { name: 'Sistem' }).getAttribute('aria-checked')).toBe('true')
  await userEvent.click(screen.getByRole('radio', { name: 'Gelap' }))
  expect(screen.getByRole('radio', { name: 'Gelap' }).getAttribute('aria-checked')).toBe('true')
  expect(useThemeStore.getState().theme).toBe('dark')
})
