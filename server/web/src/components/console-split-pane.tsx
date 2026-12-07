import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { cn } from '@/lib/utils'

export const CONSOLE_SPLIT_DEFAULT_PCT = 55
export const CONSOLE_SPLIT_MIN_PCT = 20
export const CONSOLE_SPLIT_MAX_PCT = 80

/** Clamp list-pane percentage for horizontal console splits. */
export function clampConsoleSplitPct(
  pct: number,
  min = CONSOLE_SPLIT_MIN_PCT,
  max = CONSOLE_SPLIT_MAX_PCT,
): number {
  if (!Number.isFinite(pct)) return CONSOLE_SPLIT_DEFAULT_PCT
  return Math.min(max, Math.max(min, Math.round(pct * 10) / 10))
}

export function readConsoleSplitPct(storageKey: string, fallback = CONSOLE_SPLIT_DEFAULT_PCT): number {
  if (typeof window === 'undefined') return fallback
  try {
    const raw = window.localStorage.getItem(storageKey)
    if (raw == null) return fallback
    return clampConsoleSplitPct(Number.parseFloat(raw), CONSOLE_SPLIT_MIN_PCT, CONSOLE_SPLIT_MAX_PCT)
  } catch {
    return fallback
  }
}

export function writeConsoleSplitPct(storageKey: string, pct: number): void {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(storageKey, String(clampConsoleSplitPct(pct)))
  } catch {
    /* private mode / quota */
  }
}

export type ConsoleSplitPaneProps = {
  /** localStorage key for list-pane % */
  storageKey: string
  list: ReactNode
  details: ReactNode
  /** Initial list height % when nothing stored (default 55). */
  defaultListPct?: number
  className?: string
}

/**
 * AWS EC2-style horizontal split: list on top, details below, drag divider.
 * Parent must supply a bounded height (flex-1 min-h-0 / h-full).
 */
export function ConsoleSplitPane({
  storageKey,
  list,
  details,
  defaultListPct = CONSOLE_SPLIT_DEFAULT_PCT,
  className,
}: ConsoleSplitPaneProps) {
  const baseId = useId()
  const rootRef = useRef<HTMLDivElement>(null)
  const dragging = useRef(false)
  const [listPct, setListPct] = useState(() => readConsoleSplitPct(storageKey, defaultListPct))

  useEffect(() => {
    setListPct(readConsoleSplitPct(storageKey, defaultListPct))
  }, [storageKey, defaultListPct])

  const applyClientY = useCallback(
    (clientY: number) => {
      const el = rootRef.current
      if (!el) return
      const rect = el.getBoundingClientRect()
      if (rect.height <= 0) return
      const next = clampConsoleSplitPct(((clientY - rect.top) / rect.height) * 100)
      setListPct(next)
      writeConsoleSplitPct(storageKey, next)
    },
    [storageKey],
  )

  useEffect(() => {
    const onMove = (e: PointerEvent) => {
      if (!dragging.current) return
      e.preventDefault()
      applyClientY(e.clientY)
    }
    const onUp = () => {
      if (!dragging.current) return
      dragging.current = false
      document.body.style.cursor = ''
      document.body.style.userSelect = ''
    }
    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onUp)
    return () => {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onUp)
    }
  }, [applyClientY])

  function onDividerPointerDown(e: React.PointerEvent<HTMLDivElement>) {
    e.preventDefault()
    dragging.current = true
    document.body.style.cursor = 'row-resize'
    document.body.style.userSelect = 'none'
    applyClientY(e.clientY)
  }

  function onDividerKeyDown(e: React.KeyboardEvent<HTMLDivElement>) {
    const step = e.shiftKey ? 5 : 2
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      const next = clampConsoleSplitPct(listPct - step)
      setListPct(next)
      writeConsoleSplitPct(storageKey, next)
    } else if (e.key === 'ArrowDown') {
      e.preventDefault()
      const next = clampConsoleSplitPct(listPct + step)
      setListPct(next)
      writeConsoleSplitPct(storageKey, next)
    } else if (e.key === 'Home') {
      e.preventDefault()
      setListPct(CONSOLE_SPLIT_MIN_PCT)
      writeConsoleSplitPct(storageKey, CONSOLE_SPLIT_MIN_PCT)
    } else if (e.key === 'End') {
      e.preventDefault()
      setListPct(CONSOLE_SPLIT_MAX_PCT)
      writeConsoleSplitPct(storageKey, CONSOLE_SPLIT_MAX_PCT)
    }
  }

  return (
    <div
      ref={rootRef}
      className={cn('flex min-h-0 flex-1 flex-col overflow-hidden', className)}
      data-console-split
    >
      <div
        id={`${baseId}-list`}
        className="min-h-0 overflow-auto"
        style={{ flex: `0 0 ${listPct}%` }}
        data-console-split-list
      >
        {list}
      </div>

      <div
        role="separator"
        aria-orientation="horizontal"
        aria-valuenow={Math.round(listPct)}
        aria-valuemin={CONSOLE_SPLIT_MIN_PCT}
        aria-valuemax={CONSOLE_SPLIT_MAX_PCT}
        aria-controls={`${baseId}-list ${baseId}-details`}
        aria-label="Resize list and details"
        tabIndex={0}
        className={cn(
          'group relative z-10 flex h-2 shrink-0 cursor-row-resize items-center justify-center',
          'bg-border/40 hover:bg-primary/40 focus-visible:bg-primary/50 focus-visible:outline-none',
        )}
        onPointerDown={onDividerPointerDown}
        onKeyDown={onDividerKeyDown}
        data-console-split-divider
      >
        <span
          className="h-0.5 w-10 rounded-full bg-muted-foreground/50 group-hover:bg-primary group-focus-visible:bg-primary"
          aria-hidden
        />
      </div>

      <div
        id={`${baseId}-details`}
        className="min-h-0 flex-1 overflow-auto"
        data-console-split-details
      >
        {details}
      </div>
    </div>
  )
}
