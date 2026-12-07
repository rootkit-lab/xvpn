import { useCallback } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { api, type DiscussionCategory, type DiscussionStatus, type ProjectRole } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { DiscussionDetailPanel } from '@/components/xgit-discussion-detail'
import { cn } from '@/lib/utils'
import { ChevronUp, Pin } from 'lucide-react'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

const CATEGORY_EMOJI: Record<string, string> = {
  general: '💬',
  ideas: '💡',
  'q-and-a': '❔',
  'show-and-tell': '🙌',
  poll: '🗳️',
}

export function XgitDiscussionsPage() {
  const { org = '', slug = '' } = useParams()
  const { user } = useAuth()
  const [params, setParams] = useSearchParams()
  const category = params.get('category') ?? ''
  const status = (params.get('status') as DiscussionStatus | null) ?? 'open'
  const q = params.get('q') ?? ''
  const answered = params.get('answered') ?? ''
  const sort = params.get('sort') ?? 'newest'

  const setFilter = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next, { replace: true })
  }

  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchCategories = useCallback(() => api.listDiscussionCategories(`${org}/${slug}`), [slug])
  const fetchDiscussions = useCallback(
    () =>
      api.listDiscussions(`${org}/${slug}`, {
        status: status || undefined,
        category: category || undefined,
        q: q.trim() || undefined,
        answered: answered === 'true' || answered === 'false' ? answered : undefined,
        sort: sort as 'newest' | 'oldest' | 'top' | 'updated',
      }),
    [slug, status, category, q, answered, sort],
  )
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: catData } = usePollingData(fetchCategories, 60_000)
  const { data, loading, error } = usePollingData(fetchDiscussions, 15_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.reporter)

  return (
    <div className="flex flex-col gap-6 lg:flex-row">
      <aside className="flex w-full shrink-0 flex-col gap-1 text-sm lg:w-52">
        <p className="hud-label mb-1 px-2 text-muted-foreground/70">Categories</p>
        <CategoryLink org={org} slug={slug} active={!category} label="View all discussions" onClick={() => setFilter('category', '')} />
        {(catData?.items ?? []).map((c: DiscussionCategory) => (
          <CategoryLink
            key={c.slug}
            org={org}
            slug={slug}
            active={category === c.slug}
            label={`${c.emoji} ${c.label}`}
            onClick={() => setFilter('category', c.slug)}
          />
        ))}
      </aside>
      <div className="min-w-0 flex-1">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-display text-xl font-semibold">Discussions</h2>
          {canCreate ? (
            <Button asChild className="btn-glow">
              <Link to={xgitPath(`${org}/${slug}/discussions/new${category ? `?category=${category}` : ''}`)}>New discussion</Link>
            </Button>
          ) : null}
        </div>
        <Input className="field-glass mb-3 h-9 font-mono text-xs" value={q} onChange={(e) => setFilter('q', e.target.value)} placeholder="Search discussions" />
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <div className="flex flex-wrap items-center gap-2 border-b border-border/60 px-3 py-2">
            <Button type="button" size="sm" variant={status === 'open' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'open')}>
              Open {data?.open_count ?? 0}
            </Button>
            <Button type="button" size="sm" variant={status === 'closed' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'closed')}>
              Closed {data?.closed_count ?? 0}
            </Button>
            {category === 'q-and-a' ? (
              <>
                <Button type="button" size="sm" variant={answered === 'false' ? 'default' : 'ghost'} onClick={() => setFilter('answered', 'false')}>Unanswered</Button>
                <Button type="button" size="sm" variant={answered === 'true' ? 'default' : 'ghost'} onClick={() => setFilter('answered', 'true')}>Answered</Button>
              </>
            ) : null}
            <div className="ml-auto flex gap-1">
              {(['newest', 'oldest', 'top'] as const).map((s) => (
                <Button key={s} type="button" size="sm" variant={sort === s ? 'default' : 'ghost'} onClick={() => setFilter('sort', s)}>
                  {s === 'top' ? 'Top' : s === 'newest' ? 'Latest' : 'Oldest'}
                </Button>
              ))}
            </div>
          </div>
          {loading || !data ? (
            error ? <p className="p-5 text-sm text-destructive">{error}</p> : <p className="p-5 text-sm text-muted-foreground">Carregando…</p>
          ) : data.items.length === 0 ? (
            <div className="px-4 py-16 text-center">
              <p className="text-sm font-medium">No discussions yet</p>
              <p className="mt-1 text-xs text-muted-foreground">Start a conversation with the community</p>
            </div>
          ) : (
            <ul className="divide-y divide-border/60">
              {data.items.map((d) => (
                <li key={d.number}>
                  <Link to={xgitPath(`${org}/${slug}/discussions/${d.number}`)} className="flex items-start gap-3 px-4 py-3 hover:bg-muted/20">
                    <div className="flex flex-col items-center pt-1 text-xs text-muted-foreground">
                      <ChevronUp className="size-4" />
                      {d.vote_count}
                    </div>
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        {d.pinned ? <Pin className="size-3 text-muted-foreground" /> : null}
                        <span className="text-sm">{CATEGORY_EMOJI[d.category] ?? '💬'}</span>
                        <p className="truncate text-sm font-medium">{d.title}</p>
                      </div>
                      <p className="mt-0.5 text-xs text-muted-foreground">
                        {d.author} · {formatRelativeTime(d.updated_at)} · {d.comment_count ?? 0} replies
                        {d.related_issue_number ? ` · related #${d.related_issue_number}` : ''}
                      </p>
                      <div className="mt-1 flex flex-wrap gap-1">
                        {d.category === 'q-and-a' ? (
                          <Badge variant={d.answered ? 'default' : 'outline'}>{d.answered ? 'Answered' : 'Unanswered'}</Badge>
                        ) : null}
                        {d.locked ? <Badge variant="outline">Locked</Badge> : null}
                      </div>
                    </div>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
    </div>
  )
}

function CategoryLink({ label, active, onClick }: { org: string; slug: string; label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'rounded-md px-2 py-1.5 text-left',
        active ? 'bg-muted/60 text-foreground' : 'text-muted-foreground hover:bg-muted/30 hover:text-foreground',
      )}
    >
      {label}
    </button>
  )
}

export function XgitDiscussionPage() {
  const { org = '', slug = '', n = '' } = useParams()
  const num = Number(n)
  return <DiscussionDetailPanel org={org} slug={slug} discussionNumber={num} />
}
