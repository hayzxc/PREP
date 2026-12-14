import { XIcon } from 'lucide-react'
import { useToastStore } from '@/stores/toast'

export function Toaster() {
  const toasts = useToastStore((state) => state.toasts)
  const dismiss = useToastStore((state) => state.dismiss)
  return (
    <div className="pointer-events-none fixed right-4 bottom-4 z-[60] flex w-80 flex-col gap-2" aria-live="polite">
      {toasts.map((toast) => (
        <div
          key={toast.id}
          role={toast.tone === 'error' ? 'alert' : 'status'}
          className={
            toast.tone === 'error'
              ? 'pointer-events-auto flex items-start gap-2 rounded-lg border border-destructive/30 bg-background p-3 text-sm text-destructive shadow-md'
              : 'pointer-events-auto flex items-start gap-2 rounded-lg border bg-background p-3 text-sm shadow-md'
          }
        >
          <span className="flex-1">{toast.text}</span>
          <button
            type="button"
            aria-label="Tutup"
            className="text-muted-foreground hover:text-foreground"
            onClick={() => {
              dismiss(toast.id)
            }}
          >
            <XIcon className="size-4" />
          </button>
        </div>
      ))}
    </div>
  )
}
