import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef } from 'react'
import { removeAvatar, uploadAvatar } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { UserAvatar } from '@/components/UserAvatar'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { trackSession, type SessionCheck } from '@/features/shell/session'
import { roleLabels } from '@/lib/format'
import { toastInfo } from '@/stores/toast'
import { PhotoError, preparePhoto } from './photo'

export function PhotoCard({ me }: { me: Profile }) {
  const client = useQueryClient()
  const input = useRef<HTMLInputElement>(null)

  function saved(avatarId: string | null, message: string, sameSession: SessionCheck) {
    if (!sameSession()) {
      return
    }
    client.setQueryData<Profile | null>(queryKeys.me, (current) => (current ? { ...current, avatar_id: avatarId } : current))
    void client.invalidateQueries({ queryKey: queryKeys.users })
    toastInfo(message)
  }

  const upload = useMutation({
    mutationFn: async (file: File) => uploadAvatar(await preparePhoto(file)),
    onMutate: () => {
      remove.reset()
      return trackSession(client)
    },
    onSuccess: (result, _file, sameSession) => {
      saved(result.avatar_id, 'Foto profil diperbarui.', sameSession)
    },
  })
  const remove = useMutation({
    mutationFn: removeAvatar,
    onMutate: () => {
      upload.reset()
      return trackSession(client)
    },
    onSuccess: (_result, _input, sameSession) => {
      saved(null, 'Foto profil dihapus.', sameSession)
    },
  })
  const busy = upload.isPending || remove.isPending
  const hasPhoto = me.avatar_id !== null && me.avatar_id !== undefined

  return (
    <Card>
      <CardHeader>
        <CardTitle>Foto profil</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-wrap items-center gap-5">
        <UserAvatar userId={me.id} name={me.name} avatarId={me.avatar_id} className="size-24 text-2xl" />
        <div className="space-y-2">
          <div>
            <p className="text-base font-medium">{me.name}</p>
            <p className="text-muted-foreground">{roleLabels[me.role]}</p>
          </div>
          <input
            ref={input}
            type="file"
            accept="image/jpeg,image/png"
            className="hidden"
            aria-label="Pilih foto profil"
            onChange={(event) => {
              const file = event.target.files?.[0]
              if (file) {
                upload.mutate(file)
              }
              event.target.value = ''
            }}
          />
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              disabled={busy}
              onClick={() => {
                input.current?.click()
              }}
            >
              {upload.isPending ? 'Mengunggah...' : hasPhoto ? 'Ganti foto' : 'Pilih foto'}
            </Button>
            {hasPhoto ? (
              <Button
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => {
                  remove.mutate()
                }}
              >
                Hapus foto
              </Button>
            ) : null}
          </div>
          <p className="text-xs text-muted-foreground">JPG atau PNG. Foto dipotong persegi dan terlihat oleh semua pengguna.</p>
          {upload.error instanceof PhotoError ? (
            <p role="alert" className="text-sm text-destructive">
              {upload.error.message}
            </p>
          ) : (
            <InlineError error={upload.error ?? remove.error} />
          )}
        </div>
      </CardContent>
    </Card>
  )
}
