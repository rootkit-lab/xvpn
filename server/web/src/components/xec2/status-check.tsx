import type { XEC2InstanceStatus } from '@/lib/api'
import { cn } from '@/lib/utils'
import {
  statusCheckLabel,
  statusCheckTextClass,
  statusCheckTone,
} from './helpers'

export function StatusCheckLabel({
  status,
  message,
  className,
}: {
  status: XEC2InstanceStatus
  message?: string
  className?: string
}) {
  const tone = statusCheckTone(status)
  const label =
    status === 'error' && message?.trim() ? message.trim() : statusCheckLabel(status)
  return (
    <span
      className={cn('text-xs font-medium', statusCheckTextClass(tone), className)}
      title={message?.trim() || label}
    >
      {label}
    </span>
  )
}
