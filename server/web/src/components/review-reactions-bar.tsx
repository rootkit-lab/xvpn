import { useEffect, useRef, useState } from 'react'
import { SmilePlus } from 'lucide-react'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'

export const MR_REVIEW_EMOJIS = ['👍', '👎', '😄', '🎉', '😕', '❤️', '🚀', '👀'] as const

export type MRReviewReaction = {
  emoji: string
  count: number
  me?: boolean
}

export function ReviewReactionsBar({
  reactions,
  disabled,
  onToggle,
}: {
  reactions?: MRReviewReaction[]
  disabled?: boolean
  onToggle: (emoji: string) => void
}) {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    function onDoc(e: MouseEvent) {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDoc)
    return () => document.removeEventListener('mousedown', onDoc)
  }, [open])

  return (
    <div ref={rootRef} className="relative flex flex-wrap items-center gap-1.5">
      {(reactions ?? []).map((r) => (
        <button
          key={r.emoji}
          type="button"
          disabled={disabled}
          title={r.me ? 'Remove your reaction' : 'Add reaction'}
          className={cn(
            'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs transition-colors',
            r.me
              ? 'border-primary/50 bg-primary/15 text-foreground'
              : 'border-border/60 bg-muted/20 text-muted-foreground hover:border-border hover:text-foreground',
          )}
          onClick={() => onToggle(r.emoji)}
        >
          <span aria-hidden>{r.emoji}</span>
          <span>{r.count}</span>
        </button>
      ))}
      <div className="relative">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          disabled={disabled}
          className="h-7 w-7 rounded-full p-0 text-muted-foreground hover:text-foreground"
          title="Add reaction"
          onClick={() => setOpen((v) => !v)}
        >
          <SmilePlus className="size-3.5" />
        </Button>
        {open ? (
          <div className="absolute bottom-full left-0 z-20 mb-1 flex gap-0.5 rounded-xl border border-border/70 bg-popover p-1.5 shadow-lg">
            {MR_REVIEW_EMOJIS.map((e) => (
              <button
                key={e}
                type="button"
                className="rounded-md px-1.5 py-1 text-base hover:bg-muted/60"
                onClick={() => {
                  onToggle(e)
                  setOpen(false)
                }}
              >
                {e}
              </button>
            ))}
          </div>
        ) : null}
      </div>
    </div>
  )
}
