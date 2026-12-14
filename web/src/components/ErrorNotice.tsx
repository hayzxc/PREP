import { describeError, isForbidden } from '@/api/errors'
import { Button } from '@/components/ui/button'

interface ErrorNoticeProps {
  error: unknown
  onRetry?: () => void
}

export function ErrorNotice({ error, onRetry }: ErrorNoticeProps) {
  const forbidden = isForbidden(error)
  return (
    <div role="alert" className="rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm">
      <p className="font-medium text-destructive">{forbidden ? 'Akses ditolak' : 'Gagal memuat data'}</p>
      <p className="mt-1 text-muted-foreground">{describeError(error)}</p>
      {onRetry ? (
        <Button className="mt-2" size="sm" variant="outline" onClick={onRetry}>
          Coba lagi
        </Button>
      ) : null}
    </div>
  )
}

export function InlineError({ error }: { error: unknown }) {
  if (error === null || error === undefined) {
    return null
  }
  return (
    <p role="alert" className="text-sm text-destructive">
      {describeError(error)}
    </p>
  )
}
