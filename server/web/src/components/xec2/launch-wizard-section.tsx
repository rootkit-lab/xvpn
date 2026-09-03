import { ChevronDown, Info } from 'lucide-react'
import { cn } from '@/lib/utils'

export function LaunchWizardSection({
  id,
  title,
  infoTitle,
  open,
  onToggle,
  children,
}: {
  id: string
  title: string
  infoTitle?: string
  open: boolean
  onToggle: () => void
  children: React.ReactNode
}) {
  return (
    <section
      className="overflow-hidden rounded border border-border/80 bg-card shadow-sm"
      aria-labelledby={`${id}-heading`}
    >
      <button
        type="button"
        id={`${id}-heading`}
        aria-expanded={open}
        aria-controls={`${id}-panel`}
        onClick={onToggle}
        className="flex w-full items-center gap-2 border-b border-border/60 bg-muted/20 px-4 py-3 text-left transition-colors hover:bg-muted/30"
      >
        <ChevronDown
          className={cn('size-4 shrink-0 text-muted-foreground transition-transform', open && 'rotate-180')}
          aria-hidden
        />
        <span className="flex-1 text-sm font-semibold">{title}</span>
        {infoTitle ? (
          <span
            className="inline-flex items-center gap-1 text-xs text-primary"
            title={infoTitle}
            onClick={(e) => e.stopPropagation()}
          >
            <Info className="size-3.5" aria-hidden />
            Info
          </span>
        ) : null}
      </button>
      {open ? (
        <div id={`${id}-panel`} className="space-y-4 px-4 py-4">
          {children}
        </div>
      ) : null}
    </section>
  )
}
