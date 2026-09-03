import { Link } from 'react-router-dom'
import { Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import type { LaunchSummaryLine } from './launch-types'

const LAUNCH_BTN =
  'bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black disabled:opacity-60'

export function LaunchContainerSummaryPanel({
  lines,
  submitting,
  canLaunch,
  onLaunch,
  className,
}: {
  lines: LaunchSummaryLine[]
  submitting?: boolean
  canLaunch: boolean
  onLaunch: () => void
  className?: string
}) {
  const disabled = submitting || !canLaunch

  return (
    <aside
      className={cn(
        'sticky top-4 rounded border border-border/80 bg-card p-4 shadow-sm',
        className,
      )}
      aria-label="Launch summary"
    >
      <h3 className="text-sm font-semibold">Summary</h3>
      <div className="mt-3 space-y-3 text-xs">
        {lines.map((line) => (
          <div key={line.label}>
            <p className="text-muted-foreground">{line.label}</p>
            <p className={cn('mt-0.5 break-words font-medium', line.muted && 'text-muted-foreground')}>
              {line.value || '—'}
            </p>
          </div>
        ))}
      </div>

      <div className="mt-4 rounded border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200/90">
        Quota: até 3 containers por conta (50 para super_admin). Sem porta nova no ufw.
      </div>

      <div className="mt-4 flex flex-col gap-2 sm:flex-row lg:flex-col">
        <Button type="button" variant="outline" className="w-full" asChild disabled={submitting}>
          <Link to="/xcontainers">Cancel</Link>
        </Button>
        <Button
          type="button"
          className={cn('w-full', LAUNCH_BTN)}
          disabled={disabled}
          onClick={onLaunch}
        >
          {submitting ? (
            <>
              <Loader2 className="mr-2 size-4 animate-spin" aria-hidden />
              Launching…
            </>
          ) : (
            'Launch container'
          )}
        </Button>
      </div>
    </aside>
  )
}
