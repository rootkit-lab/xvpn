import { useCallback, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import {
  api,
  type PortalDashboard,
  type PortalUsage,
  type ManagedService,
  type XContainer,
  type XEC2Instance,
  type XEC2InstanceStatus,
  type XEC2Metadata,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { MongoBsonView } from '@/components/mongo-bson-view'
import { docsToCsv, downloadCsv } from '@/lib/mongo-csv'

const PRODUCT_LABEL: Record<string, string> = {
  xvpn: 'XVPN',
  xgit: 'XGIT',
  xcontainers: 'XCONTAINERS',
  xmongodb: 'XMONGODB',
  xredis: 'XREDIS',
  xmq: 'XMQ',
  xlb: 'XLB',
  xec2: 'XEC2',
  xpostgres: 'XPOSTGRES',
  service_accounts: 'Service accounts',
}

export function XPortalDashboardPage() {
  const { user } = useAuth()
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data, error, loading } = usePollingData(fetchPortal, 30_000)

  if (error) {
    return (
      <div className="flex flex-col gap-4">
        <h1 className="font-display text-2xl font-semibold">Portal</h1>
        <p className="text-sm text-destructive">{error}</p>
        <p className="text-sm text-muted-foreground">
          Sem conta comercial ainda? Peça provisionamento ou contacte o suporte.
        </p>
      </div>
    )
  }
  if (loading || !data) {
    return <p className="text-sm text-muted-foreground">A carregar…</p>
  }

  return <PortalDashboardView data={data} username={user?.username} />
}

function ProductCard({ u }: { u: PortalUsage }) {
  const label = PRODUCT_LABEL[u.product] ?? u.product.toUpperCase()
  const limitLabel = !u.entitled ? '—' : u.limit < 0 ? '∞' : String(u.limit)
  const inner = (
    <Card className="border-white/5 bg-card/60 h-full transition-colors hover:border-primary/30">
      <CardHeader className="pb-2">
        <CardDescription className="hud-label flex items-center justify-between gap-2">
          {label}
          {!u.entitled && <Badge variant="outline">fora do plano</Badge>}
        </CardDescription>
        <CardTitle className="font-mono text-2xl">
          {u.entitled ? u.used : '—'}
          <span className="text-base text-muted-foreground">/{limitLabel}</span>
        </CardTitle>
      </CardHeader>
      <CardContent className="text-xs text-muted-foreground">
        {u.entitled ? 'uso vs limite do plano' : 'Upgrade necessário'}
      </CardContent>
    </Card>
  )
  if (!u.href) return inner
  if (u.href.startsWith('http')) {
    return (
      <a href={u.href} className="block" target="_blank" rel="noreferrer">
        {inner}
      </a>
    )
  }
  return (
    <Link to={u.href} className="block">
      {inner}
    </Link>
  )
}

function PortalDashboardView({ data, username }: { data: PortalDashboard; username?: string }) {
  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XPORTAL</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">{data.client.display_name}</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          {username ? `Olá, ${username}` : 'Dashboard do cliente'} · plano{' '}
          {data.plan?.name ?? '—'} · <Badge variant="secondary">{data.client.status}</Badge>
        </p>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {data.usage.map((u) => (
          <ProductCard key={u.product} u={u} />
        ))}
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <Link to="/devices" className="group">
          <Card className="border-white/5 transition-colors group-hover:border-primary/30">
            <CardHeader>
              <CardTitle className="text-base">Dispositivos</CardTitle>
              <CardDescription>Peers WireGuard da conta.</CardDescription>
            </CardHeader>
          </Card>
        </Link>
        <Link to="/account" className="group">
          <Card className="border-white/5 transition-colors group-hover:border-primary/30">
            <CardHeader>
              <CardTitle className="text-base">Conta</CardTitle>
              <CardDescription>Perfil e membros do cliente.</CardDescription>
            </CardHeader>
          </Card>
        </Link>
        <Link to="/billing" className="group">
          <Card className="border-white/5 transition-colors group-hover:border-primary/30">
            <CardHeader>
              <CardTitle className="text-base">Faturas</CardTitle>
              <CardDescription>Stub até 2027-Q1.</CardDescription>
            </CardHeader>
          </Card>
        </Link>
      </div>
    </div>
  )
}

export function XPortalAccountPage() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data, error } = usePollingData(fetchPortal, 60_000)
  if (error) return <p className="text-destructive">{error}</p>
  if (!data) return <p className="text-muted-foreground">A carregar…</p>
  return (
    <div className="flex flex-col gap-4">
      <div>
        <p className="hud-label text-muted-foreground/70">CONTA</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">{data.client.display_name}</h1>
        <p className="text-sm text-muted-foreground">
          slug <span className="font-mono">{data.client.slug}</span> · papel{' '}
          {data.client.member_role ?? '—'}
        </p>
      </div>
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Plano</CardTitle>
          <CardDescription>{data.plan?.name ?? 'Sem plano activo'}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-2">
          {data.entitlements.map((e) => (
            <Badge key={e.product} variant="secondary">
              {e.product}:{e.limit < 0 ? '∞' : e.limit}
            </Badge>
          ))}
        </CardContent>
      </Card>
    </div>
  )
}

export function XPortalBillingStub() {
  const monthBounds = useMemo(() => {
    const now = new Date()
    const from = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 1))
    const to = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1))
    return { from: from.toISOString(), to: to.toISOString() }
  }, [])

  const fetchInvoices = useCallback(() => api.listMyInvoices(), [])
  const { data, loading, error } = usePollingData(fetchInvoices, 30_000)
  const items = data?.items ?? []

  const fetchAgg = useCallback(
    () => api.aggregateMyUsage(monthBounds.from, monthBounds.to),
    [monthBounds.from, monthBounds.to],
  )
  const { data: aggData, loading: aggLoading, error: aggError } = usePollingData(fetchAgg, 60_000)
  const aggregates = aggData?.items ?? []

  const fetchUsage = useCallback(() => api.listMyUsage(), [])
  const { data: usageData, loading: usageLoading, error: usageError } = usePollingData(fetchUsage, 60_000)
  const usageItems = usageData?.items ?? []

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">FATURAS</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">Billing</h1>
      </div>
      <p className="text-sm text-muted-foreground">
        Uso medido do mês corrente e faturas do seu cliente. Pagamento offline — sem gateway nesta versão.
      </p>

      <section className="flex flex-col gap-3">
        <h2 className="font-display text-lg font-semibold">Uso (mês corrente)</h2>
        {aggError ? <p className="text-sm text-destructive">{String(aggError)}</p> : null}
        {aggLoading && aggregates.length === 0 ? (
          <p className="text-sm text-muted-foreground">A carregar agregados…</p>
        ) : aggregates.length === 0 ? (
          <Card className="border-dashed border-white/15 bg-card/40">
            <CardContent className="py-6 text-center text-sm text-muted-foreground">
              Sem uso medido neste mês.
            </CardContent>
          </Card>
        ) : (
          <div className="flex flex-wrap gap-2">
            {aggregates.map((row) => (
              <Badge key={`${row.product}:${row.metric}`} variant="secondary" className="font-mono text-xs">
                {row.product} · {row.metric} = {row.quantity}
              </Badge>
            ))}
          </div>
        )}
        {usageError ? <p className="text-sm text-destructive">{String(usageError)}</p> : null}
        {usageLoading && usageItems.length === 0 ? null : usageItems.length > 0 ? (
          <div className="overflow-x-auto rounded-md border border-white/10">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-white/10 text-xs text-muted-foreground">
                <tr>
                  <th className="px-3 py-2 font-medium">Produto</th>
                  <th className="px-3 py-2 font-medium">Métrica</th>
                  <th className="px-3 py-2 font-medium">Qtd</th>
                  <th className="px-3 py-2 font-medium">Janela</th>
                  <th className="px-3 py-2 font-medium">ID</th>
                </tr>
              </thead>
              <tbody>
                {usageItems.slice(0, 30).map((u) => (
                  <tr key={u.id} className="border-b border-white/5">
                    <td className="px-3 py-2 font-mono text-xs">{u.product}</td>
                    <td className="px-3 py-2 font-mono text-xs">{u.metric}</td>
                    <td className="px-3 py-2">{u.quantity}</td>
                    <td className="px-3 py-2 text-xs text-muted-foreground">
                      {new Date(u.window_start).toISOString().slice(0, 10)}
                      {' → '}
                      {new Date(u.window_end).toISOString().slice(0, 10)}
                    </td>
                    <td className="px-3 py-2 font-mono text-[10px] text-muted-foreground">{u.id}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}
      </section>

      <section className="flex flex-col gap-3">
        <h2 className="font-display text-lg font-semibold">Faturas</h2>
        {error ? <p className="text-sm text-destructive">{String(error)}</p> : null}
        {loading && items.length === 0 ? (
          <p className="text-sm text-muted-foreground">A carregar…</p>
        ) : items.length === 0 ? (
          <Card className="border-dashed border-white/15 bg-card/40">
            <CardContent className="py-10 text-center text-sm text-muted-foreground">Sem faturas.</CardContent>
          </Card>
        ) : (
          <div className="flex flex-col gap-2">
            {items.map((inv) => (
              <Card key={inv.id} className="border-white/5">
                <CardContent className="flex flex-wrap items-center justify-between gap-3 py-4 text-sm">
                  <div>
                    <p className="font-mono text-xs">{inv.number}</p>
                    <p className="text-muted-foreground">
                      {(inv.amount_cents / 100).toLocaleString('pt-BR', {
                        style: 'currency',
                        currency: inv.currency || 'BRL',
                      })}
                    </p>
                  </div>
                  <Badge variant="secondary">{inv.status}</Badge>
                </CardContent>
              </Card>
            ))}
          </div>
        )}
      </section>

      <Button asChild variant="outline">
        <Link to="/">Voltar ao dashboard</Link>
      </Button>
    </div>
  )
}

export function XPortalServicesPage() {
  const [params] = useSearchParams()
  const kindFilter = params.get('kind') ?? ''
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const fetchList = useCallback(() => api.listMyServices(), [])
  const { data, error, loading, reload } = usePollingData(fetchList, 15_000)
  const [slug, setSlug] = useState('')
  const [kind, setKind] = useState(kindFilter || 'redis')
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')

  const entitled = useMemo(() => {
    if (!portal) return true
    const map: Record<string, string> = {
      mongo: 'xmongodb',
      redis: 'xredis',
      rabbitmq: 'xmq',
      lb: 'xlb',
      postgres: 'xpostgres',
    }
    const product = map[kind] ?? ''
    const row = portal.usage.find((u) => u.product === product)
    return row?.entitled ?? false
  }, [portal, kind])

  const items = (data?.items ?? []).filter((s) => !kindFilter || s.kind === kindFilter)

  async function onCreate(e: React.FormEvent) {
    e.preventDefault()
    setBusy(true)
    setMsg('')
    try {
      await api.createMyService({ slug, kind })
      setSlug('')
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  async function onDelete(s: ManagedService) {
    if (!confirm(`Apagar ${s.slug}?`)) return
    setBusy(true)
    try {
      await api.deleteMyService(s.slug)
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">SERVIÇOS</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">Serviços geridos</h1>
        <p className="text-sm text-muted-foreground">Instâncias do seu cliente (só na malha VPN).</p>
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      {msg && <p className="text-sm text-destructive">{msg}</p>}
      {!entitled ? (
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Fora do plano</CardTitle>
            <CardDescription>Este produto não está no seu plano actual.</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild>
              <Link to="/billing">Ver upgrade</Link>
            </Button>
          </CardContent>
        </Card>
      ) : (
        <form onSubmit={onCreate} className="flex flex-wrap items-end gap-3">
          <div className="space-y-1">
            <Label htmlFor="svc-slug">Slug</Label>
            <Input id="svc-slug" value={slug} onChange={(e) => setSlug(e.target.value)} required />
          </div>
          <div className="space-y-1">
            <Label htmlFor="svc-kind">Kind</Label>
            <select
              id="svc-kind"
              className="flex h-9 rounded-md border border-input bg-transparent px-3 text-sm"
              value={kind}
              onChange={(e) => setKind(e.target.value)}
            >
              <option value="mongo">mongo</option>
              <option value="redis">redis</option>
              <option value="rabbitmq">rabbitmq</option>
              <option value="lb">lb</option>
              <option value="postgres">postgres (PostgreSQL 16)</option>
            </select>
          </div>
          <Button type="submit" disabled={busy || !slug}>
            Criar
          </Button>
        </form>
      )}
      {loading && !data ? (
        <p className="text-sm text-muted-foreground">A carregar…</p>
      ) : (
        <div className="grid gap-2">
          {items.map((s) => (
            <Card key={s.id} className="border-white/5">
              <CardHeader className="flex flex-row items-center justify-between gap-2 py-3">
                <div className="min-w-0 flex-1">
                  <CardTitle className="font-mono text-base">{s.slug}</CardTitle>
                  <CardDescription>
                    {s.kind} · {s.status} · {s.endpoint || s.listen}
                  </CardDescription>
                  {s.kind === 'mongo' && s.status === 'ready' ? (
                    <>
                      <PortalMongoMetrics slug={s.slug} />
                      <PortalMongoExplorer slug={s.slug} />
                      <PortalMongoBackup slug={s.slug} />
                    </>
                  ) : null}
                </div>
                <Button variant="outline" size="sm" disabled={busy} onClick={() => onDelete(s)}>
                  Apagar
                </Button>
              </CardHeader>
            </Card>
          ))}
          {items.length === 0 && <p className="text-sm text-muted-foreground">Nenhum serviço.</p>}
        </div>
      )}
    </div>
  )
}

function PortalMongoMetrics({ slug }: { slug: string }) {
  const fetchMetrics = useCallback(() => api.getMyServiceMongoMetrics(slug), [slug])
  const { data } = usePollingData(fetchMetrics, 15_000)
  if (!data) return null
  const fmt = (n: number) => {
    if (!n) return '0 B'
    const u = ['B', 'KiB', 'MiB', 'GiB']
    let v = n
    let i = 0
    while (v >= 1024 && i < u.length - 1) {
      v /= 1024
      i++
    }
    return `${v < 10 && i > 0 ? v.toFixed(1) : Math.round(v)} ${u[i]}`
  }
  return (
    <p className="mt-2 font-mono text-xs text-muted-foreground">
      {data.connections.current}/{data.connections.available} conn · {fmt(data.data_size)} data ·{' '}
      {fmt(data.index_size)} idx
    </p>
  )
}

function PortalMongoExplorer({ slug }: { slug: string }) {
  const [open, setOpen] = useState(false)
  const [db, setDb] = useState('')
  const [coll, setColl] = useState('')
  const [dbs, setDbs] = useState<string[]>([])
  const [cols, setCols] = useState<{ name: string; count: number }[]>([])
  const [docs, setDocs] = useState<unknown[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  async function toggle() {
    if (open) {
      setOpen(false)
      return
    }
    setBusy(true)
    setErr('')
    try {
      const res = await api.listMyServiceMongoDatabases(slug)
      setDbs(res.items.map((d) => d.name))
      setOpen(true)
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  async function pickDb(name: string) {
    setDb(name)
    setColl('')
    setDocs(null)
    setBusy(true)
    setErr('')
    try {
      const res = await api.listMyServiceMongoCollections(slug, name)
      setCols(res.items)
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
      setCols([])
    } finally {
      setBusy(false)
    }
  }

  async function pickColl(name: string) {
    setColl(name)
    setBusy(true)
    setErr('')
    try {
      const res = await api.findMyServiceMongoDocs(slug, db, name, { filter: {}, skip: 0, limit: 20 })
      setDocs(res.items)
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
      setDocs(null)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mt-2">
      <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void toggle()}>
        {open ? 'Fechar explorer' : 'Explorar dados'}
      </Button>
      {err ? <p className="mt-1 text-xs text-destructive">{err}</p> : null}
      {open ? (
        <div className="mt-2 flex flex-col gap-2 rounded-md border border-white/10 p-2">
          <div className="flex flex-wrap gap-1">
            {dbs.map((n) => (
              <Button key={n} type="button" size="sm" variant={db === n ? 'default' : 'ghost'} onClick={() => void pickDb(n)}>
                {n}
              </Button>
            ))}
            {dbs.length === 0 ? <span className="text-xs text-muted-foreground">Sem databases.</span> : null}
          </div>
          {db ? (
            <div className="flex flex-wrap gap-1">
              {cols.map((c) => (
                <Button
                  key={c.name}
                  type="button"
                  size="sm"
                  variant={coll === c.name ? 'default' : 'outline'}
                  onClick={() => void pickColl(c.name)}
                >
                  {c.name}
                </Button>
              ))}
            </div>
          ) : null}
          {docs ? (
            <>
              <Button
                type="button"
                size="sm"
                variant="outline"
                className="self-start"
                onClick={() => downloadCsv(`${db}-${coll}-page.csv`, docsToCsv(docs))}
              >
                Export CSV
              </Button>
              <div className="flex flex-col gap-2">
                {docs.map((doc, i) => (
                  <MongoBsonView key={i} value={doc} />
                ))}
              </div>
            </>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

function PortalMongoBackup({ slug }: { slug: string }) {
  const [busy, setBusy] = useState('')
  const [msg, setMsg] = useState('')
  const [latest, setLatest] = useState('')

  async function refresh() {
    try {
      const res = await api.listMyServiceMongoBackups(slug)
      setLatest(res.items[0]?.id ?? '')
    } catch {
      /* ignore */
    }
  }

  async function onBackup() {
    setBusy('b')
    setMsg('')
    try {
      const res = await api.backupMyServiceMongo(slug)
      setMsg(`Backup ${res.id}`)
      setLatest(res.id)
    } catch (e) {
      setMsg(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy('')
    }
  }

  async function onRestore(dry: boolean) {
    if (!latest) return
    if (!dry && !window.confirm(`Restaurar ${latest}?`)) return
    setBusy(dry ? 'd' : 'r')
    setMsg('')
    try {
      await api.restoreMyServiceMongo(slug, dry ? { dry_run: true, id: latest } : { confirm: true, id: latest })
      setMsg(dry ? 'Dry-run OK' : 'Restore OK')
      await refresh()
    } catch (e) {
      setMsg(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="mt-2 flex flex-col gap-1">
      <div className="flex flex-wrap gap-1">
        <Button type="button" size="sm" variant="outline" disabled={!!busy} onClick={() => void onBackup()}>
          {busy === 'b' ? '…' : 'Backup'}
        </Button>
        <Button type="button" size="sm" variant="outline" disabled={!!busy || !latest} onClick={() => void onRestore(true)}>
          Dry-run
        </Button>
        <Button type="button" size="sm" variant="outline" disabled={!!busy || !latest} onClick={() => void onRestore(false)}>
          Restore
        </Button>
        <Button type="button" size="sm" variant="ghost" disabled={!!busy} onClick={() => void refresh()}>
          Listar
        </Button>
      </div>
      {latest ? <p className="font-mono text-[10px] text-muted-foreground">último: {latest}</p> : null}
      {msg ? <p className="text-[10px] text-muted-foreground">{msg}</p> : null}
    </div>
  )
}

export function XPortalXContainersPage() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const fetchList = useCallback(() => api.listMyXContainers(), [])
  const { data, error, loading, reload } = usePollingData(fetchList, 15_000)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const entitled = portal?.usage.find((u) => u.product === 'xcontainers')?.entitled ?? false

  async function onCreate(e: React.FormEvent) {
    e.preventDefault()
    setBusy(true)
    setMsg('')
    try {
      await api.createMyXContainer({ name })
      setName('')
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  async function onDelete(row: XContainer) {
    if (!confirm(`Apagar ${row.name}?`)) return
    setBusy(true)
    try {
      await api.deleteMyXContainer(row.name)
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XCONTAINERS</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">Containers</h1>
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      {msg && <p className="text-sm text-destructive">{msg}</p>}
      {!entitled ? (
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Fora do plano</CardTitle>
            <CardDescription>XCONTAINERS não está no seu plano.</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild>
              <Link to="/billing">Ver upgrade</Link>
            </Button>
          </CardContent>
        </Card>
      ) : (
        <form onSubmit={onCreate} className="flex flex-wrap items-end gap-3">
          <div className="space-y-1">
            <Label htmlFor="xc-name">Nome</Label>
            <Input id="xc-name" value={name} onChange={(e) => setName(e.target.value)} required />
          </div>
          <Button type="submit" disabled={busy || !name}>
            Criar
          </Button>
        </form>
      )}
      {loading && !data ? (
        <p className="text-sm text-muted-foreground">A carregar…</p>
      ) : (
        <div className="grid gap-2">
          {(data?.items ?? []).map((row) => (
            <Card key={row.id} className="border-white/5">
              <CardHeader className="flex flex-row items-center justify-between gap-2 py-3">
                <div>
                  <CardTitle className="font-mono text-base">{row.name}</CardTitle>
                  <CardDescription>
                    {row.status} · {row.url}
                  </CardDescription>
                </div>
                <Button variant="outline" size="sm" disabled={busy} onClick={() => onDelete(row)}>
                  Apagar
                </Button>
              </CardHeader>
            </Card>
          ))}
          {(data?.items ?? []).length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhum container.</p>
          )}
        </div>
      )}
    </div>
  )
}

function XEC2StatusBadge({ status }: { status: XEC2InstanceStatus }) {
  const variant =
    status === 'running' ? 'secondary' : status === 'error' || status === 'terminated' ? 'destructive' : 'outline'
  return <Badge variant={variant}>{status}</Badge>
}

function instanceIP(inst: XEC2Instance): string {
  return inst.ip_address || inst.private_ip || '—'
}

export function XPortalXEC2Page() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const fetchList = useCallback(() => api.listXEC2Instances(), [])
  const { data, error, loading, reload } = usePollingData(fetchList, 10_000)
  const fetchPlans = useCallback(() => api.listXEC2Plans(), [])
  const { data: plansData } = usePollingData(fetchPlans, 60_000)
  const fetchImages = useCallback(() => api.listXEC2Images(), [])
  const { data: imagesData } = usePollingData(fetchImages, 60_000)
  const fetchKeys = useCallback(() => api.listXEC2KeyPairs(), [])
  const { data: keysData } = usePollingData(fetchKeys, 60_000)

  const entitled = portal?.usage.find((u) => u.product === 'xec2')?.entitled ?? true

  const [name, setName] = useState('')
  const [planName, setPlanName] = useState('ec2.micro')
  const [imageId, setImageId] = useState('')
  const [hostname, setHostname] = useState('')
  const [userData, setUserData] = useState('')
  const [sshKeyId, setSshKeyId] = useState('')
  const [busy, setBusy] = useState('')
  const [msg, setMsg] = useState('')

  const [domainOpen, setDomainOpen] = useState(false)
  const [domainInst, setDomainInst] = useState<XEC2Instance | null>(null)
  const [domain, setDomain] = useState('')
  const [visibility, setVisibility] = useState('vpn')
  const [metaOpen, setMetaOpen] = useState(false)
  const [meta, setMeta] = useState<XEC2Metadata | null>(null)

  const plans = plansData?.items ?? []
  const images = imagesData?.items ?? []
  const keys = keysData?.items ?? []
  const selectedImage = images.find((img) => img.image_id === imageId)
  const osType = selectedImage?.os_type || 'linux'

  async function onCreate(e: React.FormEvent) {
    e.preventDefault()
    setBusy('create')
    setMsg('')
    try {
      await api.createXEC2Instance({
        name: name.trim(),
        plan_name: planName,
        os_type: osType,
        hostname: hostname.trim() || undefined,
        image_id: imageId || undefined,
        user_data: userData.trim() || undefined,
        ssh_key_id: sshKeyId ? Number(sshKeyId) : undefined,
      })
      setName('')
      setHostname('')
      setUserData('')
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy('')
    }
  }

  async function runAction(label: string, fn: () => Promise<unknown>) {
    setBusy(label)
    setMsg('')
    try {
      await fn()
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy('')
    }
  }

  async function openMeta(inst: XEC2Instance) {
    setBusy(`meta-${inst.id}`)
    setMsg('')
    try {
      const data = await api.getXEC2Metadata(inst.id)
      setMeta(data)
      setMetaOpen(true)
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy('')
    }
  }

  async function attachDomain() {
    if (!domainInst || !domain.trim()) return
    setBusy('domain')
    setMsg('')
    try {
      await api.attachXEC2Domain(domainInst.id, { domain: domain.trim(), visibility })
      setDomainOpen(false)
      setDomain('')
      await reload()
    } catch (err) {
      setMsg(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XEC2</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">XEC2 — Máquinas Virtuais KVM</h1>
        <p className="text-sm text-muted-foreground">VMs Linux/Windows na malha (1 IP .100 + XDNS).</p>
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      {msg && <p className="text-sm text-destructive">{msg}</p>}

      {!entitled ? (
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Fora do plano</CardTitle>
            <CardDescription>XEC2 não está no seu plano actual.</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild>
              <Link to="/billing">Ver upgrade</Link>
            </Button>
          </CardContent>
        </Card>
      ) : (
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Criar VM</CardTitle>
            <CardDescription>Nome, plano, imagem e opcionalmente hostname / user-data / SSH key.</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={onCreate} className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="xec2-name">Nome</Label>
                <Input id="xec2-name" value={name} onChange={(e) => setName(e.target.value)} required />
              </div>
              <div className="space-y-1">
                <Label htmlFor="xec2-plan">Plano</Label>
                <select
                  id="xec2-plan"
                  className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                  value={planName}
                  onChange={(e) => setPlanName(e.target.value)}
                >
                  {plans.map((p) => (
                    <option key={p.name} value={p.name}>
                      {p.name} · {p.vcpu} vCPU · {p.memory_mb || p.ram_mb} MB · {p.disk_gb} GB
                    </option>
                  ))}
                  {plans.length === 0 ? <option value="ec2.micro">ec2.micro</option> : null}
                </select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="xec2-image">Imagem</Label>
                <select
                  id="xec2-image"
                  className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                  value={imageId}
                  onChange={(e) => setImageId(e.target.value)}
                >
                  <option value="">(padrão do plano)</option>
                  {images.map((img) => (
                    <option key={img.image_id} value={img.image_id}>
                      {img.name} ({img.os_type}
                      {img.version ? ` ${img.version}` : ''})
                    </option>
                  ))}
                </select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="xec2-host">Hostname</Label>
                <Input
                  id="xec2-host"
                  value={hostname}
                  onChange={(e) => setHostname(e.target.value)}
                  placeholder="opcional"
                />
              </div>
              <div className="space-y-1 sm:col-span-2">
                <Label htmlFor="xec2-key">SSH Key</Label>
                <select
                  id="xec2-key"
                  className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                  value={sshKeyId}
                  onChange={(e) => setSshKeyId(e.target.value)}
                >
                  <option value="">(nenhuma)</option>
                  {keys.map((k) => (
                    <option key={k.id} value={String(k.id)}>
                      {k.name} · {k.fingerprint}
                    </option>
                  ))}
                </select>
              </div>
              <div className="space-y-1 sm:col-span-2">
                <Label htmlFor="xec2-ud">User Data (opcional)</Label>
                <Textarea
                  id="xec2-ud"
                  value={userData}
                  onChange={(e) => setUserData(e.target.value)}
                  rows={4}
                  placeholder="#!/bin/bash …"
                />
              </div>
              <div className="sm:col-span-2">
                <Button type="submit" disabled={!!busy || !name.trim()}>
                  {busy === 'create' ? 'A criar…' : 'Criar VM'}
                </Button>
              </div>
            </form>
          </CardContent>
        </Card>
      )}

      {loading && !data ? (
        <p className="text-sm text-muted-foreground">A carregar…</p>
      ) : (
        <div className="grid gap-3">
          {(data?.items ?? []).map((inst) => (
            <Card key={inst.id} className="border-white/5">
              <CardHeader className="flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <CardTitle className="font-mono text-base">{inst.name}</CardTitle>
                    <XEC2StatusBadge status={inst.status} />
                  </div>
                  <CardDescription className="mt-1">
                    {inst.plan_name} · IP {instanceIP(inst)} · host {inst.hostname || '—'} · {inst.os_type}
                  </CardDescription>
                  {(inst.vpn_domain || inst.public_domain) && (
                    <p className="mt-1 font-mono text-xs text-muted-foreground">
                      {inst.vpn_domain ? `vpn: ${inst.vpn_domain}` : null}
                      {inst.vpn_domain && inst.public_domain ? ' · ' : null}
                      {inst.public_domain ? `pub: ${inst.public_domain}` : null}
                    </p>
                  )}
                </div>
                <div className="flex flex-wrap gap-1">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!!busy || (inst.status !== 'stopped' && inst.status !== 'pending')}
                    onClick={() => void runAction(`start-${inst.id}`, () => api.startXEC2Instance(inst.id))}
                  >
                    Start
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!!busy || inst.status !== 'running'}
                    onClick={() => void runAction(`stop-${inst.id}`, () => api.stopXEC2Instance(inst.id))}
                  >
                    Stop
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!!busy || inst.status !== 'running'}
                    onClick={() => void runAction(`reboot-${inst.id}`, () => api.rebootXEC2Instance(inst.id))}
                  >
                    Reboot
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!!busy || inst.status === 'terminated'}
                    onClick={() => {
                      if (!confirm(`Terminar ${inst.name}?`)) return
                      void runAction(`term-${inst.id}`, () => api.terminateXEC2Instance(inst.id))
                    }}
                  >
                    Terminar
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={!!busy}
                    onClick={() => {
                      setDomainInst(inst)
                      setDomain('')
                      setVisibility('vpn')
                      setDomainOpen(true)
                    }}
                  >
                    Domínio
                  </Button>
                  <Button size="sm" variant="ghost" disabled={!!busy} onClick={() => void openMeta(inst)}>
                    Metadata
                  </Button>
                </div>
              </CardHeader>
            </Card>
          ))}
          {(data?.items ?? []).length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhuma instância XEC2.</p>
          )}
        </div>
      )}

      <Dialog open={domainOpen} onOpenChange={setDomainOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Anexar domínio</DialogTitle>
            <DialogDescription>
              Associar domínio a {domainInst?.name ?? 'VM'} (visibility vpn ou public).
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-3">
            <div className="space-y-1">
              <Label htmlFor="xec2-dom">Domínio</Label>
              <Input id="xec2-dom" value={domain} onChange={(e) => setDomain(e.target.value)} placeholder="app.exemplo.corp" />
            </div>
            <div className="space-y-1">
              <Label htmlFor="xec2-vis">Visibility</Label>
              <select
                id="xec2-vis"
                className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                value={visibility}
                onChange={(e) => setVisibility(e.target.value)}
              >
                <option value="vpn">vpn</option>
                <option value="public">public</option>
              </select>
            </div>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setDomainOpen(false)}>
              Cancelar
            </Button>
            <Button type="button" disabled={!!busy || !domain.trim()} onClick={() => void attachDomain()}>
              {busy === 'domain' ? '…' : 'Anexar'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={metaOpen} onOpenChange={setMetaOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Metadata</DialogTitle>
            <DialogDescription>Documento estável da instância (guest / operadores).</DialogDescription>
          </DialogHeader>
          {meta ? (
            <pre className="max-h-80 overflow-auto rounded-md border border-white/10 p-3 font-mono text-xs">
              {JSON.stringify(meta, null, 2)}
            </pre>
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  )
}
