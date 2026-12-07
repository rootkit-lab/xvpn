import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Circle,
  CircleSlash,
  ExternalLink,
  FileCode2,
  GitBranch,
  LoaderCircle,
  MinusCircle,
  RotateCw,
  XCircle,
} from 'lucide-react'
import {
  api,
  ApiError,
  getToken,
  type CiAnnotation,
  type CiFailFast,
  type CiJob,
  type CiJobStatus,
  type CiLogStep,
} from '@/lib/api'
import { formatCompactDuration, formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { WorkflowGraph } from '@/components/ci/workflow-graph'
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
  if (job.event === 'workflow_dispatch' || job.trigger === 'dispatch') {
    return 'workflow_dispatch'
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
  const cmd = /::(error|warning|notice)(?:\s+([^:]*))?::(.*)$/gm
  let m: RegExpExecArray | null
  while ((m = cmd.exec(log))) {
    out.push({ level: m[1], message: m[3].trim(), path: /file=([^,\s]+)/.exec(m[2] || '')?.[1] })
  }
  const hash = /##\[(error|warning|notice)\](.*)$/gm
  while ((m = hash.exec(log))) {
    out.push({ level: m[1], message: m[2].trim() })
  }
  if (/Process completed with exit code [1-9]/i.test(log)) {
    out.push({ level: 'error', message: 'Process completed with a non-zero exit code' })
  }
  return out
}

function isLiveStatus(status: string) {
  return status === 'pending' || status === 'running'
}

function editorPath(org: string, slug: string, sha: string, path: string, line?: number) {
  const base = xgitPath(`${org}/${slug}/edit/${sha}/${path}`)
  return line != null ? `${base}#L${line}` : base
}

function blobPath(org: string, slug: string, sha: string, path: string) {
  return xgitPath(`${org}/${slug}/edit/${sha}/${path}`)
}

export function CiJobPage() {
  const { org = '', slug = '', n = '' } = useParams()
  const [search, setSearch] = useSearchParams()
  const navigate = useNavigate()
  const number = Number(n)
  const selectedJob = search.get('job') || ''
  const fetchJob = useCallback(() => api.getCiJob(`${org}/${slug}`, number), [org, slug, number])

  // Poll fast while live; slow down once terminal (interval change restarts the hook).
  const [live, setLive] = useState(true)
  const { data, loading, error, reload } = usePollingData(fetchJob, live ? 2_000 : 8_000)
  useEffect(() => {
    if (data) setLive(isLiveStatus(data.status))
  }, [data?.status])

  const [busy, setBusy] = useState(false)
  const [log, setLog] = useState('')
  const [expanded, setExpanded] = useState<Record<string, boolean>>({})
  const [highlightLine, setHighlightLine] = useState<number | null>(null)
  const logEndRef = useRef<HTMLDivElement>(null)
  const autoScroll = useRef(true)

  const running = data ? isLiveStatus(data.status) : false

  // Live log: poll ?since= while running; full fetch when terminal.
  useEffect(() => {
    if (!Number.isFinite(number) || number < 1) return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout> | undefined

    async function tick(since: number) {
      try {
        if (running) {
          const chunk = await api.getCiJobLogSince(`${org}/${slug}`, number, since)
          if (cancelled) return
          if (chunk.content) {
            setLog((prev) => (since === 0 ? chunk.content : prev + chunk.content))
          } else if (since === 0 && !chunk.content) {
            setLog('')
          }
          if (!chunk.complete) {
            timer = setTimeout(() => void tick(chunk.next), 1500)
          }
          return
        }
        const full = await api.getCiJobLog(`${org}/${slug}`, number).catch(() => '')
        if (!cancelled) {
          setLog(full)
        }
      } catch {
        if (!cancelled && running) {
          timer = setTimeout(() => void tick(since), 3000)
        }
      }
    }

    // Try fetch-stream SSE once while running; fall back to poll.
    let abort: AbortController | undefined
    async function trySSE() {
      if (!running) {
        void tick(0)
        return
      }
      abort = new AbortController()
      try {
        const token = getToken()
        const res = await fetch(`/api/projects/${org}/${slug}/jobs/${number}/log?stream=1`, {
          headers: {
            Accept: 'text/event-stream',
            ...(token ? { Authorization: `Bearer ${token}` } : {}),
          },
          credentials: 'include',
          signal: abort.signal,
        })
        if (!res.ok || !res.body) throw new Error('sse unavailable')
        const reader = res.body.getReader()
        const dec = new TextDecoder()
        let buf = ''
        setLog('')
        for (;;) {
          const { done, value } = await reader.read()
          if (done || cancelled) break
          buf += dec.decode(value, { stream: true })
          const parts = buf.split('\n\n')
          buf = parts.pop() || ''
          for (const block of parts) {
            const lines = block.split('\n')
            const event = lines.find((l) => l.startsWith('event:'))?.slice(6).trim()
            const dataLine = lines.find((l) => l.startsWith('data:'))?.slice(5).trim()
            if (!dataLine) continue
            try {
              const payload = JSON.parse(dataLine) as {
                content?: string
                next?: number
                complete?: boolean
                status?: string
              }
              if (event === 'log' && payload.content) {
                setLog((prev) => prev + payload.content)
              }
              if (event === 'meta') {
                reload()
              }
              if (event === 'done') {
                if (payload.status) setLive(isLiveStatus(payload.status))
                reload()
                return
              }
            } catch {
              /* ignore */
            }
          }
        }
      } catch {
        if (!cancelled) void tick(0)
      }
    }

    void trySSE()
    return () => {
      cancelled = true
      abort?.abort()
      if (timer) clearTimeout(timer)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- restart stream when run status flips
  }, [org, slug, number, running])

  useEffect(() => {
    if (autoScroll.current) logEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [log])

  const annotations = useMemo(() => {
    if (data?.annotations?.length) return data.annotations
    return parseLogAnnotationsFallback(log || '')
  }, [data?.annotations, log])

  const graphJobs = data?.graph?.jobs?.length ? data.graph.jobs : data?.jobs || []
  const logLines = useMemo(() => (log ? log.replace(/\r\n/g, '\n').split('\n') : []), [log])

  const steps: CiLogStep[] = useMemo(() => {
    const all = data?.steps ?? []
    if (!selectedJob) return all
    const filtered = all.filter((s) => !s.job_name || s.job_name === selectedJob)
    return filtered.length ? filtered : all
  }, [data?.steps, selectedJob])

  const failFast: CiFailFast | undefined = useMemo(() => {
    if (data?.status !== 'failed') return undefined
    if (data.fail_fast && (!selectedJob || !data.fail_fast.job_name || data.fail_fast.job_name === selectedJob)) {
      return data.fail_fast
    }
    return undefined
  }, [data, selectedJob])

  useEffect(() => {
    if (!steps.length) return
    setExpanded((prev) => {
      const next = { ...prev }
      const last = steps.length - 1
      for (let i = 0; i < steps.length; i++) {
        const s = steps[i]
        const key = stepKey(s)
        if (s.status === 'failed' || s.status === 'running' || (running && i === last)) {
          next[key] = true
        } else if (next[key] === undefined) {
          next[key] = false
        }
      }
      return next
    })
  }, [steps, running])

  function selectJob(name: string) {
    const next = new URLSearchParams(search)
    if (name) next.set('job', name)
    else next.delete('job')
    setSearch(next, { replace: true })
  }

  if (!Number.isFinite(number) || number < 1) {
    return <p className="text-sm text-destructive">Job inválido.</p>
  }
  if (loading || !data) {
    return error ? (
      <p className="text-sm text-destructive">{error}</p>
    ) : (
      <div className="flex flex-col gap-4">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-24 w-full" />
        <div className="grid gap-4 lg:grid-cols-[220px_1fr]">
          <Skeleton className="h-48 w-full" />
          <Skeleton className="h-96 w-full" />
        </div>
      </div>
    )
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
  const workflowFile = data.workflow_path || `.github/workflows/${data.workflow || 'ci'}.yml`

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
            <p className="mt-1 text-xs text-muted-foreground">
              <Link to={blobPath(org, slug, data.sha, workflowFile)} className="inline-flex items-center gap-1 text-primary hover:underline">
                <FileCode2 className="size-3" />
                {workflowFile}
              </Link>
              {data.created_at ? <span className="ml-2">{formatRelativeTime(data.created_at)}</span> : null}
            </p>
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

      <div className="watch-complication flex flex-wrap items-center justify-between gap-4 rounded-[18px] px-4 py-3">
        <div className="min-w-0 text-sm text-muted-foreground">
          Triggered via {ciEventLabel(data).toLowerCase()}
          {data.actor ? (
            <>
              {' by '}
              <span className="text-foreground">{data.actor}</span>
            </>
          ) : null}
          {data.sha ? (
            <>
              {' · '}
              <Link
                to={xgitPath(`${org}/${slug}/tree/${data.sha}`)}
                className="font-mono text-xs text-primary hover:underline"
              >
                {data.sha.slice(0, 7)}
              </Link>
            </>
          ) : null}
          {data.branch ? (
            <>
              {' '}
              <Badge variant="outline" className="ml-1 inline-flex items-center gap-1 font-mono text-[10px]">
                <GitBranch className="size-2.5" />
                {data.branch}
              </Badge>
            </>
          ) : null}
        </div>
        <div className="flex flex-wrap gap-6 text-xs">
          <div>
            <p className="hud-label text-muted-foreground/70">Status</p>
            <p className="mt-0.5 flex items-center gap-1.5 font-medium text-foreground">
              <CiRunStatusIcon status={data.status} className="size-3.5" />
              {STATUS_LABEL[data.status] || data.status}
            </p>
          </div>
          <div>
            <p className="hud-label text-muted-foreground/70">Total duration</p>
            <p className="mt-0.5 font-medium text-foreground">
              {data.duration_ms != null ? formatCompactDuration(data.duration_ms) : '—'}
            </p>
          </div>
          <div>
            <p className="hud-label text-muted-foreground/70">Artifacts</p>
            <p className="mt-0.5 font-medium text-foreground">
              {data.has_artifact ? (
                <button
                  type="button"
                  className="text-primary hover:underline"
                  onClick={() => void api.downloadCiArtifact(`${org}/${slug}`, number)}
                >
                  1
                </button>
              ) : (
                '-'
              )}
            </p>
          </div>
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

      {failFast ? (
        <FailFastPanel org={org} slug={slug} sha={data.sha} failFast={failFast} annotations={annotations} />
      ) : null}

      <div className="grid gap-6 lg:grid-cols-[220px_1fr]">
        <aside className="text-sm">
          <p className="hud-label px-2 text-muted-foreground/70">Jobs</p>
          <ul className="mt-1 flex flex-col gap-0.5">
            <li>
              <button
                type="button"
                className={cn(
                  'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-muted/40',
                  !selectedJob && 'bg-muted/40',
                )}
                onClick={() => selectJob('')}
              >
                <CiRunStatusIcon status={data.status} className="size-3.5" />
                <span className="truncate text-xs">All jobs</span>
              </button>
            </li>
            {graphJobs.map((step) => (
              <li key={step.name}>
                <button
                  type="button"
                  className={cn(
                    'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-muted/40',
                    selectedJob === step.name && 'bg-muted/40',
                  )}
                  onClick={() => selectJob(step.name)}
                >
                  <CiRunStatusIcon status={step.status} className="size-3.5" />
                  <span className="truncate font-mono text-xs">{step.name}</span>
                </button>
              </li>
            ))}
          </ul>
        </aside>

        <div className="flex min-w-0 flex-col gap-4">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
            <p>
              <code className="font-mono">{data.workflow || 'ci'}</code>
              {' · '}
              <span className="font-mono">on: {data.event || 'push'}</span>
              {data.runner ? ` · ${data.runner}` : waiting || data.status === 'pending' ? ' · aguardando runner' : null}
              {running ? ' · live' : null}
            </p>
            <div className="flex gap-2">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 text-xs"
                onClick={() =>
                  setExpanded(Object.fromEntries(steps.map((s) => [stepKey(s), true])))
                }
              >
                Expand all
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="h-7 text-xs"
                onClick={() =>
                  setExpanded(Object.fromEntries(steps.map((s) => [stepKey(s), false])))
                }
              >
                Collapse all
              </Button>
            </div>
          </div>

          {data.error ? <p className="text-sm text-destructive">{data.error}</p> : null}

          {graphJobs.length > 0 ? (
            <WorkflowGraph jobs={graphJobs} selectedJob={selectedJob} onSelectJob={selectJob} />
          ) : null}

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
                    <CiRunStatusIcon
                      status={a.level === 'error' ? 'failed' : a.level === 'warning' ? 'awaiting_approval' : 'pending'}
                    />
                    <div className="min-w-0">
                      <p className="font-medium">
                        {a.path ? (
                          <Link
                            to={editorPath(org, slug, data.sha, a.path, a.start_line)}
                            className="font-mono text-xs text-primary hover:underline"
                          >
                            {a.path}
                            {a.start_line != null ? `:${a.start_line}` : ''}
                          </Link>
                        ) : (
                          a.title || a.job_name || a.level
                        )}
                      </p>
                      <button
                        type="button"
                        className="text-left text-muted-foreground hover:text-foreground"
                        onClick={() => {
                          const line = findAnnotationLine(logLines, a)
                          if (line != null) {
                            setHighlightLine(line)
                            const el = document.getElementById(`log-line-${line}`)
                            el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                          }
                        }}
                      >
                        {a.message}
                      </button>
                    </div>
                  </li>
                ))}
              </ul>
            ) : null}
          </div>

          <div
            className="watch-complication max-h-[32rem] overflow-auto rounded-[18px]"
            onScroll={(e) => {
              const el = e.currentTarget
              autoScroll.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48
            }}
          >
            {!log && !steps.length ? (
              <pre className="p-4 font-mono text-xs leading-relaxed text-muted-foreground">
                {waiting
                  ? 'Aguardando aprovação de um maintainer…'
                  : data.status === 'pending'
                    ? 'Aguardando um peer role=runner na malha…'
                    : running
                      ? 'Recebendo log…'
                      : 'Sem log ainda.'}
              </pre>
            ) : steps.length ? (
              <div className="divide-y divide-border/40">
                {steps.map((step, idx) => {
                  const key = stepKey(step)
                  const open = expanded[key] ?? (step.status === 'failed' || step.status === 'running')
                  const isLast = idx === steps.length - 1
                  const logEnd =
                    isLast && step.status === 'running' ? logLines.length : step.log_end
                  const slice = logLines.slice(step.log_start, logEnd)
                  const stepRunning = step.status === 'running'
                  return (
                    <div key={key}>
                      <button
                        type="button"
                        className="flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-muted/30"
                        onClick={() => setExpanded((p) => ({ ...p, [key]: !open }))}
                      >
                        {open ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                        <CiRunStatusIcon status={step.status} className="size-3.5" />
                        <span className="min-w-0 flex-1 truncate font-medium">{step.name}</span>
                        {step.duration_ms != null ? (
                          <span className="text-[11px] text-muted-foreground">{formatCompactDuration(step.duration_ms)}</span>
                        ) : null}
                      </button>
                      {open ? (
                        <LogLines
                          lines={slice}
                          startLine={step.log_start}
                          highlightLine={highlightLine}
                          running={stepRunning}
                        />
                      ) : null}
                    </div>
                  )
                })}
              </div>
            ) : (
              <LogLines lines={logLines} startLine={0} highlightLine={highlightLine} running={running} />
            )}
            <div ref={logEndRef} />
          </div>
        </div>
      </div>
    </div>
  )
}

function stepKey(s: CiLogStep) {
  return `${s.job_name || ''}:${s.name}:${s.log_start}`
}

function FailFastPanel({
  org,
  slug,
  sha,
  failFast,
  annotations,
}: {
  org: string
  slug: string
  sha: string
  failFast: CiFailFast
  annotations: CiAnnotation[]
}) {
  const ann = annotations.find((a) => a.level === 'error' && a.path)
  return (
    <div className="rounded-[18px] border border-destructive/40 bg-destructive/10 px-4 py-3">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-semibold text-destructive">Fail-fast</p>
          <p className="mt-0.5 text-sm">
            Last failed step: <span className="font-medium">{failFast.step_name}</span>
            {failFast.job_name ? (
              <span className="text-muted-foreground"> · job {failFast.job_name}</span>
            ) : null}
          </p>
        </div>
        {ann?.path ? (
          <Button type="button" variant="outline" size="sm" asChild>
            <Link to={editorPath(org, slug, sha, ann.path, ann.start_line)}>
              <ExternalLink className="size-3.5" />
              Open in editor
              {ann.start_line != null ? `:${ann.start_line}` : ''}
            </Link>
          </Button>
        ) : null}
      </div>
      <pre className="mt-3 max-h-48 overflow-auto rounded-md bg-background/50 p-3 font-mono text-[11px] leading-relaxed">
        {failFast.excerpt}
      </pre>
    </div>
  )
}

function LogLines({
  lines,
  startLine,
  highlightLine,
  running,
}: {
  lines: string[]
  startLine: number
  highlightLine: number | null
  running?: boolean
}) {
  return (
    <pre className="overflow-x-auto p-0 font-mono text-[11px] leading-relaxed">
      {lines.map((line, i) => {
        const n = startLine + i
        const hl = highlightLine === n
        const isError = /##\[error\]|::error\b/.test(line)
        const isWarning = /##\[warning\]|::warning\b/.test(line)
        const isLiveTail = Boolean(running && i === lines.length - 1)
        return (
          <div
            key={n}
            id={`log-line-${n}`}
            className={cn(
              'flex gap-3 px-3 hover:bg-muted/20',
              hl && 'bg-primary/15',
              isError && 'bg-destructive/20',
              isWarning && 'bg-[var(--warning,#f59e0b)]/20',
              isLiveTail && !isError && !isWarning && 'bg-primary/10',
            )}
          >
            <span className="w-10 shrink-0 select-none text-right text-muted-foreground/60">{n + 1}</span>
            <span className="min-w-0 flex-1 whitespace-pre-wrap break-all">{line || ' '}</span>
          </div>
        )
      })}
    </pre>
  )
}

function findAnnotationLine(lines: string[], a: CiAnnotation): number | null {
  if (a.path && a.start_line != null) {
    const needle = `${a.path}:${a.start_line}`
    const idx = lines.findIndex((l) => l.includes(needle) || l.includes(a.message))
    if (idx >= 0) return idx
  }
  const idx = lines.findIndex((l) => a.message && l.includes(a.message.slice(0, 40)))
  return idx >= 0 ? idx : null
}
