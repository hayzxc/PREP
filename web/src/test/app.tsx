import { QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import type { ReactNode } from 'react'
import { ApiError, setTransportForTest, type ApiRequest } from '@/api/client'
import { createAppQueryClient } from '@/api/queries'
import type { Profile, Role, User } from '@/api/schemas'
import { ids } from './fixtures'

export const people: User[] = [
  { id: ids.self, name: 'Sari', role: 'staff', division_id: ids.division, is_active: true },
  { id: ids.other, name: 'Budi', role: 'head', division_id: ids.division, is_active: true },
  { id: ids.third, name: 'Citra', role: 'admin', division_id: null, is_active: true },
]

export function makeProfile(role: Role, overrides: Partial<Profile> = {}): Profile {
  return {
    id: ids.self,
    name: 'Sari',
    email: 'sari@kantor.test',
    role,
    division_id: role === 'admin' ? null : ids.division,
    ...overrides,
  }
}

export function renderWithApi(node: ReactNode, replies: Record<string, unknown>): ApiRequest[] {
  const requests: ApiRequest[] = []
  setTransportForTest((req) => {
    requests.push(req)
    const body = replies[`${req.method} ${req.path}`] ?? (req.path === '/users' ? { items: people } : { items: [], next_before: null })
    if (body instanceof ApiError) {
      return Promise.resolve({ status: body.status, body: { error: { code: body.code, message: body.message } } })
    }
    return Promise.resolve({ status: 200, body })
  })
  render(<QueryClientProvider client={createAppQueryClient()}>{node}</QueryClientProvider>)
  return requests
}
