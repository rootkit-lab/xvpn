import { useCallback, useState } from 'react'
import { Link } from 'react-router-dom'
import {
  BookOpen,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  CircleDot,
  FolderGit2,
  GitCommit,
  GitPullRequest,
  MessageCircle,
} from 'lucide-react'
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
          <h2 className="font-display text-base font-semibold">
            {data.popular.some((p) => p.pinned) ? 'Repositórios fixados' : 'Repositórios populares'}
          </h2>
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
      {sections.map((section) => {
        const groups = buildActivityGroups(section.items)
        return (
          <div key={section.month}>
            <h3 className="mb-3 text-sm font-semibold text-foreground">{formatMonthLabel(section.month)}</h3>
            {groups.length === 0 ? (
              <p className="text-sm text-muted-foreground">Sem atividade neste mês.</p>
            ) : (
              <div className="relative flex flex-col gap-1 border-l border-white/10 pl-4">
                {groups.map((group, i) => (
                  <ActivityGroup key={`${section.month}-${group.key}`} group={group} defaultOpen={i === 0} />
                ))}
              </div>
            )}
          </div>
        )
      })}

      {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}

      {hasMore && nextMonth ? (
        <Button type="button" variant="outline" size="sm" className="self-start" disabled={loadingMore} onClick={loadMore}>
          {loadingMore ? 'Carregando…' : 'Mostrar mais atividade'}
        </Button>
      ) : null}
    </div>
  )
}

type GroupKey = 'commits' | 'pull_requests' | 'issues_opened' | 'issues_closed' | 'repos_created'

interface ActivityGroup {
  key: GroupKey
  items: XgitActivityItem[]
  sortAt: number
}

function itemTime(item: XgitActivityItem): number {
  const t = item.created_at ? Date.parse(item.created_at) : NaN
  return Number.isNaN(t) ? 0 : t
}

function maxTime(items: XgitActivityItem[]): number {
  return items.reduce((max, item) => Math.max(max, itemTime(item)), 0)
}

function buildActivityGroups(items: XgitActivityItem[]): ActivityGroup[] {
  const groups: ActivityGroup[] = []
  const commits = items.find((i) => i.kind === 'commits')
  const prs = items.filter((i) => i.kind === 'merge_request')
  const issuesOpened = items.filter((i) => i.kind === 'issue_opened')
  const issuesClosed = items.filter((i) => i.kind === 'issue_closed')
  const repos = items.filter((i) => i.kind === 'repo_created')

  if (commits) groups.push({ key: 'commits', items: [commits], sortAt: itemTime(commits) })
  if (prs.length) groups.push({ key: 'pull_requests', items: prs, sortAt: maxTime(prs) })
  if (issuesOpened.length) groups.push({ key: 'issues_opened', items: issuesOpened, sortAt: maxTime(issuesOpened) })
  if (issuesClosed.length) groups.push({ key: 'issues_closed', items: issuesClosed, sortAt: maxTime(issuesClosed) })
  if (repos.length) groups.push({ key: 'repos_created', items: repos, sortAt: maxTime(repos) })

  return groups.sort((a, b) => b.sortAt - a.sortAt)
}

function plural(n: number, one: string, many: string): string {
  return n === 1 ? one : many
}

function distinctRepoCount(items: XgitActivityItem[]): number {
  return new Set(items.map((i) => i.slug).filter(Boolean)).size
}

function groupIcon(key: GroupKey) {
  const className = 'size-4 shrink-0 text-muted-foreground'
  switch (key) {
    case 'commits':
      return <GitCommit className={className} aria-hidden />
    case 'pull_requests':
      return <GitPullRequest className={className} aria-hidden />
    case 'issues_opened':
      return <CircleDot className={className} aria-hidden />
    case 'issues_closed':
      return <CheckCircle2 className={className} aria-hidden />
    case 'repos_created':
      return <FolderGit2 className={className} aria-hidden />
    default:
      return <BookOpen className={className} aria-hidden />
  }
}

function groupHeader(group: ActivityGroup): string {
  const repos = distinctRepoCount(group.items)
  switch (group.key) {
    case 'commits': {
      const c = group.items[0]
      const count = c.count ?? 0
      const rc = c.repo_count ?? 0
      return `Criou ${count.toLocaleString('pt-BR')} ${plural(count, 'commit', 'commits')} em ${rc} ${plural(rc, 'repositório', 'repositórios')}`
    }
    case 'pull_requests':
      return `Abriu ${group.items.length} ${plural(group.items.length, 'pull request', 'pull requests')} em ${repos} ${plural(repos, 'repositório', 'repositórios')}`
    case 'issues_opened':
      return `Abriu ${group.items.length} ${plural(group.items.length, 'issue', 'issues')} em ${repos} ${plural(repos, 'repositório', 'repositórios')}`
    case 'issues_closed':
      return `Fechou ${group.items.length} ${plural(group.items.length, 'issue', 'issues')} em ${repos} ${plural(repos, 'repositório', 'repositórios')}`
    case 'repos_created':
      return `Criou ${group.items.length} ${plural(group.items.length, 'repositório', 'repositórios')}`
    default:
      return ''
  }
}

function groupDotClass(key: GroupKey): string {
  if (key === 'issues_opened' || key === 'pull_requests') return 'bg-[var(--safe)]'
  if (key === 'issues_closed') return 'bg-primary/60'
  return 'bg-muted-foreground/40'
}

interface RepoBucket {
  slug: string
  items: XgitActivityItem[]
  sortAt: number
  open: number
  closed: number
  merged: number
}

function groupItemsByRepo(items: XgitActivityItem[]): RepoBucket[] {
  const map = new Map<string, XgitActivityItem[]>()
  for (const item of items) {
    const slug = item.slug ?? ''
    if (!slug) continue
    const list = map.get(slug)
    if (list) list.push(item)
    else map.set(slug, [item])
  }
  const buckets: RepoBucket[] = []
  for (const [slug, list] of map) {
    list.sort((a, b) => itemTime(b) - itemTime(a))
    let open = 0
    let closed = 0
    let merged = 0
    for (const item of list) {
      const s = (item.status ?? '').toLowerCase()
      if (s === 'merged') merged++
      else if (s === 'closed') closed++
      else open++
    }
    buckets.push({ slug, items: list, sortAt: maxTime(list), open, closed, merged })
  }
  return buckets.sort((a, b) => b.sortAt - a.sortAt || b.items.length - a.items.length)
}

function ActivityGroup({ group, defaultOpen }: { group: ActivityGroup; defaultOpen: boolean }) {
  const [open, setOpen] = useState(defaultOpen)
  const contentId = `activity-${group.key}`
  const byRepo =
    group.key === 'pull_requests' || group.key === 'issues_opened' || group.key === 'issues_closed'
      ? groupItemsByRepo(group.items)
      : null

  return (
    <div className="relative">
      <span
        className={`absolute -left-[21px] top-2.5 size-2.5 rounded-full border-2 border-background ${groupDotClass(group.key)}`}
      />
      <button
        type="button"
        aria-expanded={open}
        aria-controls={contentId}
        onClick={() => setOpen((v) => !v)}
        className="flex w-full items-center gap-2 rounded-md py-1.5 pr-2 text-left transition-colors hover:bg-white/5"
      >
        {groupIcon(group.key)}
        <span className="min-w-0 flex-1 truncate text-sm">{groupHeader(group)}</span>
        {open ? (
          <ChevronDown className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        ) : (
          <ChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden />
        )}
      </button>
      {open ? (
        <div id={contentId} className="ml-6 flex flex-col border-l border-white/5 pl-3">
          {group.key === 'commits' ? (
            (group.items[0].repos ?? []).map((slug) => <CommitRepoRow key={slug} slug={slug} />)
          ) : group.key === 'repos_created' ? (
            group.items.map((item) => <CreatedRepoRow key={item.slug} item={item} />)
          ) : byRepo ? (
            byRepo.map((bucket) => (
              <RepoActivityBucket key={bucket.slug} bucket={bucket} groupKey={group.key} />
            ))
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

function CommitRepoRow({ slug }: { slug: string }) {
  return (
    <Link
      to={xgitPath(slug)}
      className="flex items-center gap-2 rounded-md px-1 py-1.5 text-sm text-primary transition-colors hover:bg-white/5"
    >
      <BookOpen className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
      <span className="truncate">{slug}</span>
    </Link>
  )
}

function CreatedRepoRow({ item }: { item: XgitActivityItem }) {
  return (
    <div className="flex items-center gap-2 rounded-md px-1 py-1.5 transition-colors hover:bg-white/5">
      <BookOpen className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
      <Link to={xgitPath(item.slug ?? '')} className="min-w-0 flex-1 truncate text-sm text-primary hover:underline">
        {item.slug}
      </Link>
      {item.language ? (
        <span className="hidden shrink-0 items-center gap-1.5 text-xs text-muted-foreground sm:inline-flex">
          <span className="size-2 rounded-full" style={{ background: languageColor(item.language) }} />
          {item.language}
        </span>
      ) : null}
      <span className="shrink-0 text-xs text-muted-foreground">{formatRelativeTime(item.created_at)}</span>
    </div>
  )
}

function RepoActivityBucket({ bucket, groupKey }: { bucket: RepoBucket; groupKey: GroupKey }) {
  const [open, setOpen] = useState(false)
  const isPr = groupKey === 'pull_requests'

  return (
    <div className="flex flex-col">
      <div className="flex items-center gap-2 rounded-md px-1 py-1.5 transition-colors hover:bg-white/5">
        <button
          type="button"
          aria-expanded={open}
          aria-label={open ? 'Recolher' : 'Expandir'}
          onClick={() => setOpen((v) => !v)}
          className="shrink-0 rounded-md p-0.5 text-muted-foreground hover:text-foreground"
        >
          {open ? <ChevronDown className="size-3.5" aria-hidden /> : <ChevronRight className="size-3.5" aria-hidden />}
        </button>
        <BookOpen className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
        <Link to={xgitPath(bucket.slug)} className="min-w-0 flex-1 truncate text-sm text-primary hover:underline">
          {bucket.slug}
        </Link>
        <div className="flex shrink-0 flex-wrap items-center justify-end gap-1">
          {isPr ? (
            <>
              {bucket.merged > 0 ? <StatusCountBadge tone="merged" count={bucket.merged} /> : null}
              {bucket.closed > 0 ? <StatusCountBadge tone="closed" count={bucket.closed} /> : null}
              {bucket.open > 0 ? <StatusCountBadge tone="open" count={bucket.open} /> : null}
            </>
          ) : (
            <StatusCountBadge
              tone={groupKey === 'issues_closed' ? 'closed' : 'open'}
              count={bucket.items.length}
              label={
                groupKey === 'issues_closed'
                  ? bucket.items.length === 1
                    ? 'fechada'
                    : 'fechadas'
                  : bucket.items.length === 1
                    ? 'aberta'
                    : 'abertas'
              }
            />
          )}
        </div>
      </div>
      {open ? (
        <div className="ml-5 flex flex-col border-l border-white/5 pl-2">
          {bucket.items.map((item, i) => (
            <ActivityItemRow key={`${bucket.slug}-${item.number ?? i}`} item={item} groupKey={groupKey} />
          ))}
        </div>
      ) : null}
    </div>
  )
}

function StatusCountBadge({
  tone,
  count,
  label,
}: {
  tone: 'merged' | 'closed' | 'open'
  count: number
  label?: string
}) {
  const text =
    label ?? (tone === 'merged' ? 'merged' : tone === 'closed' ? 'closed' : 'open')
  const cls =
    tone === 'merged'
      ? 'bg-primary/25 text-primary'
      : tone === 'closed'
        ? 'bg-destructive/20 text-destructive'
        : 'bg-[color-mix(in_oklch,var(--safe)_28%,transparent)] text-[var(--safe)]'
  return (
    <span className={`inline-flex items-center rounded-md px-1.5 py-0.5 text-[10px] font-medium tabular-nums ${cls}`}>
      {count} {text}
    </span>
  )
}

function ActivityItemRow({ item, groupKey }: { item: XgitActivityItem; groupKey: GroupKey }) {
  const isPr = groupKey === 'pull_requests'
  const to = xgitPath(`${item.slug}/${isPr ? 'pulls' : 'issues'}/${item.number}`)
  return (
    <div className="group/row flex items-center gap-2 rounded-md px-1 py-1 transition-colors hover:bg-white/5">
      <StatusDot groupKey={groupKey} status={item.status} />
      <Link to={to} className="min-w-0 flex-1 truncate text-sm hover:underline">
        <span className="text-muted-foreground">#{item.number}</span> <span className="font-medium">{item.title}</span>
      </Link>
      {isPr && item.status ? (
        <Badge variant="outline" className="hidden shrink-0 sm:inline-flex">
          {prStatusLabel(item.status)}
        </Badge>
      ) : null}
      {isPr && item.thread_id ? (
        <button
          type="button"
          title="Discutir no XCHAT"
          onClick={() => openChat({ dmId: item.thread_id, title: `!${item.number} ${item.title}` })}
          className="shrink-0 rounded-md p-1 text-muted-foreground opacity-0 transition hover:text-primary group-hover/row:opacity-100"
        >
          <MessageCircle className="size-3.5" />
        </button>
      ) : null}
      <span className="shrink-0 text-xs text-muted-foreground">{formatRelativeTime(item.created_at)}</span>
    </div>
  )
}

function StatusDot({ groupKey, status }: { groupKey: GroupKey; status?: string }) {
  let color = 'var(--safe)'
  if (groupKey === 'issues_closed') color = 'color-mix(in oklch, var(--primary) 60%, transparent)'
  else if (groupKey === 'pull_requests') {
    if (status === 'merged') color = 'color-mix(in oklch, var(--primary) 80%, transparent)'
    else if (status === 'closed') color = 'var(--muted-foreground)'
  }
  return <span className="size-2 shrink-0 rounded-full" style={{ background: color }} aria-hidden />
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
