import type { QueryClient } from '@tanstack/react-query'
import { revokeFile } from '@/api/endpoints'
import { describeError } from '@/api/errors'
import { queryKeys } from '@/api/queries'
import { useChatStore } from '@/stores/chat'
import { toastError } from '@/stores/toast'
import { startDownload } from './download'

export function downloadFile(client: QueryClient, fileId: string): void {
  startDownload(fileId)
    .then(() => client.invalidateQueries({ queryKey: queryKeys.file(fileId) }))
    .catch((error: unknown) => {
      toastError(describeError(error))
    })
}

export function confirmRevokeAll(): boolean {
  return window.confirm('Cabut akses semua penerima file ini?')
}

export async function revokeAllAccess(client: QueryClient, fileId: string): Promise<void> {
  await revokeFile(fileId)
  useChatStore.getState().markFileRevoked(fileId)
  await client.invalidateQueries({ queryKey: queryKeys.file(fileId) })
}
