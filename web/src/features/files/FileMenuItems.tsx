import { useQueryClient } from '@tanstack/react-query'
import { BanIcon, DownloadIcon, InfoIcon } from 'lucide-react'
import { describeError } from '@/api/errors'
import type { FileRef } from '@/api/schemas'
import { ContextMenuItem, ContextMenuLabel } from '@/components/ui/context-menu'
import { useChatStore } from '@/stores/chat'
import { useNavStore } from '@/stores/nav'
import { toastError, toastInfo } from '@/stores/toast'
import { confirmRevokeAll, downloadFile, revokeAllAccess } from './actions'

export function FileMenuItems({ file, own }: { file: FileRef; own: boolean }) {
  const client = useQueryClient()
  const revoked = useChatStore((state) => state.revokedFiles[file.id] === true)
  const openFile = useNavStore((state) => state.openFile)

  function revoke() {
    if (!confirmRevokeAll()) {
      return
    }
    revokeAllAccess(client, file.id)
      .then(() => {
        toastInfo(`Akses ke ${file.original_name} dicabut.`)
      })
      .catch((error: unknown) => {
        toastError(describeError(error))
      })
  }

  return (
    <>
      <ContextMenuLabel title={file.original_name}>{file.original_name}</ContextMenuLabel>
      <ContextMenuItem
        onSelect={() => {
          downloadFile(client, file.id)
        }}
      >
        <DownloadIcon />
        Unduh
      </ContextMenuItem>
      <ContextMenuItem
        onSelect={() => {
          openFile(file.id)
        }}
      >
        <InfoIcon />
        {own ? 'Status unduh dan akses' : 'Info file'}
      </ContextMenuItem>
      {own && !revoked ? (
        <ContextMenuItem variant="destructive" onSelect={revoke}>
          <BanIcon />
          Cabut semua akses
        </ContextMenuItem>
      ) : null}
    </>
  )
}
