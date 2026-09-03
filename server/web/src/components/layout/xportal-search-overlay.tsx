import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ArrowRight, Lock, Search } from 'lucide-react'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import {
  filterServiceCatalog,
  serviceDisplayLabel,
  type ServiceItem,
} from '@/components/layout/xportal-service-catalog'

type EntitledFn = (product: string) => boolean

export function XPortalSearchOverlay({
  open,
  onOpenChange,
  query,
  onQueryChange,
  inputRef,
  entitled,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  query: string
  onQueryChange: (q: string) => void
  inputRef: React.RefObject<HTMLInputElement | null>
  entitled: EntitledFn
}) {
  const navigate = useNavigate()
  const [activeIndex, setActiveIndex] = useState(0)
  const results = useMemo(() => filterServiceCatalog(query), [query])

  useEffect(() => {
    if (open) setActiveIndex(0)
  }, [open, query])

  useEffect(() => {
    if (!open) return
    const id = window.requestAnimationFrame(() => inputRef.current?.focus())
    return () => window.cancelAnimationFrame(id)
  }, [open, inputRef])

  const activate = useCallback(
    (item: ServiceItem) => {
      if (entitled(item.product)) {
        navigate(item.href)
      } else {
        navigate('/billing')
      }
      onOpenChange(false)
      onQueryChange('')
    },
    [entitled, navigate, onOpenChange, onQueryChange],
  )

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        onOpenChange(false)
        return
      }
      if (results.length === 0) return
      if (e.key === 'ArrowDown') {
        e.preventDefault()
        setActiveIndex((i) => (i + 1) % results.length)
      } else if (e.key === 'ArrowUp') {
        e.preventDefault()
        setActiveIndex((i) => (i - 1 + results.length) % results.length)
      } else if (e.key === 'Enter') {
        e.preventDefault()
        const item = results[activeIndex]
        if (item) activate(item)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, results, activeIndex, activate, onOpenChange])

  if (!open) return null

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/60 px-4 pt-[12vh]"
      role="presentation"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onOpenChange(false)
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Search products and docs"
        className="w-full max-w-xl overflow-hidden rounded-lg border border-border bg-popover text-popover-foreground shadow-2xl"
      >
        <div className="flex items-center gap-2 border-b border-white/10 px-3 py-2">
          <Search className="size-4 shrink-0 text-muted-foreground" aria-hidden />
          <Input
            ref={inputRef}
            value={query}
            onChange={(e) => onQueryChange(e.target.value)}
            placeholder="Search products & docs"
            className="h-10 border-0 bg-transparent px-0 text-base shadow-none focus-visible:ring-0"
          />
          <kbd className="hidden rounded border border-white/15 px-1.5 py-0.5 text-[10px] text-muted-foreground sm:inline">
            Esc
          </kbd>
        </div>
        <ul className="max-h-80 overflow-auto p-2" role="listbox" aria-label="Search results">
          {results.length === 0 ? (
            <li className="px-3 py-6 text-center text-sm text-muted-foreground">No matches</li>
          ) : (
            results.map((s, index) => {
              const ok = entitled(s.product)
              const active = index === activeIndex
              const label = serviceDisplayLabel(s)
              if (ok) {
                return (
                  <li key={s.id} role="option" aria-selected={active}>
                    <Link
                      to={s.href}
                      onClick={() => {
                        onOpenChange(false)
                        onQueryChange('')
                      }}
                      className={cn(
                        'flex items-center gap-2 rounded-md px-3 py-2 text-sm text-primary hover:bg-white/8',
                        active && 'bg-white/10',
                      )}
                      onMouseEnter={() => setActiveIndex(index)}
                    >
                      <ArrowRight className="size-3.5 shrink-0 opacity-70" aria-hidden />
                      <span className="font-medium">{label}</span>
                      <span className="ml-auto text-xs text-muted-foreground">{s.category}</span>
                    </Link>
                  </li>
                )
              }
              return (
                <li key={s.id} role="option" aria-selected={active}>
                  <div
                    className={cn(
                      'flex items-center justify-between gap-2 rounded-md px-3 py-2 text-sm opacity-70',
                      active && 'bg-white/8',
                    )}
                    onMouseEnter={() => setActiveIndex(index)}
                  >
                    <span className="flex items-center gap-2">
                      <Lock className="size-3.5" aria-hidden />
                      {label}
                    </span>
                    <Link
                      to="/billing"
                      onClick={() => {
                        onOpenChange(false)
                        onQueryChange('')
                      }}
                      className="text-xs text-orange-400 underline-offset-2 hover:underline"
                    >
                      Upgrade
                    </Link>
                  </div>
                </li>
              )
            })
          )}
        </ul>
      </div>
    </div>
  )
}
