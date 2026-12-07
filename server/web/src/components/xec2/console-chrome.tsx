import type { ReactNode } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { xec2ConsolePath, type XEC2ConsoleKind } from './open-console-window'

export type ConsoleLinkStatus = 'idle' | 'connecting' | 'ready' | 'error'

const STATUS_LABEL: Record<ConsoleLinkStatus, string> = {
  idle: 'idle',
  connecting: 'connecting',
  ready: 'ready',
  error: 'error',
}

function statusPillClass(status: ConsoleLinkStatus): string {
  switch (status) {
    case 'ready':
      return 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
    case 'connecting':
      return 'border-amber-500/40 bg-amber-500/15 text-amber-200'
    case 'error':
      return 'border-destructive/50 bg-destructive/15 text-destructive'
    default:
      return 'border-white/15 bg-white/5 text-muted-foreground'
  }
}

function statusDotClass(status: ConsoleLinkStatus): string {
  switch (status) {
    case 'ready':
      return 'bg-emerald-400'
    case 'connecting':
      return 'bg-amber-400 animate-pulse'
    case 'error':
      return 'bg-red-500'
    default:
      return 'bg-zinc-500'
  }
}

/** Flat chrome for serial / VNC popout pages (and inline panels). */
export function ConsoleChrome({
  kind,
  instanceId,
  instanceName,
  status,
  vncAvailable,
  onClose,
  trailing,
  className,
}: {
  kind: XEC2ConsoleKind
  instanceId: number
  instanceName: string
  status: ConsoleLinkStatus
  /** When true, show Serial|VNC segmented control. */
  vncAvailable?: boolean
  onClose: () => void
  trailing?: ReactNode
  className?: string
}) {
  const title = kind === 'vnc' ? 'VNC console' : 'Serial console'
  const showToggle = vncAvailable === true

  return (
    <header
      className={cn(
        'flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-white/10 bg-zinc-950/90 px-4 py-3',
        className,
      )}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-3">
        <div className="min-w-0">
          <p className="truncate font-display text-sm font-medium tracking-tight text-foreground">
            {title}
            <span className="text-muted-foreground"> · </span>
            <span className="font-mono text-xs text-muted-foreground">{instanceName}</span>
          </p>
        </div>
        <Badge
          variant="outline"
          className={cn(
            'gap-1.5 rounded-full px-2.5 py-0.5 font-mono text-[11px] uppercase tracking-wide',
            statusPillClass(status),
          )}
        >
          <span className={cn('size-1.5 rounded-full', statusDotClass(status))} aria-hidden />
          {STATUS_LABEL[status]}
        </Badge>
        {showToggle ? (
          <div
            className="inline-flex rounded-md border border-white/12 bg-black/40 p-0.5"
            role="group"
            aria-label="Console mode"
          >
            {(['console', 'vnc'] as const).map((mode) => {
              const active = kind === mode
              const label = mode === 'vnc' ? 'VNC' : 'Serial'
              return (
                <button
                  key={mode}
                  type="button"
                  className={cn(
                    'rounded px-2.5 py-1 font-display text-xs font-medium transition-colors',
                    active ? 'bg-white/12 text-foreground' : 'text-muted-foreground hover:text-foreground',
                  )}
                  aria-pressed={active}
                  disabled={active}
                  onClick={() => {
                    if (active) return
                    window.location.assign(xec2ConsolePath(mode, instanceId))
                  }}
                >
                  {label}
                </button>
              )
            })}
          </div>
        ) : null}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {trailing}
        <Button type="button" size="sm" variant="outline" className="border-white/20 bg-transparent" onClick={onClose}>
          Close
        </Button>
      </div>
    </header>
  )
}
