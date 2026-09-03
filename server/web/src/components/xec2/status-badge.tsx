import type { XEC2InstanceStatus } from '@/lib/api'
import { cn } from '@/lib/utils'
import { statusDotClass } from './helpers'

const LABELS: Record<XEC2InstanceStatus, string> = {
  pending: 'Pending',
  running: 'Running',
  stopping: 'Stopping',
  stopped: 'Stopped',
  terminating: 'Terminating',
  terminated: 'Terminated',
  error: 'Error',
}

export function XEC2StatusBadge({
  status,
  message,
  className,
}: {
  status: XEC2InstanceStatus
  message?: string
  className?: string
}) {
  const title = message?.trim() || undefined
  return (
    <span
      className={cn('inline-flex items-center gap-1.5 text-sm capitalize', className)}
      title={title}
    >
      <span className={cn('size-2.5 shrink-0 rounded-full', statusDotClass(status))} aria-hidden />
      {LABELS[status] ?? status}
    </span>
  )
}
