import { useCallback, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  AlertTriangle,
  CheckCircle2,
  Circle,
  CircleSlash,
  LoaderCircle,
  MinusCircle,
  RotateCw,
  XCircle,
} from 'lucide-react'
import { api, ApiError, type CiAnnotation, type CiJob, type CiJobStatus } from '@/lib/api'
import { formatCompactDuration, formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { xgitPath, xgitReposPath } from '@/lib/xgit'
import { cn } from '@/lib/utils'

const STATUS_LABEL: Record<string, string> = {
  awaiting_approval: 'Action required',
  pending: 'Queued',
  running: 'In progress',
  success: 'Success',
  failed: 'Failed',
  canceled: 'Canceled',
  skipped: 'Skipped',
}

export function ciEventLabel(job: Pick<CiJob, 'event' | 'trigger' | 'merge_request_number' | 'sha'>): string {
  if (job.event === 'pull_request' || job.trigger === 'mr') {
    return job.merge_request_number
      ? `Pull request #${job.merge_request_number}`
      : 'Pull request'
  }
  const short = job.sha ? job.sha.slice(0, 7) : ''
  return short ? `Commit ${short} pushed` : 'Push'
}

export function CiRunStatusIcon({ status, className }: { status: CiJobStatus | string; className?: string }) {
  const cls = cn('size-4 shrink-0', className)
  switch (status) {
    case 'success':
      return <CheckCircle2 className={cn(cls, 'text-[var(--safe)]')} aria-label="Success" />
    case 'failed':
      return <XCircle className={cn(cls, 'text-destructive')} aria-label="Failed" />
    case 'canceled':
      return <CircleSlash className={cn(cls, 'text-muted-foreground')} aria-label="Canceled" />
    case 'skipped':
      return <MinusCircle className={cn(cls, 'text-muted-foreground')} aria-label="Skipped" />
    case 'running':
      return <LoaderCircle className={cn(cls, 'animate-spin text-primary')} aria-label="In progress" />
    case 'awaiting_approval':
      return <AlertTriangle className={cn(cls, 'text-[var(--warning,var(--primary))]')} aria-label="Action required" />
    default:
      return <Circle className={cn(cls, 'text-muted-foreground')} aria-label="Queued" />
  }
}

export function CiJobStatusBadge({ status }: { status: CiJobStatus | string }) {
  const variant = status === 'success' ? 'secondary' : status === 'failed' ? 'destructive' : 'outline'
  return <Badge variant={variant}>{STATUS_LABEL[status] || status}</Badge>
}

function parseLogAnnotationsFallback(log: string): CiAnnotation[] {
  if (!log.trim()) return []
  const out: CiAnnotation[] = []
  const cmd = /^::(error|warning|notice)(?:\s+([^:]*))?::(.*)$/gm
  let m: RegExpExecArray | null
  while ((m = cmd.exec(log))) {
    out.push({ level: m[1], message: m[3].trim(), path: /file=([^,\s]+)/.exec(m[2] || '')?.[1] })
  }
  if (/Process completed with exit code [1-9]/i.test(log)) {
    out.push({ level: 'error', message: 'Process completed with a non-zero exit code' })
  }
  return out
}

export function CiJobPage() {
  const { org = '', slug = '', n = '' } = useParams()
  const navigate = useNavigate()
  const number = Number(n)
  const fetchJob = useCallback(() => api.getCiJob(`${org}/${slug}`, number), [org, slug, number])
  const fetchLog = useCallback(() => api.getCiJobLog(`${org}/${slug}`, number).catch(() => ''), [org, slug, number])
  const { data, loading, error, reload } = usePollingData(fetchJob, 8_000)
  const { data: log } = usePollingData(fetchLog, 8_000)
  const [busy, setBusy] = useState(false)
  const [selectedJob, setSelectedJob] = useState<string | null>(null)

  const annotations = useMemo(() => {
    if (data?.annotations?.length) return data.annotations
    return parseLogAnnotationsFallback(log || '')
  }, [data?.annotations, log])

  const graphJobs = data?.graph?.jobs?.length ? data.graph.jobs : data?.jobs || []

  if (!Number.isFinite(number) || number < 1) {
    return <p className="text-sm text-destructive">Job inválido.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  async function act(kind: 'cancel' | 'approve' | 'rerun') {
    setBusy(true)
    try {
      if (kind === 'cancel') {
        await api.cancelCiJob(`${org}/${slug}`, number)
        toast.success('Run cancelado')
        reload()
      } else if (kind === 'approve') {
        await api.approveCiJob(`${org}/${slug}`, number)
        toast.success('Workflow aprovado')
        reload()
      } else {
        const next = await api.rerunCiJob(`${org}/${slug}`, number)
        toast.success(`Re-run #${next.number}`)
        navigate(xgitPath(`${org}/${slug}/actions/${next.number}`))
      }
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na ação')
    } finally {
      setBusy(false)
    }
  }

  const waiting = data.status === 'awaiting_approval'
  const errCount = annotations.filter((a) => a.level === 'error').length
  const warnCount = annotations.filter((a) => a.level === 'warning').length

  return (
    <div className="flex flex-col gap-6">
      <p className="text-sm text-muted-foreground">
        <Link to={xgitReposPath()} className="hover:underline">
          XGIT
        </Link>
        <span className="px-1.5">/</span>
        <Link to={xgitPath(`${org}/${slug}`)} className="hover:underline">
          {slug}
        </Link>
        <span className="px-1.5">/</span>
        <Link to={xgitPath(`${org}/${slug}/actions`)} className="hover:underline">
          Actions
        </Link>
        <span className="px-1.5">/</span>
        <span className="text-foreground">#{data.number}</span>
      </p>

      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 items-start gap-3">
          <CiRunStatusIcon status={data.status} className="mt-1 size-5" />
          <div className="min-w-0">
            <h1 className="font-display text-xl leading-tight">
              {data.title || `ci #${data.number}`}{' '}
              <span className="text-muted-foreground">#{data.number}</span>
            </h1>
            <p className="mt-1 text-sm text-muted-foreground">
              Triggered via {ciEventLabel(data).toLowerCase()}
              {data.created_at ? ` ${formatRelativeTime(data.created_at)}` : ''}
              {data.actor ? ` · ${data.actor}` : ''}
              {data.branch ? (
                <>
                  {' · '}
                  <code className="font-mono text-xs">{data.branch}</code>
                </>
              ) : null}
            </p>
            {data.graph?.concurrency?.group ? (
              <p className="mt-1 text-xs text-muted-foreground">
                Concurrency: <code className="font-mono">{data.graph.concurrency.group}</code>
                {data.graph.concurrency.cancel_in_progress ? ' · cancel-in-progress' : ''}
              </p>
            ) : null}
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {data.can_rerun ? (
            <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void act('rerun')}>
              <RotateCw className="size-3.5" />
              Re-run all jobs
            </Button>
          ) : null}
          {data.can_cancel ? (
            <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void act('cancel')}>
              Cancel
            </Button>
          ) : null}
        </div>
      </div>

      {waiting ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-[18px] border border-[var(--warning,var(--primary))]/40 bg-[var(--warning,var(--primary))]/10 px-4 py-3">
          <p className="text-sm">
            This workflow is <strong>awaiting approval</strong>
            {data.merge_request_number ? (
              <>
                {' '}
                from a maintainer in{' '}
                <Link to={xgitPath(`${org}/${slug}/pulls/${data.merge_request_number}`)} className="text-primary hover:underline">
                  #{data.merge_request_number}
                </Link>
                .
              </>
            ) : (
              ' from a maintainer.'
            )}
          </p>
          {data.can_approve ? (
            <Button type="button" className="btn-glow" disabled={busy} onClick={() => void act('approve')}>
              Approve and run
            </Button>
          ) : (
            <span className="text-xs text-muted-foreground">Maintainer+ aprova</span>
          )}
        </div>
      ) : null}

      <dl className="grid gap-3 text-sm sm:grid-cols-3">
        <div className="watch-complication rounded-[18px] px-4 py-3">
          <dt className="hud-label text-muted-foreground/70">Status</dt>
          <dd className="mt-1 flex items-center gap-2">
            <CiJobStatusBadge status={data.status} />
          </dd>
        </div>
        <div className="watch-complication rounded-[18px] px-4 py-3">
          <dt className="hud-label text-muted-foreground/70">Total duration</dt>
          <dd className="mt-1">{data.duration_ms != null ? formatCompactDuration(data.duration_ms) : '—'}</dd>
        </div>
        <div className="watch-complication rounded-[18px] px-4 py-3">
          <dt className="hud-label text-muted-foreground/70">Artifacts</dt>
          <dd className="mt-1">
            {data.has_artifact ? (
              <Button type="button" variant="outline" size="sm" onClick={() => void api.downloadCiArtifact(`${org}/${slug}`, number)}>
                Download
              </Button>
            ) : (
              '—'
            )}
          </dd>
        </div>
      </dl>

      <div className="grid gap-6 lg:grid-cols-[220px_1fr]">
        <aside className="text-sm">
          <p className="hud-label px-2 text-muted-foreground/70">Run details</p>
          <p className="mt-1 rounded-md bg-muted/40 px-2 py-1.5">Summary</p>
          <p className="mt-3 hud-label px-2 text-muted-foreground/70">All jobs</p>
          <ul className="mt-1 flex flex-col gap-0.5">
            {graphJobs.map((step) => (
              <li key={step.name}>
                <button
                  type="button"
                  className={cn(
                    'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-muted/40',
                    selectedJob === step.name && 'bg-muted/40',
                  )}
                  onClick={() => setSelectedJob(step.name)}
                >
                  <CiRunStatusIcon status={step.status} className="size-3.5" />
                  <span className="truncate font-mono text-xs">{step.name}</span>
                </button>
              </li>
            ))}
          </ul>
        </aside>

        <div className="flex flex-col gap-4">
          <div className="watch-complication flex flex-col gap-4 rounded-[18px] p-4">
            <p className="text-xs text-muted-foreground">
              <code className="font-mono">{data.workflow || 'ci'}</code>
              {' · '}
              <span className="font-mono">on: {data.event || 'push'}</span>
              {data.runner ? ` · ${data.runner}` : waiting || data.status === 'pending' ? ' · aguardando runner' : null}
            </p>

            {/* Workflow graph */}
            <div className="overflow-x-auto">
              <div className="flex min-w-min flex-wrap items-start gap-3">
                {layoutGraphColumns(graphJobs).map((col, colIdx) => (
                  <div key={colIdx} className="flex flex-col gap-2">
                    {colIdx > 0 ? (
                      <div className="pointer-events-none absolute" aria-hidden />
                    ) : null}
                    {col.map((step) => (
                      <button
                        key={step.name}
                        type="button"
                        onClick={() => setSelectedJob(step.name)}
                        className={cn(
                          'flex min-w-[10rem] items-center gap-2 rounded-lg border border-border/70 bg-background/60 px-3 py-2 text-left text-sm shadow-sm',
                          selectedJob === step.name && 'border-primary/50',
                        )}
                      >
                        <CiRunStatusIcon status={step.status} />
                        <div className="min-w-0">
                          <p className="truncate font-medium">{step.name}</p>
                          {step.needs?.length ? (
                            <p className="truncate text-[10px] text-muted-foreground">needs: {step.needs.join(', ')}</p>
                          ) : null}
                        </div>
                      </button>
                    ))}
                  </div>
                ))}
              </div>
            </div>

            {data.error ? <p className="text-sm text-destructive">{data.error}</p> : null}
          </div>

          {/* Annotations */}
          <div className="watch-complication rounded-[18px] p-4">
            <h2 className="text-sm font-semibold">
              Annotations
              {annotations.length ? (
                <span className="ml-2 font-normal text-muted-foreground">
                  {errCount} error{errCount === 1 ? '' : 's'} and {warnCount} warning{warnCount === 1 ? '' : 's'}
                </span>
              ) : (
                <span className="ml-2 font-normal text-muted-foreground">None</span>
              )}
            </h2>
            {annotations.length ? (
              <ul className="mt-3 divide-y divide-border/50">
                {annotations.map((a, i) => (
                  <li key={i} className="flex gap-2 py-2 text-sm">
                    <CiRunStatusIcon status={a.level === 'error' ? 'failed' : a.level === 'warning' ? 'awaiting_approval' : 'pending'} />
                    <div className="min-w-0">
                      <p className="font-medium">
                        {a.path ? (
                          <code className="font-mono text-xs">
                            {a.path}
                            {a.start_line != null ? `:${a.start_line}` : ''}
                          </code>
                        ) : (
                          a.title || a.job_name || a.level
                        )}
                      </p>
                      <p className="text-muted-foreground">{a.message}</p>
                    </div>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>

          <pre className="watch-complication max-h-96 overflow-auto rounded-[18px] p-4 font-mono text-xs leading-relaxed">
            {log ||
              (waiting
                ? 'Aguardando aprovação de um maintainer…'
                : data.status === 'pending'
                  ? 'Aguardando um peer role=runner na malha…'
                  : 'Sem log ainda.')}
          </pre>
        </div>
      </div>
    </div>
  )
}

/** Colunas do workflow graph: roots → dependents (needs). */
function layoutGraphColumns(jobs: { name: string; status: string; needs?: string[] }[]) {
  if (!jobs.length) return [] as (typeof jobs)[]
  const byName = new Map(jobs.map((j) => [j.name, j]))
  const depth = new Map<string, number>()
  function depthOf(name: string, stack: Set<string>): number {
    if (depth.has(name)) return depth.get(name)!
    if (stack.has(name)) return 0
    stack.add(name)
    const j = byName.get(name)
    const needs = j?.needs || []
    const d = needs.length ? 1 + Math.max(0, ...needs.map((n) => depthOf(n, stack))) : 0
    stack.delete(name)
    depth.set(name, d)
    return d
  }
  for (const j of jobs) depthOf(j.name, new Set())
  const max = Math.max(0, ...[...depth.values()])
  const cols: (typeof jobs)[] = Array.from({ length: max + 1 }, () => [])
  for (const j of jobs) {
    cols[depth.get(j.name) || 0].push(j)
  }
  return cols.filter((c) => c.length > 0)
}
