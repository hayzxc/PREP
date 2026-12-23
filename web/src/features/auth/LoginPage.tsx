import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { login } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import { InlineError } from '@/components/ErrorNotice'
import { Logo } from '@/components/Logo'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useSessionStore } from '@/stores/session'

export function LoginPage() {
  const client = useQueryClient()
  const expired = useSessionStore((state) => state.expired)
  const setExpired = useSessionStore((state) => state.setExpired)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const mutation = useMutation({
    mutationFn: () => login(email, password),
    onSuccess: (profile) => {
      setExpired(false)
      client.setQueryData(queryKeys.me, profile)
    },
  })

  function submit(event: SubmitEvent) {
    event.preventDefault()
    mutation.mutate()
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-background p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <p className="mb-3 flex items-center gap-2 text-base font-semibold">
            <Logo />
            PRERP
          </p>
          <CardTitle>
            <h1>Masuk</h1>
          </CardTitle>
          <CardDescription>Gunakan akun kantor Anda.</CardDescription>
        </CardHeader>
        <CardContent>
          <form className="space-y-4" onSubmit={submit}>
            {expired ? (
              <p role="status" className="rounded-lg bg-muted p-2 text-sm">
                Sesi Anda berakhir. Silakan masuk kembali.
              </p>
            ) : null}
            <div className="space-y-1.5">
              <Label htmlFor="login-email">Email</Label>
              <Input
                id="login-email"
                type="email"
                autoComplete="username"
                required
                value={email}
                onChange={(event) => {
                  setEmail(event.target.value)
                }}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="login-password">Password</Label>
              <Input
                id="login-password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(event) => {
                  setPassword(event.target.value)
                }}
              />
            </div>
            <InlineError error={mutation.error} />
            <Button type="submit" className="w-full" disabled={mutation.isPending}>
              {mutation.isPending ? 'Memproses...' : 'Masuk'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </main>
  )
}
