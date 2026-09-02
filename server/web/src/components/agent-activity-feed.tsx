import { useCallback, useEffect, useRef, useState } from 'react'
import { type AgentEvent } from '@/lib/api'
import { Skeleton } from '@/components/ui/skeleton'

const kindIcon: Record<string, string> = {
  status: '💭',
  tool: '🔧',
  terminal: '>_',
  reply: '✓',
  error: '⚠',
}

function formatEventTime(at: string) {
  try {
    return new Date(at).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' })
  } catch {
    return ''
  }
}

export function AgentActivityFeed({
  live,
  fetchEvents,
  pollMs = 4000,
}: {
  live: boolean
  fetchEvents: (since?: string) => Promise<{ items: AgentEvent[]; cursor?: string }>
  pollMs?: number
}) {
  const [items, setItems] = useState<AgentEvent[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const cursorRef = useRef('')
  const seenRef = useRef(new Set<string>())

  const load = useCallback(
    async (reset: boolean) => {
      try {
        const since = reset ? undefined : cursorRef.current || undefined
        const page = await fetchEvents(since)
        const fresh = page.items ?? []
        if (reset) {
          seenRef.current = new Set()
          const next: AgentEvent[] = []
          for (const ev of fresh) {
            if (seenRef.current.has(ev.id)) continue
            seenRef.current.add(ev.id)
            next.push(ev)
          }
          setItems(next)
        } else if (fresh.length > 0) {
          setItems((prev) => {
            const next = [...prev]
            for (const ev of fresh) {
              if (seenRef.current.has(ev.id)) continue
              seenRef.current.add(ev.id)
              next.push(ev)
            }
            return next.length > 200 ? next.slice(-200) : next
          })
        }
        if (page.cursor) {
          cursorRef.current = page.cursor
        }
        setError(null)
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Falha ao carregar activity')
      } finally {
        setLoading(false)
      }
    },
    [fetchEvents],
  )

  useEffect(() => {
    cursorRef.current = ''
    setLoading(true)
    void load(true)
  }, [load])

  useEffect(() => {
    if (!live) return
    const id = window.setInterval(() => {
      void load(false)
    }, pollMs)
    return () => window.clearInterval(id)
  }, [live, load, pollMs])

  if (loading && items.length === 0) {
    return <Skeleton className="mt-3 h-24 w-full" />
  }

  if (error && items.length === 0) {
    return <p className="mt-3 text-xs text-destructive">{error}</p>
  }

  if (items.length === 0) {
    return (
      <p className="mt-3 text-xs text-muted-foreground">
        {live ? 'Aguardando actividade do agente…' : 'Sem eventos registados.'}
      </p>
    )
  }

  return (
    <div className="mt-3 rounded-md border border-border/50 bg-muted/20">
      <p className="border-b border-border/40 px-3 py-1.5 text-xs font-medium text-muted-foreground">
        Activity {live ? '· live' : ''}
      </p>
      <ul className="max-h-56 overflow-y-auto px-3 py-2 text-xs">
        {items.map((ev) => (
          <li key={ev.id} className="border-b border-border/20 py-1.5 last:border-0">
            <div className="flex gap-2">
              <span className="shrink-0 tabular-nums text-muted-foreground">{formatEventTime(ev.at)}</span>
              <span className="shrink-0">{kindIcon[ev.kind] ?? '·'}</span>
              <div className="min-w-0 flex-1">
                <p className="font-medium">{ev.title || ev.tool || ev.kind}</p>
                {ev.text ? <p className="mt-0.5 whitespace-pre-wrap break-words text-muted-foreground">{ev.text}</p> : null}
              </div>
            </div>
          </li>
        ))}
      </ul>
    </div>
  )
}
