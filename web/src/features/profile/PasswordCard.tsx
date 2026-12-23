import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRef, useState, type SubmitEvent } from 'react'
import { changePassword } from '@/api/endpoints'
import type { Profile } from '@/api/schemas'
import { InlineError } from '@/components/ErrorNotice'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { trackSession } from '@/features/shell/session'
import { toastInfo } from '@/stores/toast'

export function PasswordCard({ me }: { me: Profile }) {
  const client = useQueryClient()
  const repeatInput = useRef<HTMLInputElement>(null)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const [mismatch, setMismatch] = useState(false)
  const change = useMutation({
    mutationFn: () => changePassword(current, next),
    onMutate: () => trackSession(client),
    onSuccess: (_result, _input, sameSession) => {
      if (!sameSession()) {
        return
      }
      setCurrent('')
      setNext('')
      setRepeat('')
      toastInfo('Password diganti. Perangkat lain sudah dikeluarkan.')
    },
  })

  function edit(apply: (value: string) => void, value: string) {
    apply(value)
    setMismatch(false)
    if (change.isError) {
      change.reset()
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (next !== repeat) {
      setMismatch(true)
      repeatInput.current?.focus()
      return
    }
    change.mutate()
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Password</CardTitle>
      </CardHeader>
      <CardContent>
        <form className="max-w-sm space-y-4" onSubmit={submit}>
          <input type="text" name="username" autoComplete="username" value={me.email} readOnly hidden />
          <div className="space-y-1.5">
            <Label htmlFor="current-password">Password saat ini</Label>
            <Input
              id="current-password"
              name="current-password"
              type="password"
              autoComplete="current-password"
              required
              value={current}
              onChange={(event) => {
                edit(setCurrent, event.target.value)
              }}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="new-password">Password baru</Label>
            <Input
              id="new-password"
              name="new-password"
              type="password"
              autoComplete="new-password"
              aria-describedby="new-password-hint"
              required
              minLength={8}
              value={next}
              onChange={(event) => {
                edit(setNext, event.target.value)
              }}
            />
            <p id="new-password-hint" className="text-xs text-muted-foreground">
              8 sampai 128 karakter. Perangkat lain akan dikeluarkan setelah password diganti.
            </p>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="repeat-password">Ulangi password baru</Label>
            <Input
              ref={repeatInput}
              id="repeat-password"
              name="repeat-password"
              type="password"
              autoComplete="new-password"
              aria-invalid={mismatch}
              aria-describedby={mismatch ? 'repeat-password-error' : undefined}
              required
              value={repeat}
              onChange={(event) => {
                edit(setRepeat, event.target.value)
              }}
            />
            {mismatch ? (
              <p id="repeat-password-error" role="alert" className="text-sm text-destructive">
                Ulangan password baru tidak sama.
              </p>
            ) : null}
          </div>
          <InlineError error={change.error} />
          <Button type="submit" disabled={change.isPending}>
            {change.isPending ? 'Menyimpan...' : 'Ganti password'}
          </Button>
        </form>
      </CardContent>
    </Card>
  )
}
