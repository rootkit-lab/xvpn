import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type AgentSwarm, type AgentSwarmMemberInput, type CodespaceLLMSettings, type IssueAgentRun } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { codespaceOpenHref } from '@/lib/product-host'
import { xgitRepoPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { AgentActivityFeed } from '@/components/agent-activity-feed'

type Filter = 'all' | 'mine' | 'attention' | 'active' | 'completed'
type Tab = 'sessions' | 'swarms' | 'runs'

export function XgitAgentsPage() {
  const { org = '', slug = '' } = useParams()
  const repo = `${org}/${slug}`
  const [tab, setTab] = useState<Tab>('sessions')
  const [filter, setFilter] = useState<Filter>('all')
  const fetchAgents = useCallback(
    () => api.listProjectAgents(repo, filter === 'all' ? undefined : filter),
    [repo, filter],
  )
  const fetchSwarms = useCallback(() => api.listProjectSwarms(repo), [repo])
  const { data, loading, error } = usePollingData(fetchAgents, 15_000, tab === 'sessions')
  const {
    data: swarms,
    loading: swarmsLoading,
    error: swarmsError,
    reload: reloadSwarms,
  } = usePollingData(fetchSwarms, 15_000, tab === 'swarms')
  const fetchRuns = useCallback(() => api.listProjectAgentRuns(repo), [repo])
  const {
    data: runsData,
    loading: runsLoading,
    error: runsError,
    reload: reloadRuns,
  } = usePollingData(fetchRuns, 15_000, tab === 'runs')
  const items = data?.items ?? []
  const settings = xgitRepoPath(org, slug, 'settings/secrets')

  const filters = useMemo(
    () =>
      [
        { id: 'all' as const, label: 'Newest' },
        { id: 'mine' as const, label: `Created by me${data?.mine ? ` (${data.mine})` : ''}` },
        { id: 'attention' as const, label: `Needs attention${data?.attention ? ` (${data.attention})` : ''}` },
        { id: 'active' as const, label: 'Active' },
        { id: 'completed' as const, label: 'Completed' },
      ],
    [data?.mine, data?.attention],
  )

  if (tab === 'sessions' && loading && !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant={tab === 'sessions' ? 'default' : 'outline'} onClick={() => setTab('sessions')}>
          Sessions
        </Button>
        <Button size="sm" variant={tab === 'swarms' ? 'default' : 'outline'} onClick={() => setTab('swarms')}>
          Swarms
        </Button>
        <Button size="sm" variant={tab === 'runs' ? 'default' : 'outline'} onClick={() => setTab('runs')}>
          Runs
        </Button>
      </div>

      {tab === 'runs' ? (
        <AgentRunsPanel
          org={org}
          slug={slug}
          repo={repo}
          items={runsData?.items ?? []}
          loading={runsLoading && !runsData}
          error={runsError}
          onReload={() => void reloadRuns()}
        />
      ) : tab === 'swarms' ? (
        <SwarmsPanel
          org={org}
          slug={slug}
          repo={repo}
          items={swarms?.items ?? []}
          hostCap={swarms?.host_cap ?? 1}
          orgCap={swarms?.org_cap ?? 1}
          loading={swarmsLoading && !swarms}
          error={swarmsError}
          onReload={() => void reloadSwarms()}
        />
      ) : (
        <>
          <div className="flex flex-wrap gap-2">
            {filters.map((f) => (
              <Button key={f.id} size="sm" variant={filter === f.id ? 'default' : 'outline'} onClick={() => setFilter(f.id)}>
                {f.label}
              </Button>
            ))}
          </div>
          {items.length === 0 ? (
            <div className="rounded-md border border-dashed border-border/70 px-4 py-8 text-sm text-muted-foreground">
              <p>Nenhuma sessão de agente neste repositório.</p>
              <p className="mt-2">
                Configure secrets em <Link to={settings}>Settings → Secrets and variables</Link>.
              </p>
            </div>
          ) : (
            <ul className="flex flex-col gap-2">
              {items.map((cs) => (
                <li key={cs.id} className="flex items-center justify-between gap-3 rounded-md border border-border/60 px-3 py-2">
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">
                      {cs.author} · {cs.branch}
                    </p>
                    <p className="text-xs text-muted-foreground">{cs.kind}</p>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge variant="outline">{cs.status}</Badge>
                    <Button asChild size="sm">
                      <a href={codespaceOpenHref({ id: cs.id, runtime_url: cs.runtime_url || cs.open_url })}>Abrir</a>
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
          {items.some((cs) => cs.status === 'running' || cs.status === 'starting') ? (
            <div className="flex flex-col gap-4">
              {items
                .filter((cs) => cs.status === 'running' || cs.status === 'starting')
                .map((cs) => (
                  <div key={`activity-${cs.id}`} className="watch-complication rounded-[18px] p-4">
                    <p className="text-sm font-medium">
                      Activity · {cs.author} · {cs.branch}
                    </p>
                    <AgentActivityFeed
                      live={cs.status === 'running' || cs.status === 'starting'}
                      fetchEvents={(since) => api.listCodespaceAgentEvents(cs.id, since)}
                      pollMs={3000}
                    />
                  </div>
                ))}
            </div>
          ) : null}
        </>
      )}
    </div>
  )
}

function SwarmsPanel({
  org,
  slug,
  repo,
  items,
  hostCap,
  orgCap,
  loading,
  error,
  onReload,
}: {
  org: string
  slug: string
  repo: string
  items: AgentSwarm[]
  hostCap: number
  orgCap: number
  loading: boolean
  error: string | null
  onReload: () => void
}) {
  const [showForm, setShowForm] = useState(false)
  const [name, setName] = useState('')
  const [prompt, setPrompt] = useState('')
  const [branch, setBranch] = useState('main')
  const [issueNumber, setIssueNumber] = useState('')
  const [offensive, setOffensive] = useState(false)
  const [provider, setProvider] = useState('')
  const [model, setModel] = useState('')
  const [catalog, setCatalog] = useState<CodespaceLLMSettings['catalog']>()
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    void api
      .getCodespaceLLMSettings()
      .then((s) => {
        setCatalog(s.catalog)
        if (s.provider) setProvider(s.provider)
        if (s.model) setModel(s.model)
      })
      .catch(() => undefined)
  }, [])

  const providers = useMemo(() => Object.keys(catalog ?? {}), [catalog])
  const models = catalog?.[provider] ?? []

  async function createSwarm() {
    const members: AgentSwarmMemberInput[] = [
      {
        org,
        slug,
        branch,
        initial_prompt: prompt.trim(),
        provider: provider || undefined,
        model: model || undefined,
        issue_number: issueNumber.trim() ? Number(issueNumber) : undefined,
      },
    ]
    setBusy(true)
    try {
      await api.createProjectSwarm(repo, {
        name: name.trim(),
        max_concurrent: 1,
        mode: offensive ? 'offensive' : 'standard',
        allowlist_ref: offensive ? 'project' : undefined,
        members,
      })
      setName('')
      setPrompt('')
      setBranch('main')
      setIssueNumber('')
      setOffensive(false)
      setShowForm(false)
      toast.success('Swarm criado')
      onReload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar swarm')
    } finally {
      setBusy(false)
    }
  }

  async function startSwarm(id: string) {
    setBusy(true)
    try {
      await api.startProjectSwarm(repo, id)
      toast.success('Swarm iniciado')
      onReload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao iniciar')
    } finally {
      setBusy(false)
    }
  }

  async function stopSwarm(id: string) {
    setBusy(true)
    try {
      await api.stopProjectSwarm(repo, id)
      toast.success('Swarm parado')
      onReload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao parar')
    } finally {
      setBusy(false)
    }
  }

  async function deleteSwarm(id: string) {
    setBusy(true)
    try {
      await api.deleteProjectSwarm(repo, id)
      toast.success('Swarm removido')
      onReload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao apagar')
    } finally {
      setBusy(false)
    }
  }

  if (loading) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-xs text-muted-foreground">
        Cap host={hostCap} · org={orgCap} (XGIT Settings) · mode ofensivo exige allowlist em Security → targets
      </p>
      <div className="flex gap-2">
        <Button size="sm" variant="outline" onClick={() => setShowForm((v) => !v)}>
          {showForm ? 'Cancelar' : 'Novo swarm'}
        </Button>
      </div>
      {showForm ? (
        <div className="watch-complication flex flex-col gap-3 rounded-[18px] p-4">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Nome do swarm" />
          <Input value={branch} onChange={(e) => setBranch(e.target.value)} placeholder="Branch" />
          <Input
            value={issueNumber}
            onChange={(e) => setIssueNumber(e.target.value.replace(/\D/g, ''))}
            placeholder="Issue # (opcional — comentário no start)"
          />
          <Textarea value={prompt} onChange={(e) => setPrompt(e.target.value)} rows={3} placeholder="Prompt inicial" />
          {providers.length > 0 ? (
            <div className="grid gap-2 sm:grid-cols-2">
              <div className="space-y-1">
                <Label className="text-xs">Provider</Label>
                <Select
                  value={provider}
                  onValueChange={(v) => {
                    setProvider(v)
                    const next = catalog?.[v]?.[0]?.id ?? ''
                    setModel(next)
                  }}
                >
                  <SelectTrigger>
                    <SelectValue placeholder="Provider" />
                  </SelectTrigger>
                  <SelectContent>
                    {providers.map((p) => (
                      <SelectItem key={p} value={p}>
                        {p}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <Label className="text-xs">Model</Label>
                <Select value={model} onValueChange={setModel}>
                  <SelectTrigger>
                    <SelectValue placeholder="Model" />
                  </SelectTrigger>
                  <SelectContent>
                    {models.map((m) => (
                      <SelectItem key={m.id} value={m.id}>
                        {m.label || m.id}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
          ) : null}
          <label className="flex items-center gap-2 text-sm">
            <Checkbox checked={offensive} onCheckedChange={(v) => setOffensive(v === true)} />
            Mode ofensivo (allowlist do projeto)
          </label>
          <Button size="sm" disabled={busy || !name.trim()} onClick={() => void createSwarm()}>
            Criar
          </Button>
        </div>
      ) : null}
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nenhum swarm neste repositório.</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {items.map((swarm) => (
            <li key={swarm.id} className="watch-complication rounded-[18px] p-4">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <p className="font-medium">{swarm.name}</p>
                  <p className="text-xs text-muted-foreground">
                    {swarm.author} · {swarm.members.length} membro(s) · max {swarm.max_concurrent} · {swarm.mode || 'standard'}
                  </p>
                </div>
                <div className="flex gap-2">
                  {swarm.mode === 'offensive' ? <Badge variant="destructive">offensive</Badge> : null}
                  <Badge variant="outline">{swarm.status}</Badge>
                </div>
              </div>
              {swarm.last_error ? <p className="mt-2 text-xs text-destructive">{swarm.last_error}</p> : null}
              {(swarm.runs ?? []).length > 0 ? (
                <ul className="mt-2 flex flex-col gap-1 text-xs">
                  {(swarm.runs ?? []).map((run) => (
                    <li key={run.member_id} className="flex flex-wrap items-center gap-2 text-muted-foreground">
                      <Badge variant="outline">{run.status}</Badge>
                      {run.codespace_public_id ? <span>{run.codespace_public_id}</span> : null}
                      {run.runtime_url ? (
                        <Button asChild size="sm" variant="ghost" className="h-6 px-2 text-xs">
                          <a href={codespaceOpenHref({ id: run.codespace_public_id || '', runtime_url: run.runtime_url })}>
                            Abrir IDE
                          </a>
                        </Button>
                      ) : null}
                      {run.error ? <span className="text-destructive">{run.error}</span> : null}
                    </li>
                  ))}
                </ul>
              ) : null}
              <ul className="mt-3 flex flex-col gap-1 text-xs text-muted-foreground">
                {swarm.members.map((m) => (
                  <li key={`${m.org}/${m.slug}@${m.branch}`}>
                    {m.org}/{m.slug} · {m.branch}
                    {m.provider ? ` · ${m.provider}/${m.model}` : ''}
                    {m.issue_number ? ` · #${m.issue_number}` : ''}
                    {m.initial_prompt ? ` · ${m.initial_prompt.slice(0, 60)}` : ''}
                  </li>
                ))}
              </ul>
              {swarm.status === 'running' ? (
                <AgentActivityFeed
                  live
                  fetchEvents={(since) => api.listProjectSwarmAgentEvents(repo, swarm.id, since)}
                  pollMs={3000}
                />
              ) : null}
              <div className="mt-3 flex flex-wrap gap-2">
                {swarm.status !== 'running' ? (
                  <Button size="sm" disabled={busy || !swarm.can_write} onClick={() => void startSwarm(swarm.id)}>
                    Start
                  </Button>
                ) : (
                  <Button size="sm" variant="outline" disabled={busy || !swarm.can_write} onClick={() => void stopSwarm(swarm.id)}>
                    Stop
                  </Button>
                )}
                {swarm.status !== 'running' ? (
                  <Button size="sm" variant="ghost" disabled={busy || !swarm.can_write} onClick={() => void deleteSwarm(swarm.id)}>
                    Apagar
                  </Button>
                ) : null}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

function AgentRunsPanel({
  org,
  slug,
  repo,
  items,
  loading,
  error,
  onReload,
}: {
  org: string
  slug: string
  repo: string
  items: IssueAgentRun[]
  loading: boolean
  error: string | null
  onReload: () => void
}) {
  if (loading) return <Skeleton className="h-48 w-full" />
  if (error) return <p className="text-sm text-destructive">{error}</p>
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <p className="text-sm text-muted-foreground">
          IssueAgentRuns — assign RoleBot dispara worker Cursor / codespace
        </p>
        <Button size="sm" variant="outline" onClick={onReload}>
          Refresh
        </Button>
      </div>
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nenhum run ainda. Assign uma issue a um bot membro.</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {items.map((run) => (
            <li key={run.id} className="rounded-md border border-border/60 bg-card/40 p-3 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="outline">{run.status}</Badge>
                <Link className="text-primary hover:underline" to={xgitRepoPath(org, slug, `issues/${run.issue_number}`)}>
                  #{run.issue_number}
                </Link>
                <span className="text-muted-foreground">@{run.bot_username}</span>
                {run.agent_label ? <span className="text-xs text-muted-foreground">{run.agent_label}</span> : null}
              </div>
              <p className="mt-1 font-mono text-xs text-muted-foreground">{run.id}</p>
              <div className="mt-2 flex flex-wrap gap-3 text-xs text-muted-foreground">
                {run.pr_number ? (
                  <Link className="text-primary hover:underline" to={xgitRepoPath(org, slug, `pulls/${run.pr_number}`)}>
                    PR #{run.pr_number}
                  </Link>
                ) : null}
                {run.ci_job_number ? (
                  <Link className="text-primary hover:underline" to={xgitRepoPath(org, slug, `actions/${run.ci_job_number}`)}>
                    CI #{run.ci_job_number}
                  </Link>
                ) : null}
                {run.codespace_public_id ? (
                  <a className="text-primary hover:underline" href={codespaceOpenHref({ id: run.codespace_public_id })}>
                    codespace {run.codespace_public_id.slice(0, 8)}
                  </a>
                ) : null}
                {run.error ? <span className="text-destructive">{run.error}</span> : null}
                {(run.status === 'failed' || run.status === 'skipped' || run.status === 'cancelled' || run.status === 'succeeded') && (
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-6 px-2"
                    onClick={() => {
                      void api
                        .retryProjectAgentRun(repo, run.id)
                        .then(() => {
                          toast.success('Retry enfileirado')
                          onReload()
                        })
                        .catch((e) => toast.error(e instanceof ApiError ? e.message : 'retry falhou'))
                    }}
                  >
                    Retry
                  </Button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
