import { QueryClientProvider, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { lazy, Suspense, useEffect, useRef } from 'react'
import { setUnauthenticatedHandler } from '@/api/client'
import { queryKeys, useMe } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Toaster } from '@/components/Toaster'
import { LoginPage } from '@/features/auth/LoginPage'
import { discardSessionData, endSession } from '@/features/shell/session'
import { useSessionStore } from '@/stores/session'

const Shell = lazy(() => import('@/features/shell/Shell').then((module) => ({ default: module.Shell })))

const loading = <p className="mt-24 text-center text-sm text-muted-foreground">Memuat...</p>

function useSessionExpiry() {
  const client = useQueryClient()
  useEffect(() => {
    setUnauthenticatedHandler(() => {
      const current = client.getQueryData<Profile | null>(queryKeys.me)
      if (current) {
        useSessionStore.getState().setExpired(true)
        endSession(client)
      }
    })
    return () => {
      setUnauthenticatedHandler(null)
    }
  }, [client])
}

function useDiscardOnUserChange(userId: string | null) {
  const client = useQueryClient()
  const previous = useRef<string | null>(null)
  useEffect(() => {
    if (previous.current !== null && previous.current !== userId) {
      discardSessionData(client)
    }
    previous.current = userId
  }, [client, userId])
}

function Root() {
  const me = useMe()
  useSessionExpiry()
  useDiscardOnUserChange(me.data?.id ?? null)
  if (me.data) {
    return (
      <Suspense fallback={loading}>
        <Shell me={me.data} />
      </Suspense>
    )
  }
  if (me.data === null) {
    return <LoginPage />
  }
  if (me.isError) {
    return (
      <div className="mx-auto mt-24 max-w-md">
        <ErrorNotice error={me.error} onRetry={() => void me.refetch()} />
      </div>
    )
  }
  return loading
}

export function App({ client }: { client: QueryClient }) {
  return (
    <QueryClientProvider client={client}>
      <Root />
      <Toaster />
    </QueryClientProvider>
  )
}
