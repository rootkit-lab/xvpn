import { useCallback, useMemo, useState } from 'react'
import { Activity, ChevronDown, RefreshCw, Server } from 'lucide-react'
import { toast } from 'sonner'
import { ProductHeader } from '@xvpn/ui/react/product-header'
import { api, type MonitorCheck, type MonitorNode } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { AccountMenu } from '@/components/layout/account-menu'
import { AppLauncher } from '@/components/layout/app-launcher'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { cn } from '@/lib/utils'

const DEFAULT_STALE_SECS = 600
const RUNBOOK_HINT = 'docs/runbooks/xmonitor-report.md'

type StatusFilter = 'all' | 'critical' | 'warn' | 'ok' | 'skipped' | 'stale'

const statusClass: Record<string, string> = {
  ok: 'text-emerald-400',
  warn: 'text-amber-400',
  critical: 'text-red-400',
  skipped: 'text-muted-foreground',
}

type CheckGroupId = 'http' | 'wg' | 'infra'

const CHECK_GROUPS: { id: CheckGroupId; title: string }[] = [
  { id: 'http', title: 'HTTP corp' },
  { id: 'wg', title: 'WireGuard' },
  { id: 'infra', title: 'Infra' },
]

function checkGroup(slug: string): CheckGroupId {
  if (slug.startsWith('corp-http-') || slug.startsWith('http-')) return 'http'
  if (slug.startsWith('wg-')) return 'wg'
  return 'infra'
}

function formatBytes(n: number | undefined): string {
  if (n == null || n <= 0) return '—'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v < 10 && i > 0 ? v.toFixed(1) : Math.round(v)} ${units[i]}`
}

function formatUptime(secs: number | undefined): string {
  if (secs == null || secs <= 0) return '—'
  const d = Math.floor(secs / 86400)
  const h = Math.floor((secs % 86400) / 3600)
  const m = Math.floor((secs % 3600) / 60)
  if (d > 0) return `${d}d ${h}h`
  if (h > 0) return `${h}h ${m}m`
  return `${m}m`
}

function formatAge(iso: string | undefined): string {
  if (!iso) return '—'
  const ms = Date.now() - new Date(iso).getTime()
  if (!Number.isFinite(ms) || ms < 0) return '—'
  const s = Math.floor(ms / 1000)
  if (s < 60) return `há ${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `há ${m}m`
  const h = Math.floor(m / 60)
  if (h < 48) return `há ${h}h`
  return `há ${Math.floor(h / 24)}d`
}

function nodeIsStale(n: MonitorNode, staleAfterSecs: number): boolean {
  if (typeof n.stale === 'boolean') return n.stale
  if (!n.reported_at) return true
  const ageMs = Date.now() - new Date(n.reported_at).getTime()
  return ageMs > staleAfterSecs * 1000
}

function hasExtendedMetrics(n: MonitorNode): boolean {
  return (
    (n.cpu_pct ?? 0) > 0 ||
    (n.mem_total_bytes ?? 0) > 0 ||
    (n.uptime_seconds ?? 0) > 0 ||
    (n.net_rx_bytes ?? 0) > 0 ||
    (n.net_tx_bytes ?? 0) > 0
  )
}

function KpiChip({
  active,
  label,
  count,
  tone,
  onClick,
}: {
  active: boolean
  label: string
  count: number
  tone?: 'critical' | 'warn' | 'ok' | 'muted'
  onClick: () => void
}) {
  const toneCls =
    tone === 'critical'
      ? 'text-red-400'
      : tone === 'warn'
        ? 'text-amber-400'
        : tone === 'ok'
          ? 'text-emerald-400'
          : 'text-muted-foreground'
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        'inline-flex items-center gap-2 rounded-full px-3 py-1.5 text-xs font-semibold uppercase tracking-wide transition',
        active ? 'power-safe' : 'watch-complication',
      )}
    >
      <span className={cn(!active && toneCls)}>{label}</span>
      <span className="hud-mono tabular-nums opacity-80">{count}</span>
    </button>
  )
}

function CheckRow({ check, defaultOpen }: { check: MonitorCheck; defaultOpen?: boolean }) {
  const [open, setOpen] = useState(Boolean(defaultOpen && (check.detail || check.status === 'critical')))
  const hasDetail = Boolean(check.detail?.trim())
  return (
    <div className="border-b border-border/40 last:border-0">
      <button
        type="button"
        className="flex w-full items-start gap-3 px-1 py-3 text-left hover:bg-white/[0.02]"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
      >
        <span className={cn('mt-0.5 w-16 shrink-0 text-[10px] font-semibold uppercase', statusClass[check.status] ?? '')}>
          {check.status}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block font-medium">{check.name}</span>
          <span className="mt-0.5 block text-sm text-muted-foreground">{check.summary}</span>
        </span>
        <span className="hud-mono shrink-0 text-xs text-muted-foreground">{formatAge(check.checked_at)}</span>
        <ChevronDown className={cn('mt-0.5 size-4 shrink-0 text-muted-foreground transition', open && 'rotate-180')} />
      </button>
      {open ? (
        <div className="mb-3 ml-[4.5rem] space-y-1 rounded-lg bg-black/20 px-3 py-2 text-xs text-muted-foreground">
          <p>
            <span className="hud-label mr-2">slug</span>
            <code>{check.slug}</code>
          </p>
          {hasDetail ? (
            <p className="break-all font-mono text-[11px] leading-relaxed text-foreground/80">{check.detail}</p>
          ) : (
            <p>Sem detail técnico neste probe.</p>
          )}
          {check.checked_at ? (
            <p className="hud-mono">{new Date(check.checked_at).toLocaleString()}</p>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

export function XmonitorPage() {
  const { user } = useAuth()
  const canRefresh = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'compute')
  const fetchDashboard = useCallback(() => api.getXmonitorDashboard(), [])
  const { data, loading, reload } = usePollingData(fetchDashboard, 30_000)
  const [refreshing, setRefreshing] = useState(false)
  const [filter, setFilter] = useState<StatusFilter>('all')
  const [q, setQ] = useState('')

  const checks = data?.checks ?? []
  const nodes = data?.nodes ?? []
  const criticalCount = data?.critical_count ?? checks.filter((c) => c.status === 'critical').length
  const staleAfterSecs = data?.stale_after_secs ?? DEFAULT_STALE_SECS

  const counts = useMemo(() => {
    const c = { critical: 0, warn: 0, ok: 0, skipped: 0, stale: 0 }
    for (const row of checks) {
      if (row.status === 'critical') c.critical++
      else if (row.status === 'warn') c.warn++
      else if (row.status === 'ok') c.ok++
      else if (row.status === 'skipped') c.skipped++
    }
    for (const n of nodes) {
      if (nodeIsStale(n, staleAfterSecs)) c.stale++
    }
    return c
  }, [checks, nodes, staleAfterSecs])

  const filteredChecks = useMemo(() => {
    const needle = q.trim().toLowerCase()
    return checks.filter((c) => {
      if (filter === 'stale') return false
      if (filter !== 'all' && c.status !== filter) return false
      if (!needle) return true
      return (
        c.name.toLowerCase().includes(needle) ||
        c.slug.toLowerCase().includes(needle) ||
        c.summary.toLowerCase().includes(needle)
      )
    })
  }, [checks, filter, q])

  const grouped = useMemo(() => {
    const map: Record<CheckGroupId, MonitorCheck[]> = { http: [], wg: [], infra: [] }
    for (const c of filteredChecks) {
      map[checkGroup(c.slug)].push(c)
    }
    return map
  }, [filteredChecks])

  const filteredNodes = useMemo(() => {
    const needle = q.trim().toLowerCase()
    return nodes.filter((n) => {
      const stale = nodeIsStale(n, staleAfterSecs)
      if (filter === 'stale' && !stale) return false
      if (filter !== 'all' && filter !== 'stale') return false
      if (!needle) return true
      return (
        n.hostname.toLowerCase().includes(needle) ||
        (n.wg_ip ?? '').toLowerCase().includes(needle) ||
        (n.role ?? '').toLowerCase().includes(needle)
      )
    })
  }, [nodes, filter, q, staleAfterSecs])

  const showChecks = filter !== 'stale'
  const showNodes = filter === 'all' || filter === 'stale'
  const triageFirst = criticalCount > 0 && filter === 'all'

  const onRefresh = async () => {
    if (!canRefresh) return
    setRefreshing(true)
    try {
      await api.refreshXmonitor()
      await reload()
      toast.success('Probes atualizados')
    } catch (e) {
      toast.error(e instanceof Error ? e.message : 'Falha ao atualizar')
    } finally {
      setRefreshing(false)
    }
  }

  return (
    <div data-product="xmonitor" className="watch-face relative flex min-h-svh flex-col overflow-hidden">
      <div className="watch-vignette pointer-events-none absolute inset-0" aria-hidden="true" />
      <ProductHeader
        product="xmonitor"
        href="/"
        trailing={
          user ? (
            <>
              {criticalCount > 0 ? (
                <button
                  type="button"
                  onClick={() => setFilter('critical')}
                  className="rounded border border-red-500/40 bg-red-500/10 px-2 py-1 text-xs font-semibold uppercase tracking-wide text-red-400"
                  title="Filtrar critical"
                >
                  {criticalCount} critical
                </button>
              ) : null}
              {canRefresh ? (
                <Button variant="outline" size="sm" disabled={refreshing} onClick={onRefresh}>
                  <RefreshCw className={`mr-2 size-4 ${refreshing ? 'animate-spin' : ''}`} />
                  Atualizar
                </Button>
              ) : null}
              <AppLauncher variant="user" />
              <AccountMenu variant="user" />
            </>
          ) : null
        }
      />

      <main className="relative z-10 mx-auto flex w-full max-w-6xl flex-1 flex-col gap-6 px-6 py-10">
        <div>
          <p className="hud-label text-muted-foreground/70">Operação</p>
          <h1 className="font-display text-3xl font-semibold tracking-tight">XMONITOR</h1>
          <p className="mt-2 text-sm text-muted-foreground">
            Saúde da intranet, peers WireGuard e nós da malha — probes do control-plane.
            {data?.updated_at ? ` · Última rodada ${formatAge(data.updated_at)}` : loading ? ' · Carregando…' : null}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <KpiChip active={filter === 'all'} label="Todos" count={checks.length} onClick={() => setFilter('all')} />
          <KpiChip
            active={filter === 'critical'}
            label="Critical"
            count={counts.critical}
            tone="critical"
            onClick={() => setFilter('critical')}
          />
          <KpiChip
            active={filter === 'warn'}
            label="Warn"
            count={counts.warn}
            tone="warn"
            onClick={() => setFilter('warn')}
          />
          <KpiChip active={filter === 'ok'} label="Ok" count={counts.ok} tone="ok" onClick={() => setFilter('ok')} />
          <KpiChip
            active={filter === 'skipped'}
            label="Skipped"
            count={counts.skipped}
            tone="muted"
            onClick={() => setFilter('skipped')}
          />
          <KpiChip
            active={filter === 'stale'}
            label="Nós stale"
            count={counts.stale}
            tone="warn"
            onClick={() => setFilter('stale')}
          />
          <input
            type="search"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder="Buscar nome / slug…"
            className="field-glass ml-auto min-w-[12rem] flex-1 rounded-full px-3 py-1.5 text-sm md:max-w-xs"
          />
        </div>

        {triageFirst && counts.critical > 0 ? (
          <Card className="border-red-500/30">
            <CardHeader className="pb-2">
              <CardTitle className="flex items-center gap-2 text-base text-red-400">
                <Activity className="size-4" />
                Triage critical
              </CardTitle>
              <CardDescription>Prioridade imediata — clique numa linha para o detail.</CardDescription>
            </CardHeader>
            <CardContent>
              {checks
                .filter((c) => c.status === 'critical')
                .map((c) => (
                  <CheckRow key={c.slug} check={c} defaultOpen />
                ))}
            </CardContent>
          </Card>
        ) : null}

        {showChecks ? (
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base">
                <Activity className="size-4" />
                Checks
              </CardTitle>
              <CardDescription>
                {filteredChecks.length} de {checks.length}
                {filter !== 'all' ? ` · filtro ${filter}` : null}
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-6">
              {loading && !data ? (
                <p className="text-sm text-muted-foreground">Carregando…</p>
              ) : filteredChecks.length === 0 ? (
                <p className="text-sm text-muted-foreground">Nenhum check neste filtro.</p>
              ) : (
                CHECK_GROUPS.map((g) => {
                  const rows = grouped[g.id]
                  if (rows.length === 0) return null
                  return (
                    <section key={g.id}>
                      <p className="hud-label mb-2 text-muted-foreground/80">{g.title}</p>
                      <div className="watch-complication rounded-[18px] px-3">
                        {rows.map((c) => (
                          <CheckRow key={c.slug} check={c} />
                        ))}
                      </div>
                    </section>
                  )
                })
              )}
            </CardContent>
          </Card>
        ) : null}

        {showNodes ? (
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base">
                <Server className="size-4" />
                Nós mesh
              </CardTitle>
              <CardDescription>
                Control self-report in-process; peers via agent token. Stale após {Math.round(staleAfterSecs / 60)}+ min.
                Contrato: <code className="text-xs">{RUNBOOK_HINT}</code>
              </CardDescription>
            </CardHeader>
            <CardContent>
              {loading && !data ? (
                <p className="text-sm text-muted-foreground">Carregando…</p>
              ) : nodes.length === 0 ? (
                <p className="text-sm text-muted-foreground">Nenhum servidor cadastrado no Compute.</p>
              ) : filteredNodes.length === 0 ? (
                <p className="text-sm text-muted-foreground">Nenhum nó neste filtro.</p>
              ) : (
                <ul className="space-y-3">
                  {filteredNodes.map((n) => {
                    const stale = nodeIsStale(n, staleAfterSecs)
                    return (
                      <li
                        key={n.hostname}
                        className="watch-complication flex flex-col gap-3 rounded-[18px] px-4 py-3 md:flex-row md:items-center md:justify-between"
                      >
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-medium">{n.hostname}</span>
                            {stale ? (
                              <span className="rounded border border-amber-500/40 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-amber-400">
                                Stale
                              </span>
                            ) : (
                              <span className="rounded border border-emerald-500/40 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-emerald-400">
                                Live
                              </span>
                            )}
                            <code className="text-xs text-muted-foreground">{n.wg_ip || '—'}</code>
                            <span className="text-xs text-muted-foreground">{n.role || '—'}</span>
                          </div>
                          {stale ? (
                            <p className="mt-1 text-sm text-amber-400/90">
                              Sem report recente
                              {n.reported_at ? ` (${formatAge(n.reported_at)})` : ' (nunca)'}. Control usa self-report;
                              peers mesh/runner precisam de agent token — ver{' '}
                              <code className="text-xs">{RUNBOOK_HINT}</code>.
                            </p>
                          ) : (
                            <p className="mt-1 text-xs text-muted-foreground">Report {formatAge(n.reported_at)}</p>
                          )}
                        </div>
                        <div className="grid grid-cols-2 gap-x-4 gap-y-1 text-xs md:grid-cols-3 lg:grid-cols-6">
                          <Metric
                            label="CPU"
                            value={
                              n.reported_at && hasExtendedMetrics(n) ? `${(n.cpu_pct ?? 0).toFixed(0)}%` : '—'
                            }
                          />
                          <Metric
                            label="MEM"
                            value={
                              n.reported_at && n.mem_total_bytes && n.mem_total_bytes > 0
                                ? `${formatBytes(n.mem_used_bytes)} / ${formatBytes(n.mem_total_bytes)}`
                                : '—'
                            }
                          />
                          <Metric label="Load" value={n.reported_at ? n.load1.toFixed(2) : '—'} />
                          <Metric
                            label="Disco"
                            value={
                              n.reported_at
                                ? `${n.disk_used_pct.toFixed(0)}% · ${n.disk_avail_gb.toFixed(0)} GiB`
                                : '—'
                            }
                          />
                          <Metric
                            label="Uptime"
                            value={n.reported_at && hasExtendedMetrics(n) ? formatUptime(n.uptime_seconds) : '—'}
                          />
                          <Metric
                            label="Rede"
                            value={
                              n.reported_at && ((n.net_rx_bytes ?? 0) > 0 || (n.net_tx_bytes ?? 0) > 0)
                                ? `↓${formatBytes(n.net_rx_bytes)} ↑${formatBytes(n.net_tx_bytes)}`
                                : '—'
                            }
                          />
                        </div>
                      </li>
                    )
                  })}
                </ul>
              )}
              {counts.stale === nodes.length && nodes.length > 0 && filter === 'all' ? (
                <p className="mt-4 rounded-[14px] border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-sm text-amber-200/90">
                  Todos os nós estão stale. No hub, o self-report sobe com o próximo poller após deploy; nos peers,
                  emita agent token e POST conforme <code className="text-xs">{RUNBOOK_HINT}</code>.
                </p>
              ) : null}
            </CardContent>
          </Card>
        ) : null}
      </main>
    </div>
  )
}

function Metric({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="hud-label text-muted-foreground/70">{label}</p>
      <p className="hud-mono text-foreground/90">{value}</p>
    </div>
  )
}
