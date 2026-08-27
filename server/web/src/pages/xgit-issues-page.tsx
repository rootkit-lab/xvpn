import { useCallback, useMemo, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { openChat } from '@chat/messenger/open-chat'
import { api, ApiError, type IssueStatus, type ProjectRole } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { XgitTrackerNav, type TrackerView } from '@/pages/xgit-tracker-nav'
import { MarkdownPreview } from '@/components/markdown-doc'
import { CiRunStatusIcon } from '@/pages/ci-job-page'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

const ISSUE_VIEWS = new Set<TrackerView>(['issues', 'assigned', 'created', 'mentioned', 'recent'])

function issueQueryHint(view: TrackerView, status: IssueStatus | '') {
  const parts = ['is:issue']
  if (status) parts.push(`state:${status}`)
  if (view === 'assigned') parts.push('assignee:@me')
  if (view === 'created') parts.push('author:@me')
  if (view === 'mentioned') parts.push('mentions:@me')
  if (view === 'recent') parts.push('sort:updated')
  return parts.join(' ')
}

export function XgitIssuesPage() {
  const { org = '', slug = '' } = useParams()
  const { user } = useAuth()
  const [params, setParams] = useSearchParams()
  const viewRaw = params.get('view') ?? 'issues'
  const view: TrackerView = ISSUE_VIEWS.has(viewRaw as TrackerView) ? (viewRaw as TrackerView) : 'issues'
  const status = (params.get('status') as IssueStatus | null) ?? 'open'
  const q = params.get('q') ?? ''
  const author = params.get('author') ?? ''
  const assignee = params.get('assignee') ?? ''
  const label = params.get('label') ?? ''
  const milestone = params.get('milestone')
  const sort = (params.get('sort') as 'newest' | 'oldest' | 'updated' | null) ?? (view === 'recent' ? 'updated' : 'newest')

  const setFilter = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    if (key === 'view' && value === 'issues') next.delete('view')
    setParams(next, { replace: true })
  }

  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [slug])
  const fetchLabels = useCallback(() => api.listIssueLabels(`${org}/${slug}`), [slug])
  const fetchMilestones = useCallback(() => api.listMilestones(`${org}/${slug}`, 'open'), [slug])
  const fetchIssues = useCallback(
    () =>
      api.listIssues(`${org}/${slug}`, {
        status: status || undefined,
        q: q.trim() || undefined,
        author: view === 'created' ? 'me' : author || undefined,
        assignee: view === 'assigned' ? 'me' : assignee || undefined,
        mentioned: view === 'mentioned' ? 'me' : undefined,
        label: label || undefined,
        milestone: milestone ? Number(milestone) : undefined,
        sort,
      }),
    [slug, status, q, view, author, assignee, label, milestone, sort],
  )
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: labelData } = usePollingData(fetchLabels, 30_000)
  const { data: msData } = usePollingData(fetchMilestones, 30_000)
  const { data, loading, error } = usePollingData(fetchIssues, 15_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.reporter)
  const authors = useMemo(() => {
    const names = new Set((project?.members ?? []).map((m) => m.username))
    return [...names]
  }, [project])

  return (
    <div className="flex flex-col gap-6 lg:flex-row">
      <XgitTrackerNav org={org} slug={slug} active={view} />
      <div className="min-w-0 flex-1">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-display text-xl font-semibold">All issues</h2>
          {canCreate ? (
            <Button asChild className="btn-glow">
              <Link to={xgitPath(`${org}/${slug}/issues/new`)}>New issue</Link>
            </Button>
          ) : null}
        </div>
        <Input
          className="field-glass mb-3 h-9 font-mono text-xs"
          value={q}
          onChange={(e) => setFilter('q', e.target.value)}
          placeholder={issueQueryHint(view, status)}
          aria-label="Filtrar issues"
        />
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <div className="flex flex-wrap items-center gap-2 border-b border-border/60 px-3 py-2">
            <Button type="button" size="sm" variant={status === 'open' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'open')}>
              Open {data?.open_count ?? 0}
            </Button>
            <Button type="button" size="sm" variant={status === 'closed' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'closed')}>
              Closed {data?.closed_count ?? 0}
            </Button>
            <div className="ml-auto flex flex-wrap gap-1">
              <FilterMenu
                label="Author"
                value={author}
                items={authors.map((name) => ({ value: name, label: name }))}
                onChange={(v) => setFilter('author', v)}
              />
              <FilterMenu
                label="Labels"
                value={label}
                items={(labelData?.items ?? []).map((name) => ({ value: name, label: name }))}
                onChange={(v) => setFilter('label', v)}
              />
              <FilterMenu
                label="Milestones"
                value={milestone ?? ''}
                items={(msData?.items ?? []).map((m) => ({ value: String(m.number), label: m.title }))}
                onChange={(v) => setFilter('milestone', v)}
              />
              <FilterMenu
                label="Assignees"
                value={assignee}
                items={authors.map((name) => ({ value: name, label: name }))}
                onChange={(v) => setFilter('assignee', v)}
              />
              <FilterMenu
                label="Sort"
                value={sort}
                allowEmpty={false}
                items={[
                  { value: 'newest', label: 'Newest' },
                  { value: 'oldest', label: 'Oldest' },
                  { value: 'updated', label: 'Recently updated' },
                ]}
                onChange={(v) => setFilter('sort', v)}
              />
            </div>
          </div>
          {loading || !data ? (
            error ? <p className="p-5 text-sm text-destructive">{error}</p> : <p className="p-5 text-sm text-muted-foreground">Carregando…</p>
          ) : (data.items ?? []).length === 0 ? (
            <div className="px-4 py-16 text-center">
              <p className="text-sm font-medium">No results</p>
              <p className="mt-1 text-xs text-muted-foreground">Try adjusting your search filters</p>
            </div>
          ) : (
            <ul className="divide-y divide-border/60">
              {data.items.map((it) => (
                <li key={it.number}>
                  <Link
                    to={xgitPath(`${org}/${slug}/issues/${it.number}`)}
                    className="flex flex-wrap items-start justify-between gap-3 px-4 py-3 hover:bg-muted/20"
                  >
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">
                        {it.title} <span className="text-muted-foreground">#{it.number}</span>
                      </p>
                      <p className="mt-0.5 text-xs text-muted-foreground">
                        {it.author} · {formatRelativeTime(it.created_at)}
                        {it.assignees.length > 0 ? ` · ${it.assignees.join(', ')}` : ''}
                        {it.milestone_title ? ` · ${it.milestone_title}` : ''}
                      </p>
                      {it.labels.length > 0 ? (
                        <div className="mt-1 flex flex-wrap gap-1">
                          {it.labels.map((lb) => (
                            <Badge key={lb} variant="outline">
                              {lb}
                            </Badge>
                          ))}
                        </div>
                      ) : null}
                    </div>
                    <Badge variant={it.status === 'open' ? 'default' : 'outline'}>
                      {it.status === 'open' ? 'Open' : 'Closed'}
                    </Badge>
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

function FilterMenu({
  label,
  value,
  items,
  onChange,
  allowEmpty = true,
}: {
  label: string
  value: string
  items: { value: string; label: string }[]
  onChange: (v: string) => void
  allowEmpty?: boolean
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" size="sm" variant="ghost" className="text-muted-foreground">
          {label}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {allowEmpty ? (
          <DropdownMenuItem onClick={() => onChange('')}>Qualquer</DropdownMenuItem>
        ) : null}
        {items.map((it) => (
          <DropdownMenuItem key={it.value} onClick={() => onChange(it.value)}>
            {it.value === value ? '✓ ' : ''}
            {it.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function XgitIssuePage() {
  const { org = '', slug = '', n = '' } = useParams()
  const number = Number(n)
  const fetchIssue = useCallback(() => api.getIssue(`${org}/${slug}`, number), [slug, number])
  const { data, loading, error, reload } = usePollingData(fetchIssue, 15_000)
  const [busy, setBusy] = useState(false)

  if (!Number.isFinite(number) || number < 1) {
    return <p className="text-sm text-destructive">Issue inválida.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  async function setStatus(status: IssueStatus) {
    setBusy(true)
    try {
      await api.patchIssue(`${org}/${slug}`, number, { status })
      toast.success(status === 'closed' ? 'Issue fechada' : 'Issue reaberta')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na ação')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_240px]">
      <div className="flex flex-col gap-4">
        <p className="text-sm text-muted-foreground">
          <Link to={xgitPath(`${org}/${slug}/issues`)} className="hover:underline">
            Issues
          </Link>
          <span className="px-1.5">/</span>
          <span className="text-foreground">#{data.number}</span>
        </p>
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="font-display text-xl font-semibold">{data.title}</h2>
          <Badge variant={data.status === 'open' ? 'default' : 'outline'}>
            {data.status === 'open' ? 'Open' : 'Closed'}
          </Badge>
        </div>
        <p className="text-sm text-muted-foreground">
          {data.author} abriu {formatRelativeTime(data.created_at)}
          {data.closed_by ? ` · fechada por ${data.closed_by}` : ''}
        </p>
        <div className="watch-complication rounded-[18px] p-5">
          {data.body ? (
            <MarkdownPreview text={data.body} />
          ) : (
            <p className="text-sm text-muted-foreground">Sem descrição.</p>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          <Button type="button" onClick={() => openChat({ dmId: data.thread_id, title: `#${data.number} ${data.title}` })}>
            Discutir no XCHAT
          </Button>
          {data.can_close ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => void setStatus('closed')}>
              Fechar
            </Button>
          ) : null}
          {data.can_reopen ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => void setStatus('open')}>
              Reabrir
            </Button>
          ) : null}
        </div>
      </div>
      <aside className="flex flex-col gap-4 text-sm">
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Development</p>
          {data.linked_merge_requests?.length ? (
            <ul className="flex flex-col gap-2">
              {data.linked_merge_requests.map((mr) => (
                <li key={mr.number}>
                  <Link
                    to={xgitPath(`${org}/${slug}/pulls/${mr.number}`)}
                    className="text-primary hover:underline"
                  >
                    PR #{mr.number} {mr.title}
                  </Link>
                  <p className="text-xs text-muted-foreground">
                    <Link to={xgitPath(`${org}/${slug}/tree/${mr.source_branch}`)} className="hover:underline">
                      {mr.source_branch}
                    </Link>
                    {' → '}
                    {mr.target_branch}
                    {' · '}
                    {mr.status}
                    {mr.draft ? ' · draft' : ''}
                  </p>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">Nenhum — use <code className="text-xs">Closes #{data.number}</code> na descrição do PR</p>
          )}
        </div>
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Sub-issues</p>
          {data.parent_id ? (
            <p className="mb-2 text-muted-foreground">
              Pai:{' '}
              <Link to={xgitPath(`${org}/${slug}/issues/${data.parent_id}`)} className="text-primary hover:underline">
                #{data.parent_id} {data.parent_title}
              </Link>
            </p>
          ) : null}
          {data.sub_issues?.length ? (
            <ul className="mb-2 flex flex-col gap-1">
              {data.sub_issues.map((sub) => (
                <li key={sub.number}>
                  <Link to={xgitPath(`${org}/${slug}/issues/${sub.number}`)} className="text-primary hover:underline">
                    #{sub.number} {sub.title}
                  </Link>
                  <span className="text-muted-foreground"> · {sub.status}</span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="mb-2 text-muted-foreground">Nenhuma</p>
          )}
          <Link
            to={xgitPath(`${org}/${slug}/issues/new?parent=${data.number}`)}
            className="text-xs text-primary hover:underline"
          >
            Create sub-issue
          </Link>
        </div>
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Labels</p>
          {data.labels.length === 0 ? (
            <p className="text-muted-foreground">Nenhuma</p>
          ) : (
            <div className="flex flex-wrap gap-1">
              {data.labels.map((lb) => (
                <Badge key={lb} variant="outline">
                  {lb}
                </Badge>
              ))}
            </div>
          )}
        </div>
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Assignees</p>
          {data.assignees.length === 0 ? (
            <p className="text-muted-foreground">Ninguém</p>
          ) : (
            <ul className="flex flex-col gap-1">
              {data.assignees.map((name) => (
                <li key={name}>{name}</li>
              ))}
            </ul>
          )}
        </div>
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Milestone</p>
          {data.milestone_title ? (
            <p>{data.milestone_title}</p>
          ) : (
            <p className="text-muted-foreground">Nenhum</p>
          )}
        </div>
      </aside>
    </div>
  )
}

function prQueryHint(status: 'open' | 'closed' | 'merged' | '') {
  const parts = ['is:pr']
  if (status === 'open') parts.push('is:open')
  if (status === 'closed') parts.push('is:closed')
  if (status === 'merged') parts.push('is:merged')
  return parts.join(' ')
}

export function XgitPullsPage() {
  const { org = '', slug = '' } = useParams()
  const { user } = useAuth()
  const [params, setParams] = useSearchParams()
  const status = (params.get('status') as 'open' | 'closed' | 'merged' | null) ?? 'open'
  const q = params.get('q') ?? ''
  const author = params.get('author') ?? ''
  const assignee = params.get('assignee') ?? ''
  const reviewer = params.get('reviewer') ?? ''
  const label = params.get('label') ?? ''
  const sort = (params.get('sort') as 'newest' | 'oldest' | 'updated' | null) ?? 'newest'
  const draftOnly = params.get('draft') === 'true'

  const setFilter = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next, { replace: true })
  }

  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchLabels = useCallback(() => api.listIssueLabels(`${org}/${slug}`), [org, slug])
  const fetchMRs = useCallback(
    () =>
      api.listMergeRequests(`${org}/${slug}`, {
        status: status || undefined,
        q: q.trim() || undefined,
        author: author || undefined,
        assignee: assignee || undefined,
        reviewer: reviewer || undefined,
        label: label || undefined,
        draft: draftOnly || undefined,
        sort,
      }),
    [org, slug, status, q, author, assignee, reviewer, label, draftOnly, sort],
  )
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: labelData } = usePollingData(fetchLabels, 30_000)
  const { data, loading, error } = usePollingData(fetchMRs, 15_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.developer)
  const members = useMemo(() => [...new Set((project?.members ?? []).map((m) => m.username))], [project])

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-display text-xl font-semibold">Pull requests</h2>
        {canCreate ? (
          <Button type="button" size="sm" asChild>
            <Link to={xgitPath(`${org}/${slug}/compare`)}>New pull request</Link>
          </Button>
        ) : null}
      </div>
      <Input
        className="field-glass h-9 font-mono text-xs"
        value={q}
        onChange={(e) => setFilter('q', e.target.value)}
        placeholder={prQueryHint(status)}
        aria-label="Filtrar pull requests"
      />
      <div className="watch-complication overflow-hidden rounded-[18px]">
        <div className="flex flex-wrap items-center gap-2 border-b border-border/60 px-3 py-2">
          <Button type="button" size="sm" variant={status === 'open' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'open')}>
            Open {data?.open_count ?? 0}
          </Button>
          <Button type="button" size="sm" variant={status === 'closed' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'closed')}>
            Closed {data?.closed_count ?? 0}
          </Button>
          <Button type="button" size="sm" variant={status === 'merged' ? 'default' : 'ghost'} onClick={() => setFilter('status', 'merged')}>
            Merged {data?.merged_count ?? 0}
          </Button>
          <div className="ml-auto flex flex-wrap gap-1">
            <FilterMenu label="Author" value={author} items={members.map((name) => ({ value: name, label: name }))} onChange={(v) => setFilter('author', v)} />
            <FilterMenu label="Labels" value={label} items={(labelData?.items ?? []).map((name) => ({ value: name, label: name }))} onChange={(v) => setFilter('label', v)} />
            <FilterMenu label="Assignees" value={assignee} items={members.map((name) => ({ value: name, label: name }))} onChange={(v) => setFilter('assignee', v)} />
            <FilterMenu label="Reviews" value={reviewer} items={members.map((name) => ({ value: name, label: name }))} onChange={(v) => setFilter('reviewer', v)} />
            <FilterMenu
              label="Sort"
              value={sort}
              allowEmpty={false}
              items={[
                { value: 'newest', label: 'Newest' },
                { value: 'oldest', label: 'Oldest' },
                { value: 'updated', label: 'Recently updated' },
              ]}
              onChange={(v) => setFilter('sort', v)}
            />
            <Button type="button" size="sm" variant={draftOnly ? 'default' : 'ghost'} onClick={() => setFilter('draft', draftOnly ? '' : 'true')}>
              Drafts
            </Button>
          </div>
        </div>
        {loading || !data ? (
          error ? <p className="p-5 text-sm text-destructive">{error}</p> : <p className="p-5 text-sm text-muted-foreground">Carregando…</p>
        ) : (data.items ?? []).length === 0 ? (
          <div className="px-4 py-16 text-center">
            <p className="text-sm font-medium">No results</p>
            <p className="mt-1 text-xs text-muted-foreground">Try adjusting your search filters</p>
          </div>
        ) : (
          <ul className="divide-y divide-border/60">
            {data.items.map((mr) => (
              <li key={mr.number}>
                <Link
                  to={xgitPath(`${org}/${slug}/pulls/${mr.number}`)}
                  className="flex flex-wrap items-start justify-between gap-3 px-4 py-3 hover:bg-muted/20"
                >
                  <div className="min-w-0 flex min-w-0 flex-1 items-start gap-2">
                    {mr.checks_status && mr.checks_status !== 'none' ? (
                      <CiRunStatusIcon status={mr.checks_status === 'pending' ? 'running' : mr.checks_status} className="mt-0.5" />
                    ) : null}
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">
                        {mr.title} <span className="text-muted-foreground">#{mr.number}</span>
                        {mr.draft ? (
                          <Badge variant="outline" className="ml-2">
                            Draft
                          </Badge>
                        ) : null}
                      </p>
                      <p className="mt-0.5 font-mono text-xs text-muted-foreground">
                        {mr.source_branch} → {mr.target_branch} · {mr.author} · {formatRelativeTime(mr.created_at)}
                      </p>
                      {mr.labels?.length ? (
                        <div className="mt-1 flex flex-wrap gap-1">
                          {mr.labels.map((lb) => (
                            <Badge key={lb} variant="outline">
                              {lb}
                            </Badge>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  </div>
                  <Badge variant={mr.status === 'merged' ? 'secondary' : mr.status === 'closed' ? 'outline' : 'default'}>
                    {mr.status === 'open' ? 'Open' : mr.status === 'merged' ? 'Merged' : 'Closed'}
                  </Badge>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}

export { XgitPullsPage as XgitMrsPage }

