import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import {
  api,
  type PortalDashboard,
  type PortalUsage,
  type ManagedService,
  type ServiceKind,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { MongoBsonView } from '@/components/mongo-bson-view'
import { docsToCsv, downloadCsv } from '@/lib/mongo-csv'
import { XEC2InstancesConsole, LaunchInstancePage, KeyPairsPage } from '@/components/xec2'
import { XContainersConsole, LaunchContainerPage } from '@/components/xcontainers'

/** Labels de produto no portal (cliente). */
const PRODUCT_LABEL: Record<string, string> = {
  xvpn: 'VPN',
  xgit: 'XGIT',
  xcontainers: 'XContainers',
  xmongodb: 'XMongoDB',
  xredis: 'XRedis',
  xmq: 'XMQ',
  xlb: 'XLB',
  xec2: 'XEC2',
  xpostgres: 'XPostgres',
  service_accounts: 'Service accounts',
}

const SERVICE_KIND_TABS: {
  kind: ServiceKind
  product: string
  label: string
}[] = [
  { kind: 'mongo', product: 'xmongodb', label: 'XMongoDB' },
  { kind: 'redis', product: 'xredis', label: 'XRedis' },
  { kind: 'postgres', product: 'xpostgres', label: 'XPostgres' },
  { kind: 'rabbitmq', product: 'xmq', label: 'XMQ' },
  { kind: 'lb', product: 'xlb', label: 'XLB' },
]

function productHref(u: PortalUsage): string | undefined {
  if (u.href?.startsWith('http')) return u.href
  switch (u.product) {
    case 'xvpn':
      return '/devices'
    case 'xec2':
      return '/xec2'
    case 'xcontainers':
      return '/xcontainers'
    case 'xmongodb':
      return '/services?tab=mongo'
    case 'xredis':
      return '/services?tab=redis'
    case 'xpostgres':
      return '/services?tab=postgres'
    case 'xmq':
      return '/services?tab=rabbitmq'
    case 'xlb':
      return '/services?tab=lb'
    case 'service_accounts':
      return '/account'
    default:
      return u.href
  }
}

function productCta(u: PortalUsage): string {
  if (!u.entitled) return 'Ver upgrade'
  switch (u.product) {
    case 'xvpn':
      return 'Gerir VPN'
    case 'xec2':
      return 'Abrir XEC2'
    case 'xcontainers':
      return 'Lançar container'
    case 'xmongodb':
    case 'xredis':
    case 'xpostgres':
    case 'xmq':
    case 'xlb':
      return 'Gerir serviço'
    case 'xgit':
      return 'Abrir XGIT'
    default:
      return 'Abrir'
  }
}

export function XPortalDashboardPage() {
  const { user } = useAuth()
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data, error, loading } = usePollingData(fetchPortal, 30_000)

  if (error) {
    return (
      <div className="flex flex-col gap-4">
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

function usageLimitLabel(u: PortalUsage): string {
  if (!u.entitled) return '—'
  return u.limit < 0 ? '∞' : String(u.limit)
}

function PortalProductCard({ u }: { u: PortalUsage }) {
  const label = PRODUCT_LABEL[u.product] ?? u.product.toUpperCase()
  const href = productHref(u)
  const cta = productCta(u)
  const limitLabel = usageLimitLabel(u)
  const upgradeHref = '/billing'

  const body = (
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
      <CardContent className="flex flex-col gap-3">
        <p className="text-xs text-muted-foreground">
          {u.entitled ? 'uso vs limite do plano' : 'Upgrade necessário'}
        </p>
        <Button size="sm" variant={u.entitled ? 'outline' : 'default'} className="w-fit" asChild>
          <span>{cta}</span>
        </Button>
      </CardContent>
    </Card>
  )

  const target = u.entitled ? href : upgradeHref
  if (!target) return body
  if (target.startsWith('http')) {
    return (
      <a href={target} className="block" target="_blank" rel="noreferrer">
        {body}
      </a>
    )
  }
  return (
    <Link to={target} className="block">
      {body}
    </Link>
  )
}

function PortalDashboardView({ data, username }: { data: PortalDashboard; username?: string }) {
  const compute = data.usage.filter((u) =>
    ['xvpn', 'xec2', 'xcontainers', 'xgit', 'service_accounts'].includes(u.product),
  )
  const managed = data.usage.filter((u) =>
    ['xmongodb', 'xredis', 'xpostgres', 'xmq', 'xlb'].includes(u.product),
  )
  const other = data.usage.filter(
    (u) => !compute.some((c) => c.product === u.product) && !managed.some((m) => m.product === u.product),
  )

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <span>
          {username ? (
            <>
              Olá, <span className="text-foreground">{username}</span>
            </>
          ) : (
            'Conta comercial'
          )}
        </span>
        <span aria-hidden>·</span>
        <span className="text-foreground">{data.client.display_name}</span>
        <span aria-hidden>·</span>
        <span>plano {data.plan?.name ?? '—'}</span>
        <Badge variant="secondary">{data.client.status}</Badge>
      </div>

      <section className="flex flex-col gap-3">
        <div>
          <h2 className="font-display text-lg font-semibold">Produtos</h2>
          <p className="text-xs text-muted-foreground">VPN, compute, forge e conta — atalho primário em cada card.</p>
        </div>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {compute.map((u) => (
            <PortalProductCard key={u.product} u={u} />
          ))}
        </div>
      </section>

      {managed.length > 0 ? (
        <section className="flex flex-col gap-3">
          <div>
            <h2 className="font-display text-lg font-semibold">Serviços geridos</h2>
            <p className="text-xs text-muted-foreground">XMongoDB, XRedis, XPostgres, XMQ, XLB.</p>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {managed.map((u) => (
              <PortalProductCard key={u.product} u={u} />
            ))}
          </div>
        </section>
      ) : null}

      {other.length > 0 ? (
        <section className="flex flex-col gap-3">
          <h2 className="font-display text-lg font-semibold">Outros</h2>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {other.map((u) => (
              <PortalProductCard key={u.product} u={u} />
            ))}
          </div>
        </section>
      ) : null}

      <section className="flex flex-wrap gap-2">
        <Button asChild variant="outline" size="sm">
          <Link to="/devices">Gerir VPN</Link>
        </Button>
        <Button asChild variant="outline" size="sm">
          <Link to="/xec2">Abrir XEC2</Link>
        </Button>
        <Button asChild variant="outline" size="sm">
          <Link to="/xcontainers">Abrir XContainers</Link>
        </Button>
        <Button asChild variant="outline" size="sm">
          <Link to="/services">Gerir serviços</Link>
        </Button>
        <Button asChild variant="outline" size="sm">
          <Link to="/account">Conta</Link>
        </Button>
        <Button asChild variant="outline" size="sm">
          <Link to="/billing">Faturas</Link>
        </Button>
      </section>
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
      <p className="text-sm text-muted-foreground">
        {data.client.display_name} · slug <span className="font-mono">{data.client.slug}</span> · papel{' '}
        {data.client.member_role ?? '—'}
      </p>
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Plano</CardTitle>
          <CardDescription>{data.plan?.name ?? 'Sem plano activo'}</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-2">
          {data.entitlements.map((e) => (
            <Badge key={e.product} variant="secondary">
              {PRODUCT_LABEL[e.product] ?? e.product}:{e.limit < 0 ? '∞' : e.limit}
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
  const [params, setParams] = useSearchParams()
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const fetchList = useCallback(() => api.listMyServices(), [])
  const { data, error, loading, reload } = usePollingData(fetchList, 15_000)

  const visibleTabs = useMemo(() => {
    if (!portal) return SERVICE_KIND_TABS
    const anyEntitled = SERVICE_KIND_TABS.some(
      (t) => portal.usage.find((u) => u.product === t.product)?.entitled,
    )
    if (!anyEntitled) return SERVICE_KIND_TABS
    return SERVICE_KIND_TABS.filter((t) => {
      const row = portal.usage.find((u) => u.product === t.product)
      return row?.entitled !== false
    })
  }, [portal])

  const tabFromUrl = params.get('tab') || params.get('kind') || ''
  const defaultTab =
    visibleTabs.find((t) => t.kind === tabFromUrl)?.kind ?? visibleTabs[0]?.kind ?? 'mongo'
  const [tab, setTab] = useState(defaultTab)

  useEffect(() => {
    if (visibleTabs.some((t) => t.kind === tabFromUrl)) {
      setTab(tabFromUrl as ServiceKind)
    }
  }, [tabFromUrl, visibleTabs])

  function onTabChange(next: string) {
    setTab(next as ServiceKind)
    const nextParams = new URLSearchParams(params)
    nextParams.set('tab', next)
    nextParams.delete('kind')
    setParams(nextParams, { replace: true })
  }

  const allItems = data?.items ?? []

  return (
    <div className="flex flex-col gap-4">
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Tabs value={tab} onValueChange={onTabChange}>
        <TabsList variant="line" className="flex h-auto w-full flex-wrap justify-start gap-1">
          {visibleTabs.map((t) => (
            <TabsTrigger key={t.kind} value={t.kind}>
              {t.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {visibleTabs.map((t) => {
          const entitled =
            portal?.usage.find((u) => u.product === t.product)?.entitled ?? true
          const items = allItems.filter((s) => s.kind === t.kind)
          return (
            <TabsContent key={t.kind} value={t.kind} className="mt-4">
              <ServiceKindPanel
                kind={t.kind}
                label={t.label}
                entitled={entitled}
                items={items}
                loading={loading && !data}
                reload={reload}
              />
            </TabsContent>
          )
        })}
      </Tabs>
    </div>
  )
}

function ServiceKindPanel({
  kind,
  label,
  entitled,
  items,
  loading,
  reload,
}: {
  kind: ServiceKind
  label: string
  entitled: boolean
  items: ManagedService[]
  loading: boolean
  reload: () => void | Promise<void>
}) {
  const [slug, setSlug] = useState('')
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')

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

  if (!entitled) {
    return (
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">{label} fora do plano</CardTitle>
          <CardDescription>Este produto não está no seu plano actual.</CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild>
            <Link to="/billing">Ver upgrade</Link>
          </Button>
        </CardContent>
      </Card>
    )
  }

  return (
    <div className="flex flex-col gap-4">
      {msg && <p className="text-sm text-destructive">{msg}</p>}
      <form onSubmit={(e) => void onCreate(e)} className="flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label htmlFor={`svc-slug-${kind}`}>Slug</Label>
          <Input
            id={`svc-slug-${kind}`}
            value={slug}
            onChange={(e) => setSlug(e.target.value)}
            required
            placeholder={`${kind}-app`}
          />
        </div>
        <Button type="submit" disabled={busy || !slug}>
          Criar {label}
        </Button>
      </form>
      {loading ? (
        <p className="text-sm text-muted-foreground">A carregar…</p>
      ) : (
        <div className="grid gap-2">
          {items.map((s) => (
            <Card key={s.id} className="border-white/5">
              <CardHeader className="flex flex-row items-center justify-between gap-2 py-3">
                <div className="min-w-0 flex-1">
                  <CardTitle className="font-mono text-base">{s.slug}</CardTitle>
                  <CardDescription>
                    {label} · {s.status} · {s.endpoint || s.listen}
                  </CardDescription>
                  {s.kind === 'mongo' && s.status === 'ready' ? (
                    <>
                      <PortalMongoMetrics slug={s.slug} />
                      <PortalMongoExplorer slug={s.slug} />
                      <PortalMongoBackup slug={s.slug} />
                    </>
                  ) : null}
                </div>
                <Button variant="outline" size="sm" disabled={busy} onClick={() => void onDelete(s)}>
                  Apagar
                </Button>
              </CardHeader>
            </Card>
          ))}
          {items.length === 0 && (
            <p className="text-sm text-muted-foreground">Nenhuma instância {label}.</p>
          )}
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
  const entitled = portal?.usage.find((u) => u.product === 'xcontainers')?.entitled ?? false

  return (
    <XContainersConsole
      allowLaunch
      canManage
      entitled={entitled}
      entitledFallback={
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Fora do plano</CardTitle>
            <CardDescription>XContainers não está no seu plano.</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild>
              <Link to="/billing">Ver upgrade</Link>
            </Button>
          </CardContent>
        </Card>
      }
    />
  )
}

export function XPortalXContainersLaunchPage() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const entitled = portal?.usage.find((u) => u.product === 'xcontainers')?.entitled ?? false

  if (!entitled) {
    return (
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Fora do plano</CardTitle>
          <CardDescription>XContainers não está no seu plano.</CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild>
            <Link to="/billing">Ver upgrade</Link>
          </Button>
        </CardContent>
      </Card>
    )
  }

  return <LaunchContainerPage />
}

/** Header vem do PageHeading do shell — não repetir kicker/h1 aqui. */
export function XPortalXEC2Page() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const entitled = portal?.usage.find((u) => u.product === 'xec2')?.entitled ?? true

  return (
    <XEC2InstancesConsole
      allowLaunch
      canManage
      entitled={entitled}
      entitledFallback={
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
      }
    />
  )
}

export function XPortalXEC2LaunchPage() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal } = usePollingData(fetchPortal, 60_000)
  const entitled = portal?.usage.find((u) => u.product === 'xec2')?.entitled ?? true

  if (!entitled) {
    return (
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
    )
  }

  return <LaunchInstancePage />
}

export function XPortalXEC2KeyPairsPage() { return <KeyPairsPage /> }
