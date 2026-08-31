import { useCallback, useState } from 'react'
import { Link } from 'react-router-dom'
import { BookOpen, CircleDot, GitCommit, GitPullRequest, MessageCircle } from 'lucide-react'
import { openChat } from '@chat/messenger/open-chat'
import { api, type XgitActivityItem } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { formatRelativeTime } from '@/lib/format'
import { languageColor, xgitPath } from '@/lib/xgit'
import { PopularRepoCard } from '@/pages/xgit-repo-card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

const MONTHS_SHORT = ['Jan', 'Fev', 'Mar', 'Abr', 'Mai', 'Jun', 'Jul', 'Ago', 'Set', 'Out', 'Nov', 'Dez']
const WEEKDAY_LABELS = ['', 'Seg', '', 'Qua', '', 'Sex', '']

type ActivitySection = { month: string; items: XgitActivityItem[] }

export function XgitOverviewPage() {
  const fetchOverview = useCallback(() => api.getXgitOverview(), [])
  const { data, loading, error } = usePollingData(fetchOverview, 30_000)

  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-64 w-full" />
  }

  return (
    <div className="flex flex-col gap-8">
      <section>
        <div className="mb-3 flex items-center justify-between">
          <h2 className="font-display text-base font-semibold">Repositórios populares</h2>
          <Link to="/repositories" className="text-xs text-primary hover:underline">
            Ver todos
          </Link>
        </div>
        {data.popular.length === 0 ? (
          <p className="text-sm text-muted-foreground">Nenhum repositório ainda.</p>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2">
            {data.popular.map((p) => (
              <PopularRepoCard key={p.slug} project={p} />
            ))}
          </div>
        )}
      </section>

      <section>
        <div className="mb-3 flex flex-wrap items-end justify-between gap-2">
          <h2 className="font-display text-base font-semibold">
            {data.contributions.total.toLocaleString('pt-BR')} contribuições no último ano
          </h2>
          <span className="rounded-md border border-white/10 px-2 py-0.5 text-xs text-muted-foreground">
            {new Date().getFullYear()}
          </span>
        </div>
        <ContributionGraph days={data.contributions.days} />
        <div className="mt-2 flex items-center justify-end gap-1 text-[10px] text-muted-foreground">
          Menos
          {[0, 1, 2, 3, 4].map((level) => (
            <span key={level} className="size-[11px] rounded-[2px]" style={{ background: heatColor(level) }} />
          ))}
          Mais
        </div>
      </section>

      <section>
        <h2 className="font-display mb-4 text-base font-semibold">Atividade de contribuição</h2>
        <ActivityFeed
          initialSections={[{ month: data.activity_month, items: data.activity }]}
          initialHasMore={data.activity_has_more}
          initialPrevMonth={data.activity_prev_month}
        />
      </section>
    </div>
  )
}

function heatLevel(count: number): number {
  if (count <= 0) return 0
  if (count <= 2) return 1
  if (count <= 5) return 2
  if (count <= 9) return 3
  return 4
}

function heatColor(level: number): string {
  if (level <= 0) return 'color-mix(in oklch, var(--foreground) 8%, transparent)'
  const pct = [0, 28, 48, 70, 92][Math.min(4, level)]
  return `color-mix(in oklch, var(--safe) ${pct}%, transparent)`
}

function formatMonthLabel(month: string): string {
  const [year, mon] = month.split('-').map(Number)
  if (!year || !mon) return month
  const name = MONTHS_SHORT[mon - 1] ?? month
  return `${name} de ${year}`
}

function ContributionGraph({ days }: { days: { date: string; count: number }[] }) {
  const byDate = new Map(days.map((d) => [d.date, d.count]))
  const last = days[days.length - 1]?.date
  if (!last) return null

  const end = new Date(`${last}T12:00:00Z`)
  const start = new Date(end)
  start.setUTCDate(start.getUTCDate() - 52 * 7 - end.getUTCDay())

  const cells: { date: string; count: number; day: Date }[] = []
  for (let i = 0; i < 53 * 7; i++) {
    const d = new Date(start)
    d.setUTCDate(start.getUTCDate() + i)
    const key = d.toISOString().slice(0, 10)
    cells.push({ date: key, count: byDate.get(key) ?? 0, day: d })
  }

  const weeks: typeof cells[] = []
  for (let w = 0; w < 53; w++) {
    weeks.push(cells.slice(w * 7, w * 7 + 7))
  }

  const cellSize = 11
  const gap = 3

  const monthLabels = weeks.flatMap((week, wi) => {
    const first = week.find((cell) => cell.day.getUTCDate() === 1)
    if (!first) return []
    const colWidth = cellSize + gap
    return [{ label: MONTHS_SHORT[first.day.getUTCMonth()] ?? '', left: wi * colWidth }]
  }).filter((entry, i, arr) => i === 0 || entry.label !== arr[i - 1]?.label)

  const gridWidth = weeks.length * (cellSize + gap) - gap

  return (
    <div className="overflow-x-auto pb-1">
      <div className="inline-flex min-w-full flex-col gap-1">
        <div className="flex" style={{ paddingLeft: 28 }}>
          <div className="relative text-[10px] leading-none text-muted-foreground" style={{ width: gridWidth, height: 14 }}>
            {monthLabels.map(({ label, left }) => (
              <span key={`${label}-${left}`} className="absolute top-0 whitespace-nowrap" style={{ left }}>
                {label}
              </span>
            ))}
          </div>
        </div>
        <div className="flex gap-1">
          <div
            className="flex shrink-0 flex-col text-[10px] leading-none text-muted-foreground"
            style={{ width: 24, gap }}
          >
            {WEEKDAY_LABELS.map((label, i) => (
              <span key={i} className="flex items-center" style={{ height: cellSize }}>
                {label}
              </span>
            ))}
          </div>
          <div className="flex" style={{ gap }}>
            {weeks.map((week, wi) => (
              <div key={wi} className="flex flex-col" style={{ gap }}>
                {week.map((cell) => {
                  const level = heatLevel(cell.count)
                  return (
                    <span
                      key={cell.date}
                      title={`${cell.count} contribuiç${cell.count === 1 ? 'ão' : 'ões'} em ${cell.date}`}
                      className="rounded-[2px]"
                      style={{
                        width: cellSize,
                        height: cellSize,
                        background: heatColor(level),
                      }}
                    />
                  )
                })}
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}

function ActivityFeed({
  initialSections,
  initialHasMore,
  initialPrevMonth,
}: {
  initialSections: ActivitySection[]
  initialHasMore: boolean
  initialPrevMonth?: string
}) {
  const [sections, setSections] = useState(initialSections)
  const [hasMore, setHasMore] = useState(initialHasMore)
  const [nextMonth, setNextMonth] = useState(initialPrevMonth)
  const [loadingMore, setLoadingMore] = useState(false)
  const [loadError, setLoadError] = useState<string | null>(null)

  const loadMore = async () => {
    if (!nextMonth || loadingMore) return
    setLoadingMore(true)
    setLoadError(null)
    try {
      const page = await api.getXgitActivity(nextMonth)
      setSections((prev) => [...prev, { month: page.month, items: page.items }])
      setHasMore(page.has_more)
      setNextMonth(page.prev_month)
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : 'Erro ao carregar atividade')
    } finally {
      setLoadingMore(false)
    }
  }

  const hasAnyActivity = sections.some((s) => s.items.length > 0)

  if (!hasAnyActivity) {
    return <p className="text-sm text-muted-foreground">Sem atividade recente.</p>
  }

  return (
    <div className="flex flex-col gap-6">
      {sections.map((section) => (
        <div key={section.month}>
          <h3 className="mb-3 text-sm font-semibold text-foreground">{formatMonthLabel(section.month)}</h3>
          {section.items.length === 0 ? (
            <p className="text-sm text-muted-foreground">Sem atividade neste mês.</p>
          ) : (
            <div className="relative flex flex-col gap-4 border-l border-white/10 pl-4">
              {section.items.map((item, i) => (
                <ActivityRow key={`${section.month}-${item.kind}-${item.slug ?? item.month}-${i}`} item={item} />
              ))}
            </div>
          )}
        </div>
      ))}

      {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}

      {hasMore && nextMonth ? (
        <Button type="button" variant="outline" size="sm" className="self-start" disabled={loadingMore} onClick={loadMore}>
          {loadingMore ? 'Carregando…' : 'Mostrar mais atividade'}
        </Button>
      ) : null}
    </div>
  )
}

function ActivityIcon({ kind }: { kind: XgitActivityItem['kind'] }) {
  const className = 'mt-0.5 size-4 shrink-0 text-muted-foreground'
  if (kind === 'commits') return <GitCommit className={className} aria-hidden />
  if (kind === 'merge_request') return <GitPullRequest className={className} aria-hidden />
  if (kind === 'issue_opened' || kind === 'issue_closed') return <CircleDot className={className} aria-hidden />
  return <BookOpen className={className} aria-hidden />
}

function prStatusLabel(status?: string): string {
  switch (status) {
    case 'merged':
      return 'Merged'
    case 'closed':
      return 'Fechado'
    case 'open':
      return 'Aberto'
    default:
      return status ? status : 'Aberto'
  }
}

function ActivityRow({ item }: { item: XgitActivityItem }) {
  if (item.kind === 'commits') {
    return (
      <div className="relative flex gap-3">
        <span className="absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-background bg-muted-foreground/40" />
        <ActivityIcon kind={item.kind} />
        <div className="min-w-0 flex-1">
          <p className="text-sm">
            Criou <strong>{item.count?.toLocaleString('pt-BR')}</strong> commits em{' '}
            <strong>{item.repo_count}</strong> repositório{item.repo_count === 1 ? '' : 's'}
          </p>
          {item.repos && item.repos.length > 0 ? (
            <ul className="mt-2 flex flex-wrap gap-2">
              {item.repos.map((slug) => (
                <li key={slug}>
                  <Link
                    to={xgitPath(slug)}
                    className="inline-flex items-center gap-1 rounded-md border border-white/10 px-2 py-1 text-xs text-primary hover:bg-white/5"
                  >
                    {slug}
                  </Link>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      </div>
    )
  }

  if (item.kind === 'repos_created') {
    return (
      <div className="relative flex gap-3">
        <span className="absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-background bg-muted-foreground/40" />
        <ActivityIcon kind={item.kind} />
        <p className="text-sm">
          Criou <strong>{item.count}</strong> repositório{item.count === 1 ? '' : 's'}
        </p>
      </div>
    )
  }

  if (item.kind === 'repo_created') {
    return (
      <div className="relative flex gap-3">
        <span className="absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-background bg-muted-foreground/40" />
        <ActivityIcon kind={item.kind} />
        <div className="watch-complication min-w-0 flex-1 rounded-[14px] p-3">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <Link to={xgitPath(item.slug ?? '')} className="font-medium text-primary hover:underline">
              {item.slug}
            </Link>
            <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
              <span className="size-2 rounded-full" style={{ background: languageColor(item.language) }} />
              {item.language}
            </span>
          </div>
          {item.title ? <p className="mt-1 text-sm text-muted-foreground">{item.title}</p> : null}
          <p className="mt-2 text-xs text-muted-foreground">{formatRelativeTime(item.created_at)}</p>
        </div>
      </div>
    )
  }

  if (item.kind === 'issue_opened' || item.kind === 'issue_closed') {
    const opened = item.kind === 'issue_opened'
    return (
      <div className="relative flex gap-3">
        <span
          className={`absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-background ${opened ? 'bg-[var(--safe)]' : 'bg-muted-foreground/50'}`}
        />
        <ActivityIcon kind={item.kind} />
        <div className="watch-complication min-w-0 flex-1 rounded-[14px] p-4">
          <p className="text-sm text-muted-foreground">
            {opened ? 'Abriu' : 'Fechou'} a issue{' '}
            <Link to={xgitPath(item.slug ?? '')} className="text-primary hover:underline">
              {item.slug}
            </Link>
          </p>
          <Link
            to={xgitPath(`${item.slug}/issues/${item.number}`)}
            className="mt-2 block text-sm font-medium hover:underline"
          >
            #{item.number} {item.title}
          </Link>
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Badge variant="outline">{opened ? 'Aberta' : 'Fechada'}</Badge>
            <span className="text-xs text-muted-foreground">{formatRelativeTime(item.created_at)}</span>
          </div>
        </div>
      </div>
    )
  }

  if (item.kind === 'merge_request') {
    return (
      <div className="relative flex gap-3">
        <span className="absolute -left-[21px] top-1 size-2.5 rounded-full border-2 border-background bg-[var(--safe)]" />
        <ActivityIcon kind={item.kind} />
        <div className="watch-complication min-w-0 flex-1 rounded-[14px] p-4">
          <p className="text-sm text-muted-foreground">
            Abriu um pull request em{' '}
            <Link to={xgitPath(item.slug ?? '')} className="text-primary hover:underline">
              {item.slug}
            </Link>
            {item.comments ? ` · ${item.comments} comentário${item.comments === 1 ? '' : 's'} no XCHAT` : ''}
          </p>
          <Link
            to={xgitPath(`${item.slug}/pulls/${item.number}`)}
            className="mt-2 block text-sm font-medium hover:underline"
          >
            {item.title}
          </Link>
          {item.description ? (
            <p className="mt-1 line-clamp-3 text-sm text-muted-foreground">{item.description}</p>
          ) : null}
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Badge variant="outline">{prStatusLabel(item.status)}</Badge>
            {item.thread_id ? (
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => openChat({ dmId: item.thread_id, title: `!${item.number} ${item.title}` })}
              >
                <MessageCircle className="size-3.5" />
                Discutir no XCHAT
              </Button>
            ) : null}
            <span className="text-xs text-muted-foreground">{formatRelativeTime(item.created_at)}</span>
          </div>
        </div>
      </div>
    )
  }

  return null
}
