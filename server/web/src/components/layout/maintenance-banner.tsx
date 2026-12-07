import { useMaintenance } from '@/hooks/use-maintenance'

/** Banner full-width during deploy windows (issue #58 / Fase 71.4). */
export function MaintenanceBanner() {
  const { active, message } = useMaintenance()
  if (!active) return null

  return (
    <div
      role="status"
      aria-live="polite"
      className="relative z-40 flex shrink-0 items-center justify-center gap-2 border-b border-amber-500/40 bg-amber-500/15 px-4 py-2 text-center font-display text-sm text-amber-100"
    >
      <span className="size-1.5 shrink-0 animate-pulse rounded-full bg-amber-400" aria-hidden />
      {message}
    </div>
  )
}
