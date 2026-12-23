import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type SubmitEvent } from 'react'
import { login } from '@/api/endpoints'
import { queryKeys } from '@/api/queries'
import { InlineError } from '@/components/ErrorNotice'
import { Logo } from '@/components/Logo'
import { Button } from '@/components/ui/button'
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
    <main className="grid min-h-dvh grid-rows-[auto_1fr] bg-card md:grid-cols-[1.05fr_1fr] md:grid-rows-1">
      <section className="relative flex flex-col justify-between gap-5 overflow-hidden bg-art px-6 py-5 text-primary-foreground md:p-10">
        <svg
          viewBox="0 0 600 800"
          preserveAspectRatio="xMaxYMax slice"
          fill="none"
          aria-hidden
          className="absolute inset-0 size-full"
        >
          <path
            d="M190 1010V480a200 200 0 0 1 200-200h110a200 200 0 0 1 0 400H350v190z"
            className="fill-primary-foreground/10"
          />
          <path d="M385 480h120" strokeWidth="104" strokeLinecap="round" className="stroke-art/75" />
        </svg>
        <p className="relative flex items-center gap-2.5 text-lg font-semibold tracking-tight">
          <Logo onArt />
          PRERP
        </p>
        <p className="relative max-w-[22ch] text-xl font-semibold tracking-tight text-balance md:max-w-[14ch] md:text-4xl md:leading-tight">
          Chat, tugas, dan urusan karyawan di satu tempat
        </p>
      </section>
      <section className="flex justify-center px-6 py-8 md:items-center">
        <div className="w-full max-w-88 space-y-5">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">Masuk</h1>
            <p className="mt-1 text-sm text-muted-foreground">Gunakan akun kantor Anda.</p>
          </div>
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
          <Button type="submit" size="lg" className="w-full" disabled={mutation.isPending}>
            {mutation.isPending ? 'Memproses...' : 'Masuk'}
          </Button>
        </form>
        </div>
      </section>
    </main>
  )
}
