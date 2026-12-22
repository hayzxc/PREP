import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { setTransportForTest, type ApiRequest } from '@/api/client'
import type { AuditEntry } from '@/api/schemas'
import { renderWithApi } from '@/test/app'
import { ids } from '@/test/fixtures'
import { AuditPanel } from './AuditPanel'

function makeEntry(id: number, overrides: Partial<AuditEntry>): AuditEntry {
  return {
    id,
    actor_id: ids.third,
    action: 'user.created',
    target_type: 'user',
    target_id: ids.other,
    detail: null,
    created_at: '2026-12-14T04:56:00Z',
    ...overrides,
  }
}

afterEach(() => {
  setTransportForTest(null)
})

describe('audit log', () => {
  it('menampilkan pelaku, aksi, dan detail, lalu memuat catatan yang lebih lama', async () => {
    renderWithApi(<AuditPanel />, {
      'GET /audit-logs': {
        items: [
          makeEntry(8, { action: 'user.role_changed', detail: { to: 'head' } }),
          makeEntry(7, { actor_id: null, action: 'auth.login_failed' }),
        ],
        next_before: 7,
      },
    })

    const changed = await screen.findByRole('row', { name: /user\.role_changed/ })
    expect(await within(changed).findByText('Citra')).not.toBeNull()
    expect(within(changed).getByText('{"to":"head"}')).not.toBeNull()
    expect(within(screen.getByRole('row', { name: /auth\.login_failed/ })).getByText('Sistem')).not.toBeNull()

    const older: ApiRequest[] = []
    setTransportForTest((req) => {
      older.push(req)
      return Promise.resolve({ status: 200, body: { items: [makeEntry(3, { action: 'division.created' })], next_before: null } })
    })
    await userEvent.click(screen.getByRole('button', { name: 'Muat lebih lama' }))

    expect(await screen.findByRole('row', { name: /division\.created/ })).not.toBeNull()
    expect(screen.getByRole('row', { name: /user\.role_changed/ })).not.toBeNull()
    expect(older.map((req) => req.query?.before)).toEqual(['7'])
    expect(screen.queryByRole('button', { name: 'Muat lebih lama' })).toBeNull()
  })
})
