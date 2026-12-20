import type { UpdateUserInput } from '@/api/endpoints'
import type { Role, User } from '@/api/schemas'

export interface UserFormValues {
  name: string
  role: Role
  divisionId: string | null
  isActive: boolean
}

export function placementError(role: Role, divisionId: string | null): string | null {
  if (role !== 'admin' && divisionId === null) {
    return 'HR, kepala divisi, dan staff wajib punya divisi.'
  }
  return null
}

export function buildUserPatch(original: User, values: UserFormValues): UpdateUserInput {
  const patch: UpdateUserInput = {}
  const name = values.name.trim()
  if (name !== original.name) {
    patch.name = name
  }
  if (values.role !== original.role) {
    patch.role = values.role
  }
  const divisionId = values.role === 'admin' ? null : values.divisionId
  if (divisionId !== original.division_id || (values.role === 'admin' && values.role !== original.role)) {
    patch.division_id = divisionId
  }
  if (values.isActive !== original.is_active) {
    patch.is_active = values.isActive
  }
  return patch
}
