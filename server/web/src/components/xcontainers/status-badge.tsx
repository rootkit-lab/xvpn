import { cn } from '@/lib/utils'
import { statusDotClass } from './helpers'

const LABELS: Record<string, string> = {
  running: 'Running',
  starting: 'Starting',
  stopped: 'Stopped',
  error: 'Error',
}

export function XContainerStatusBadge({
  status,
  className,
}: {
  status: string
  className?: string
}) {
  return (
    <span className={cn('inline-flex items-center gap-1.5 text-sm capitalize', className)}>
      <span className={cn('size-2.5 shrink-0 rounded-full', statusDotClass(status))} aria-hidden />
      {LABELS[status] ?? status}
    </span>
  )
}
