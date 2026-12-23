import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

interface PageProps {
  title: string
  subtitle?: ReactNode
  actions?: ReactNode
  headerClassName?: string
  children: ReactNode
}

export function Page({ title, subtitle, actions, headerClassName, children }: PageProps) {
  return (
    <div className="h-full space-y-5 overflow-y-auto px-3 pt-2 pb-4 md:pt-4 md:pr-6 md:pb-6 md:pl-4">
      <div className={cn('flex flex-wrap items-center justify-between gap-3', headerClassName)}>
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          {subtitle}
        </div>
        {actions}
      </div>
      {children}
    </div>
  )
}
