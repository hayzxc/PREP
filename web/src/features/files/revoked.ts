import type { FileRef } from '@/api/schemas'
import { useChatStore } from '@/stores/chat'

export interface ListedFile extends FileRef {
  revoked_at?: string | null
}

export function useFileRevoked(file: ListedFile): boolean {
  const revokedHere = useChatStore((state) => state.revokedFiles[file.id] === true)
  return revokedHere || (file.revoked_at ?? null) !== null
}
