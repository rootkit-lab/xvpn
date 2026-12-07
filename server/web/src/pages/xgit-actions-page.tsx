import { useCallback, useMemo } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { CirclePlus, GitBranch, Play, Server } from 'lucide-react'
import { toast } from 'sonner'
import { api, type CiJob, type CiWorkflow } from '@/lib/api'
import { formatCompactDuration, formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { isXgitAdminHost, xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { PaginationBar } from '@/components/pagination'
import { cn } from '@/lib/utils'
import { CiRunStatusIcon, ciEventLabel } from '@/pages/ci-job-page'
import { ProjectServicesCard } from '@/pages/project-detail-page'

const RUNS_PER_PAGE = 25

const STATUS_FILTERS = [
  { id: '', label: 'All' },
  { id: 'in_progress', label: 'In progress' },
  { id: 'failed', label: 'Failed' },
  { id: 'success', label: 'Success' },
] as const

const EVENT_FILTERS = [
  { id: '', label: 'Any event' },
  { id: 'push', label: 'Push' },
  { id: 'pull_request', label: 'Pull request' },
  { id: 'workflow_dispatch', label: 'workflow_dispatch' },
] as const

export function XgitActionsPage() {
  const { org = '', slug = '' } = useParams()
  const [search, setSearch] = useSearchParams()
  const workflow = search.get('workflow') || ''
  const section = search.get('view') || 'runs'
  const status = search.get('status') || ''
  const branch = search.get('branch') || ''
  const event = search.get('event') || ''
  const page = Math.max(1, Number(search.get('page') || '1') || 1)

  const sharedFilter = useMemo(
    () => ({
      workflow: workflow || undefined,
      branch: branch || undefined,
      event: event || undefined,
    }),
    [workflow, branch, event],
  )

  const fetchRunning = useCallback(() => {
    if (status === 'in_progress') {
      return Promise.resolve({ items: [], total: 0, page: 1, per_page: RUNS_PER_PAGE, workflows: [] as CiWorkflow[] })
    }
    return api.listCiJobs(`${org}/${slug}`, {
      ...sharedFilter,
      status: 'in_progress',
      per_page: 100,
      page: 1,
    })
  }, [org, slug, sharedFilter, status])

  const fetchJobs = useCallback(
    () =>
      api.listCiJobs(`${org}/${slug}`, {
        ...sharedFilter,
        status: status || undefined,
        page,
        per_page: RUNS_PER_PAGE,
        exclude_in_progress: status !== 'in_progress',
      }),
    [org, slug, sharedFilter, status, page],
  )

  const { data: runningData } = usePollingData(fetchRunning, 8_000)
  const { data, loading, error } = usePollingData(fetchJobs, 8_000)
  const workflows = data?.workflows ?? runningData?.workflows ?? [{ name: 'ci', path: '.xvpn-ci.sh' }]
  const items = data?.items ?? []
  const total = data?.total ?? 0
  const running = status === 'in_progress' ? items : (runningData?.items ?? [])

  const filterKeys = new Set(['workflow', 'status', 'branch', 'event', 'view'])

  function patchSearch(patch: Record<string, string | null>) {
    const next = new URLSearchParams(search)
    if (Object.keys(patch).some((k) => filterKeys.has(k))) {
      next.delete('page')
    }
    for (const [k, v] of Object.entries(patch)) {
      if (v == null || v === '') next.delete(k)
      else next.set(k, v)
    }
    setSearch(next)
  }

  if (loading && !data) {
    return error ? (
      <p className="text-sm text-destructive">{error}</p>
    ) : (
      <div className="grid gap-6 lg:grid-cols-[220px_1fr]">
        <div className="flex flex-col gap-2">
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-6 w-3/4" />
          <Skeleton className="h-6 w-2/3" />
          <Skeleton className="h-6 w-1/2" />
        </div>
        <div className="flex flex-col gap-3">
          <Skeleton className="h-8 w-48" />
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
        </div>
      </div>
    )
  }

  return (
    <div className="grid gap-6 lg:grid-cols-[220px_1fr]">
      <aside className="flex flex-col gap-4 text-sm">
        <Button type="button" variant="outline" size="sm" className="justify-start gap-2" asChild>
          <Link to={xgitPath(`${org}/${slug}/actions/new`)}>
            <CirclePlus className="size-3.5" />
            New workflow
          </Link>
        </Button>
        <div>
          <p className="hud-label px-2 text-muted-foreground/70">Workflows</p>
          <button
            type="button"
            className={cn(
              'mt-1 flex w-full rounded-md px-2 py-1.5 text-left',
              !workflow ? 'bg-muted/50 text-foreground' : 'text-muted-foreground hover:text-foreground',
            )}
            onClick={() => patchSearch({ workflow: null })}
          >
            All workflows
          </button>
          {workflows.map((wf) => (
            <WorkflowLink
              key={wf.name}
              workflow={wf}
              active={workflow === wf.name}
              org={org}
              slug={slug}
              onSelect={() => patchSearch({ workflow: wf.name })}
            />
          ))}
        </div>
        <div>
          <p className="hud-label px-2 text-muted-foreground/70">Management</p>
          <button
            type="button"
            className={cn(
              'mt-1 flex w-full rounded-md px-2 py-1.5 text-left',
              section === 'runners' ? 'bg-muted/50 text-foreground' : 'text-muted-foreground hover:text-foreground',
            )}
            onClick={() => patchSearch({ view: 'runners' })}
          >
            Runners
          </button>
          <button
            type="button"
            className={cn(
              'flex w-full rounded-md px-2 py-1.5 text-left',
              section === 'services' ? 'bg-muted/50 text-foreground' : 'text-muted-foreground hover:text-foreground',
            )}
            onClick={() => patchSearch({ view: 'services' })}
          >
            Services
          </button>
        </div>
      </aside>

      <div className="min-w-0">
        {section === 'runners' ? (
          <RunnersPanel org={org} slug={slug} />
        ) : section === 'services' ? (
          <ProjectServicesCard org={org} slug={slug} />
        ) : (
          <RunsPanel
            org={org}
            slug={slug}
            workflow={workflow}
            items={items}
            running={running}
            total={total}
            page={page}
            perPage={RUNS_PER_PAGE}
            status={status}
            branch={branch}
            event={event}
            onFilter={patchSearch}
          />
        )}
      </div>
    </div>
  )
}

function WorkflowLink({
  workflow,
  active,
  org,
  slug,
  onSelect,
}: {
  workflow: CiWorkflow
  active: boolean
  org: string
  slug: string
  onSelect: () => void
}) {
  async function dispatch() {
    try {
      await api.dispatchWorkflow(`${org}/${slug}`, workflow.name)
      toast.success(`Workflow ${workflow.name} enfileirado`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Falha ao executar workflow')
    }
  }

  return (
    <div className="mt-1 flex items-center gap-1">
      <button
        type="button"
        className={cn(
          'min-w-0 flex-1 rounded-md px-2 py-1.5 text-left font-mono text-xs',
          active ? 'bg-muted/50 text-foreground' : 'text-muted-foreground hover:text-foreground',
        )}
        onClick={onSelect}
      >
        {workflow.name}
      </button>
      {workflow.path.endsWith('.yml') || workflow.path.endsWith('.yaml') ? (
        <Button type="button" variant="ghost" size="icon" className="size-7" onClick={dispatch} title={`Executar ${workflow.name}`}>
          <Play className="size-3.5" />
          <span className="sr-only">Executar {workflow.name}</span>
        </Button>
      ) : null}
    </div>
  )
}

function RunsPanel({
  org,
  slug,
  workflow,
  items,
  running,
  total,
  page,
  perPage,
  status,
  branch,
  event,
  onFilter,
}: {
  org: string
  slug: string
  workflow: string
  items: CiJob[]
  running: CiJob[]
  total: number
  page: number
  perPage: number
  status: string
  branch: string
  event: string
  onFilter: (patch: Record<string, string | null>) => void
}) {
  return (
    <div className="flex flex-col gap-4">
      <div>
        <h2 className="font-display text-lg">{workflow || 'All workflows'}</h2>
        <p className="text-sm text-muted-foreground">
          {total} {total === 1 ? 'workflow run' : 'workflow runs'}
          {running.length > 0 && status !== 'in_progress' ? ` · ${running.length} em execução` : ''}
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {STATUS_FILTERS.map((f) => (
          <button
            key={f.id || 'all'}
            type="button"
            className={cn(
              'rounded-md border px-2.5 py-1 text-xs',
              status === f.id
                ? 'border-primary/50 bg-primary/10 text-foreground'
                : 'border-border/60 text-muted-foreground hover:text-foreground',
            )}
            onClick={() => onFilter({ status: f.id || null, view: null })}
          >
            {f.label}
          </button>
        ))}
        <select
          className="field-glass h-8 rounded-md border border-border/60 bg-transparent px-2 text-xs"
          value={event}
          onChange={(e) => onFilter({ event: e.target.value || null, view: null })}
        >
          {EVENT_FILTERS.map((f) => (
            <option key={f.id || 'any'} value={f.id}>
              {f.label}
            </option>
          ))}
        </select>
        <Input
          className="field-glass h-8 max-w-[10rem] text-xs"
          placeholder="Branch"
          value={branch}
          onChange={(e) => onFilter({ branch: e.target.value.trim() || null, view: null })}
        />
      </div>

      {running.length > 0 && status !== 'in_progress' ? (
        <section className="flex flex-col gap-2">
          <h3 className="hud-label text-muted-foreground/70">Running now</h3>
          <ul className="watch-complication divide-y divide-border/50 overflow-hidden rounded-[18px]">
            {running.map((job) => (
              <RunRow key={job.number} org={org} slug={slug} job={job} compact />
            ))}
          </ul>
        </section>
      ) : null}

      {total === 0 && running.length === 0 ? (
        <div className="watch-complication rounded-[18px] p-8 text-center">
          <p className="font-medium">No workflow runs</p>
          <p className="mt-1 text-sm text-muted-foreground">
            Push ou abra um pull request. O workflow <code className="font-mono text-xs">ci</code> vive em{' '}
            <code className="font-mono text-xs">.xvpn-ci.sh</code>.
          </p>
        </div>
      ) : items.length > 0 ? (
        <>
          <ul className="watch-complication divide-y divide-border/50 overflow-hidden rounded-[18px]">
            {items.map((job) => (
              <RunRow key={job.number} org={org} slug={slug} job={job} compact />
            ))}
          </ul>
          <PaginationBar
            page={page}
            perPage={perPage}
            total={total}
            onPageChange={(nextPage) => onFilter({ page: String(nextPage) })}
          />
        </>
      ) : running.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nenhum run com estes filtros.</p>
      ) : null}
    </div>
  )
}

function RunRow({ org, slug, job, compact }: { org: string; slug: string; job: CiJob; compact?: boolean }) {
  const firstJob = job.jobs?.[0]?.name || job.graph?.jobs?.[0]?.name
  const to = firstJob
    ? xgitPath(`${org}/${slug}/actions/${job.number}?job=${encodeURIComponent(firstJob)}`)
    : xgitPath(`${org}/${slug}/actions/${job.number}`)

  return (
    <li>
      <Link
        to={to}
        className={cn('flex items-center gap-3 hover:bg-muted/30', compact ? 'px-3 py-2' : 'px-4 py-3')}
      >
        <CiRunStatusIcon status={job.status} className="shrink-0" />
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium leading-tight">{job.title || `ci #${job.number}`}</p>
          <p className="truncate text-[11px] text-muted-foreground">
            {job.workflow || 'ci'} #{job.number} · {ciEventLabel(job)}
            {job.actor ? ` · ${job.actor}` : ''}
          </p>
        </div>
        <div className="hidden shrink-0 items-center gap-3 text-[11px] text-muted-foreground sm:flex">
          <span className="inline-flex items-center gap-1 font-mono">
            <GitBranch className="size-3" />
            {job.branch || job.ref.replace('refs/heads/', '')}
          </span>
          <span>{formatRelativeTime(job.created_at)}</span>
          <span className="w-12 text-right">{job.duration_ms != null ? formatCompactDuration(job.duration_ms) : '—'}</span>
        </div>
      </Link>
    </li>
  )
}

function RunnersPanel({ org, slug }: { org: string; slug: string }) {
  const fetchRunners = useCallback(() => api.listProjectRunners(`${org}/${slug}`), [org, slug])
  const { data, loading, error } = usePollingData(fetchRunners, 15_000)
  const items = data?.items ?? []
  const admin = isXgitAdminHost()

  if (loading && !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-32 w-full" />
  }

  return (
    <div className="flex flex-col gap-3">
      <div>
        <h2 className="font-display text-lg">Runners</h2>
        <p className="text-sm text-muted-foreground">
          Peers <code className="font-mono text-xs">role=runner</code> da malha. A execução não roda no xvpn-server.
        </p>
      </div>
      {items.length === 0 ? (
        <div className="watch-complication rounded-[18px] p-8 text-center">
          <Server className="mx-auto size-6 text-muted-foreground" />
          <p className="mt-2 font-medium">No runners</p>
          <p className="mt-1 text-sm text-muted-foreground">
            {admin ? (
              <Link to="/admin/servers" className="text-primary hover:underline">
                Compute → Servidores
              </Link>
            ) : (
              'Peça a um admin para marcar um peer como runner.'
            )}
          </p>
        </div>
      ) : (
        <ul className="watch-complication divide-y divide-border/50 overflow-hidden rounded-[18px]">
          {items.map((r) => (
            <li key={r.hostname} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
              <div>
                <p className="font-medium">{r.hostname}</p>
                <p className="text-xs text-muted-foreground">
                  {r.name}
                  {r.wg_ip ? ` · ${r.wg_ip}` : ''}
                  {r.labels?.length ? ` · ${r.labels.join(', ')}` : ''}
                </p>
              </div>
              <span className="text-xs text-muted-foreground">{r.status}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
