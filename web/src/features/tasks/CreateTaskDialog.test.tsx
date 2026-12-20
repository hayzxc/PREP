import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setTransportForTest } from '@/api/client'
import type { User } from '@/api/schemas'
import { renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { CreateTaskDialog } from './TaskDialogs'

const staff: User[] = [
  { id: ids.self, name: 'Sari', role: 'staff', division_id: ids.division, is_active: true },
  { id: ids.other, name: 'Budi', role: 'staff', division_id: ids.otherDivision, is_active: true },
]
const divisions = {
  items: [
    { id: ids.division, name: 'Keuangan', is_active: true },
    { id: ids.otherDivision, name: 'Gudang', is_active: true },
  ],
}

class StubResizeObserver {
  observe = vi.fn()
  unobserve = vi.fn()
  disconnect = vi.fn()
}

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', StubResizeObserver)
})

afterEach(() => {
  setTransportForTest(null)
  vi.unstubAllGlobals()
})

describe('dialog buat tugas', () => {
  it('admin memilih divisi dulu dan hanya melihat staff divisi itu', async () => {
    const requests = renderWithApi(<CreateTaskDialog staff={staff} anyDivision onClose={vi.fn()} onCreated={vi.fn()} />, {
      'GET /divisions': divisions,
    })
    expect(screen.queryByText('Sari')).toBeNull()
    await screen.findByRole('option', { name: 'Gudang' })
    await userEvent.selectOptions(screen.getByLabelText('Divisi'), 'Gudang')
    expect(screen.queryByText('Sari')).toBeNull()
    await userEvent.click(screen.getByText('Budi'))
    fireEvent.change(screen.getByLabelText('Judul'), { target: { value: 'Stok opname' } })
    await userEvent.click(screen.getByRole('button', { name: 'Buat' }))
    await waitFor(() => {
      expect(requests.find((req) => req.method === 'POST')?.json).toMatchObject({ title: 'Stok opname', assignee_ids: [ids.other] })
    })
  })

  it('kepala divisi langsung memilih staff tanpa memilih divisi', () => {
    renderWithApi(<CreateTaskDialog staff={staff} anyDivision={false} onClose={vi.fn()} onCreated={vi.fn()} />, {})
    expect(screen.queryByLabelText('Divisi')).toBeNull()
    expect(screen.getByText('Sari')).toBeTruthy()
  })
})
