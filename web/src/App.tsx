import { QueryClientProvider, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import { setUnauthenticatedHandler } from '@/api/client'
import { queryKeys, useMe } from '@/api/queries'
import type { Profile } from '@/api/schemas'
import { ErrorNotice } from '@/components/ErrorNotice'
import { Toaster } from '@/components/Toaster'
import { LoginPage } from '@/features/auth/LoginPage'
import { Shell } from '@/features/shell/Shell'
import { discardSessionData, endSession } from '@/features/shell/session'
import { useSessionStore } from '@/stores/session'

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
    return <Shell me={me.data} />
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
  return <p className="mt-24 text-center text-sm text-muted-foreground">Memuat...</p>
}

export function App({ client }: { client: QueryClient }) {
  return (
    <QueryClientProvider client={client}>
      <Root />
      <Toaster />
    </QueryClientProvider>
  )
}
