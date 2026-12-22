import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest } from '@/api/client'
import { useNavStore } from '@/stores/nav'
import { renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { NotificationBell } from './NotificationBell'

afterEach(() => {
  setTransportForTest(null)
  useNavStore.getState().reset()
})

async function openBell(payload: unknown) {
  const requests = renderWithApi(<NotificationBell />, {
    'GET /notifications': {
      items: [{ id: ids.task, type: 'file.received', payload, read_at: null, created_at: '2026-12-14T04:56:00Z' }],
      next_before: null,
    },
  })
  await userEvent.click(await screen.findByRole('button', { name: 'Notifikasi, 1 belum dibaca' }))
  return requests
}

describe('notifikasi file.received', () => {
  it('yang dicabut hanya ditandai dibaca dan tidak membuka dialog file', async () => {
    const requests = await openBell({ sender_id: ids.other, revoked: true })
    await userEvent.click(await screen.findByText('Budi mengirim file. File ini telah dicabut.'))
    await waitFor(() => {
      expect(requests.filter((req) => req.method === 'POST').map((req) => req.path)).toEqual(['/notifications/read'])
    })
    expect(useNavStore.getState().fileId).toBeNull()
  })

  it('yang masih aktif tetap membuka dialog file', async () => {
    await openBell({ file_id: ids.file, sender_id: ids.other, original_name: 'laporan.pdf' })
    await userEvent.click(await screen.findByText('Budi mengirim file laporan.pdf'))
    expect(useNavStore.getState().fileId).toBe(ids.file)
  })
})
