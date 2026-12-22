import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { makeProfile, renderWithApi } from '@/test/app'
import { SilentResizeObserver } from '@/test/resizeObserver'
import { ChatPage } from './ChatPage'

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', SilentResizeObserver)
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
})

it('FILE-07: tombol di halaman Chat membuka dialog kirim file ke beberapa orang', async () => {
  renderWithApi(<ChatPage me={makeProfile('staff')} />, {})
  expect(screen.queryByRole('dialog')).toBeNull()
  await userEvent.click(screen.getByRole('button', { name: 'Kirim file ke beberapa orang' }))
  expect(screen.getByRole('dialog', { name: 'Kirim file ke beberapa orang' })).toBeTruthy()
  expect(await screen.findByRole('checkbox', { name: /Budi/ })).toBeTruthy()
})
