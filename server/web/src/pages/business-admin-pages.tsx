import { useCallback, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  api,
  ApiError,
  type ClientAccount,
  type ClientStatus,
  type Plan,
  type PlanEntitlement,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { formatDateTime } from '@/lib/format'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { AdminProductDashboard } from '@/pages/admin-product-dashboard'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { FilterBar } from '@/components/filter-bar'
import { DataTable, type DataTableColumn } from '@/components/data-table'

export function ClientsDashboard() {
  const fetchClients = useCallback(() => api.listClients({ page: 1, per_page: 100 }), [])
  const { data } = usePollingData(fetchClients, 30_000)
  const items = data?.items ?? []
  const by = (s: ClientStatus) => items.filter((c) => c.status === s).length
  return (
    <AdminProductDashboard
      kicker="CLIENTES"
      title="Contas comerciais"
      description="Prospects, activos e churn. Rede /26 e plano por cliente."
      stats={[
        { label: 'Activos', value: String(by('active')) },
        { label: 'Prospects', value: String(by('prospect')) },
        { label: 'Suspensos', value: String(by('suspended')) },
        { label: 'Churn', value: String(by('churned')) },
      ]}
      links={[
        { to: '/admin/clients/list', label: 'Clientes', description: 'Lista e detalhe.' },
        { to: '/admin/clients/waitlist', label: 'Lista de espera', description: 'Funil comercial.' },
        { to: '/admin/clients/settings', label: 'Configurações', description: 'Política do back office.' },
      ]}
    />
  )
}

export function ClientsListPage() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'business')
  const [page, setPage] = useState(1)
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<string>('all')
  const fetchClients = useCallback(
    () =>
      api.listClients({
        page,
        per_page: 25,
        q,
        status: status === 'all' ? undefined : status,
      }),
    [page, q, status],
  )
  const { data, loading, error, reload } = usePollingData(fetchClients, 20_000)
  const navigate = useNavigate()

  const columns: DataTableColumn<ClientAccount>[] = [
    { key: 'name', header: 'Cliente', cell: (c) => <span className="font-medium">{c.display_name}</span> },
    { key: 'slug', header: 'Slug', cell: (c) => <span className="font-mono text-xs">{c.slug}</span> },
    {
      key: 'status',
      header: 'Status',
      cell: (c) => <Badge variant="secondary">{c.status}</Badge>,
    },
    {
      key: 'plan',
      header: 'Plano',
      cell: (c) => c.subscription?.plan?.name ?? '—',
    },
    {
      key: 'net',
      header: 'Rede',
      cell: (c) => (c.network_id ? `#${c.network_id}` : '—'),
    },
  ]

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-end justify-between gap-4">
        <div>
          <p className="hud-label text-muted-foreground/70">CLIENTES</p>
          <h1 className="font-display mt-1 text-2xl font-semibold">Clientes</h1>
        </div>
        {canWrite ? <CreateClientDialog onCreated={reload} /> : null}
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      <FilterBar
        q={q}
        onQChange={(next) => {
          setQ(next)
          setPage(1)
        }}
        placeholder="Buscar slug ou nome"
      >
        {(['all', 'prospect', 'active', 'suspended', 'churned'] as const).map((s) => (
          <Button
            key={s}
            type="button"
            size="sm"
            variant={status === s ? 'default' : 'outline'}
            onClick={() => {
              setStatus(s)
              setPage(1)
            }}
          >
            {s === 'all' ? 'Todos' : s}
          </Button>
        ))}
      </FilterBar>
      <DataTable
        columns={columns}
        rows={data?.items ?? []}
        rowKey={(c) => c.id}
        loading={loading || !data}
        emptyTitle="Nenhum cliente neste filtro."
        page={data?.page ?? page}
        perPage={data?.per_page ?? 25}
        total={data?.total ?? 0}
        onPageChange={setPage}
        onRowClick={(c) => navigate(`/admin/clients/${c.id}`)}
      />
    </div>
  )
}

function CreateClientDialog({ onCreated }: { onCreated: () => void }) {
  const [open, setOpen] = useState(false)
  const [slug, setSlug] = useState('')
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createClient({ slug, display_name: name, status: 'prospect' })
      toast.success('Cliente criado')
      setOpen(false)
      setSlug('')
      setName('')
      onCreated()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar')
    } finally {
      setBusy(false)
    }
  }

  if (!open) {
    return (
      <Button type="button" onClick={() => setOpen(true)}>
        Novo cliente
      </Button>
    )
  }

  return (
    <Card className="w-full max-w-md border-white/10">
      <CardHeader>
        <CardTitle className="text-base">Novo cliente</CardTitle>
      </CardHeader>
      <CardContent>
        <form className="flex flex-col gap-3" onSubmit={onSubmit}>
          <div>
            <Label htmlFor="cli-slug">Slug</Label>
            <Input id="cli-slug" value={slug} onChange={(e) => setSlug(e.target.value)} required />
          </div>
          <div>
            <Label htmlFor="cli-name">Nome</Label>
            <Input id="cli-name" value={name} onChange={(e) => setName(e.target.value)} required />
          </div>
          <div className="flex gap-2">
            <Button type="submit" disabled={busy}>
              Criar
            </Button>
            <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
              Cancelar
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

export function ClientDetailPage() {
  const { id } = useParams()
  const clientId = Number(id)
  const fetchClient = useCallback(() => api.getClient(clientId), [clientId])
  const { data, error, reload } = usePollingData(fetchClient, 15_000)
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'business')

  if (!clientId) return <p className="text-destructive">id inválido</p>
  if (error) return <p className="text-destructive">{error}</p>
  if (!data) return <p className="text-muted-foreground">A carregar…</p>

  async function setStatus(status: ClientStatus) {
    try {
      await api.patchClient(clientId, { status })
      toast.success('Status actualizado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">CLIENTES</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">{data.display_name}</h1>
        <p className="mt-1 font-mono text-sm text-muted-foreground">{data.slug}</p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Badge>{data.status}</Badge>
        {data.network_id ? <Badge variant="secondary">rede #{data.network_id}</Badge> : null}
        {data.subscription?.plan ? <Badge variant="outline">{data.subscription.plan.name}</Badge> : null}
      </div>
      {canWrite ? (
        <div className="flex flex-wrap gap-2">
          {(['prospect', 'active', 'suspended', 'churned'] as ClientStatus[]).map((s) => (
            <Button key={s} size="sm" variant="outline" disabled={data.status === s} onClick={() => setStatus(s)}>
              {s}
            </Button>
          ))}
        </div>
      ) : null}
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Membros</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-2 text-sm">
          {(data.members ?? []).length === 0 ? (
            <p className="text-muted-foreground">Sem membros.</p>
          ) : (
            data.members?.map((m) => (
              <div key={m.id} className="flex justify-between border-b border-white/5 py-2">
                <span>{m.username ?? `user#${m.user_id}`}</span>
                <span className="text-muted-foreground">{m.role}</span>
              </div>
            ))
          )}
        </CardContent>
      </Card>
      <p className="text-xs text-muted-foreground">Criado {formatDateTime(data.created_at)}</p>
      <Link to="/admin/clients/list" className="text-sm text-primary hover:underline">
        Voltar à lista
      </Link>
    </div>
  )
}

export function PlansDashboard() {
  return (
    <AdminProductDashboard
      kicker="PLANOS"
      title="Planos e entitlements"
      description="Limites comerciais por produto (xvpn, xgit, containers, …)."
      links={[
        { to: '/admin/plans/list', label: 'Planos', description: 'CRUD de planos.' },
        { to: '/admin/plans/settings', label: 'Configurações', description: 'Política de planos.' },
      ]}
    />
  )
}

export function PlansListPage() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'business')
  const [page, setPage] = useState(1)
  const fetchPlans = useCallback(() => api.listPlans({ page, per_page: 25 }), [page])
  const { data, loading, error, reload } = usePollingData(fetchPlans, 30_000)

  const columns: DataTableColumn<Plan>[] = [
    { key: 'name', header: 'Nome', cell: (p) => <span className="font-medium">{p.name}</span> },
    { key: 'slug', header: 'Slug', cell: (p) => <span className="font-mono text-xs">{p.slug}</span> },
    {
      key: 'ents',
      header: 'Entitlements',
      cell: (p) => (
        <span className="text-xs text-muted-foreground">
          {(p.entitlements ?? []).map((e) => `${e.product}:${e.limit}`).join(', ') || '—'}
        </span>
      ),
    },
    {
      key: 'active',
      header: 'Activo',
      cell: (p) => <Badge variant={p.active ? 'default' : 'secondary'}>{p.active ? 'sim' : 'não'}</Badge>,
    },
  ]

  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-end justify-between gap-4">
        <div>
          <p className="hud-label text-muted-foreground/70">PLANOS</p>
          <h1 className="font-display mt-1 text-2xl font-semibold">Planos</h1>
        </div>
        {canWrite ? <CreatePlanForm onCreated={reload} /> : null}
      </div>
      {error && <p className="text-sm text-destructive">{error}</p>}
      <DataTable
        columns={columns}
        rows={data?.items ?? []}
        rowKey={(p) => p.id}
        loading={loading || !data}
        emptyTitle="Nenhum plano."
        page={data?.page ?? page}
        perPage={data?.per_page ?? 25}
        total={data?.total ?? 0}
        onPageChange={setPage}
      />
    </div>
  )
}

function CreatePlanForm({ onCreated }: { onCreated: () => void }) {
  const [slug, setSlug] = useState('')
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    const entitlements: PlanEntitlement[] = [
      { product: 'xvpn', limit: 5 },
      { product: 'xgit', limit: 10 },
    ]
    try {
      await api.createPlan({ slug, name, entitlements, active: true })
      toast.success('Plano criado')
      setSlug('')
      setName('')
      onCreated()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="flex flex-wrap items-end gap-2" onSubmit={onSubmit}>
      <div>
        <Label htmlFor="plan-slug">Slug</Label>
        <Input id="plan-slug" value={slug} onChange={(e) => setSlug(e.target.value)} required />
      </div>
      <div>
        <Label htmlFor="plan-name">Nome</Label>
        <Input id="plan-name" value={name} onChange={(e) => setName(e.target.value)} required />
      </div>
      <Button type="submit" disabled={busy}>
        Criar
      </Button>
    </form>
  )
}

export function BillingDashboard() {
  return (
    <AdminProductDashboard
      kicker="BILLING"
      title="Facturação"
      description="Faturas manuais a partir de UsageRecord (#57). Sem gateway."
      links={[
        { to: '/admin/billing/invoices', label: 'Faturas', description: 'Emitir, marcar pago e void.' },
        { to: '/admin/billing/settings', label: 'Configurações', description: 'Política de billing.' },
      ]}
    />
  )
}

function formatBRL(cents: number) {
  return (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })
}

export function BillingInvoicesStub() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'business')
  const [status, setStatus] = useState('all')
  const [clientId, setClientId] = useState('')
  const [periodStart, setPeriodStart] = useState(() => new Date(Date.now() - 30 * 864e5).toISOString().slice(0, 10))
  const [periodEnd, setPeriodEnd] = useState(() => new Date().toISOString().slice(0, 10))
  const [busy, setBusy] = useState(false)

  const fetchInvoices = useCallback(
    () =>
      api.listAdminInvoices({
        status: status === 'all' ? undefined : status,
        client_id: clientId ? Number(clientId) : undefined,
      }),
    [status, clientId],
  )
  const { data, loading, error, reload } = usePollingData(fetchInvoices, 20_000)
  const items = data?.items ?? []

  async function emitFromUsage(e: FormEvent) {
    e.preventDefault()
    const cid = Number(clientId)
    if (!cid) {
      toast.error('Informe client_id')
      return
    }
    setBusy(true)
    try {
      await api.createInvoiceFromUsage({
        client_id: cid,
        period_start: new Date(periodStart + 'T00:00:00Z').toISOString(),
        period_end: new Date(periodEnd + 'T23:59:59Z').toISOString(),
      })
      toast.success('Draft criada')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao emitir')
    } finally {
      setBusy(false)
    }
  }

  async function act(id: number, kind: 'issue' | 'paid' | 'void') {
    setBusy(true)
    try {
      if (kind === 'issue') await api.issueInvoice(id)
      else if (kind === 'paid') await api.markInvoicePaid(id)
      else await api.voidInvoice(id)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <div>
        <p className="hud-label text-muted-foreground/70">BILLING</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">Faturas</h1>
      </div>
      {canWrite ? (
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Emitir de usage</CardTitle>
          </CardHeader>
          <CardContent>
            <form className="flex flex-wrap items-end gap-3" onSubmit={emitFromUsage}>
              <div>
                <Label htmlFor="inv-client">client_id</Label>
                <Input
                  id="inv-client"
                  className="w-28"
                  value={clientId}
                  onChange={(e) => setClientId(e.target.value)}
                  required
                />
              </div>
              <div>
                <Label htmlFor="inv-from">De</Label>
                <Input id="inv-from" type="date" value={periodStart} onChange={(e) => setPeriodStart(e.target.value)} />
              </div>
              <div>
                <Label htmlFor="inv-to">Até</Label>
                <Input id="inv-to" type="date" value={periodEnd} onChange={(e) => setPeriodEnd(e.target.value)} />
              </div>
              <Button type="submit" disabled={busy}>
                Criar draft
              </Button>
            </form>
          </CardContent>
        </Card>
      ) : null}
      <div className="flex flex-wrap gap-2">
        {(['all', 'draft', 'issued', 'paid', 'void', 'overdue'] as const).map((s) => (
          <Button
            key={s}
            type="button"
            size="sm"
            variant={status === s ? 'default' : 'outline'}
            onClick={() => setStatus(s)}
          >
            {s === 'all' ? 'Todos' : s}
          </Button>
        ))}
      </div>
      {error ? <p className="text-sm text-destructive">{String(error)}</p> : null}
      {loading && items.length === 0 ? (
        <p className="text-sm text-muted-foreground">A carregar…</p>
      ) : items.length === 0 ? (
        <Card className="border-dashed border-white/15 bg-card/40">
          <CardContent className="py-10 text-center text-sm text-muted-foreground">Sem faturas.</CardContent>
        </Card>
      ) : (
        <div className="flex flex-col gap-2">
          {items.map((r) => (
            <Card key={r.id} className="border-white/5">
              <CardContent className="flex flex-wrap items-center justify-between gap-3 py-4 text-sm">
                <div>
                  <p className="font-mono text-xs">{r.number}</p>
                  <p>
                    cliente #{r.client_id} · {formatBRL(r.amount_cents)}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant="secondary">{r.status}</Badge>
                  {canWrite && r.status === 'draft' ? (
                    <Button size="sm" variant="outline" disabled={busy} onClick={() => void act(r.id, 'issue')}>
                      Emitir
                    </Button>
                  ) : null}
                  {canWrite && (r.status === 'issued' || r.status === 'overdue') ? (
                    <Button size="sm" variant="outline" disabled={busy} onClick={() => void act(r.id, 'paid')}>
                      Pago
                    </Button>
                  ) : null}
                  {canWrite && (r.status === 'draft' || r.status === 'issued' || r.status === 'overdue') ? (
                    <Button size="sm" variant="ghost" disabled={busy} onClick={() => void act(r.id, 'void')}>
                      Void
                    </Button>
                  ) : null}
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      )}
    </div>
  )
}

export function IAMDashboard() {
  const fetchUsers = useCallback(() => api.listUsers({ page: 1, per_page: 100 }), [])
  const fetchAudit = useCallback(() => api.listAudit({ page: 1, per_page: 8 }), [])
  const { data: users } = usePollingData(fetchUsers, 60_000)
  const { data: audit } = usePollingData(fetchAudit, 30_000)
  const items = users?.items ?? []
  const count = (role: string) => items.filter((u) => u.role === role).length

  return (
    <div className="flex flex-col gap-6">
      <AdminProductDashboard
        kicker="IAM"
        title="Identidade e acesso"
        description="Papéis de plataforma e auditoria. Escopos de produto ficam na ficha do admin."
        stats={[
          { label: 'Super admin', value: String(count('super_admin')) },
          { label: 'Admin', value: String(count('admin')) },
          { label: 'Viewer', value: String(count('viewer')) },
          { label: 'Member', value: String(count('member')) },
        ]}
        links={[
          { to: '/admin/users', label: 'Usuários', description: 'Contas e convites.' },
          { to: '/admin/iam/service-accounts', label: 'Service accounts', description: 'ApiKeys e bots CI.' },
          { to: '/admin/rbac', label: 'Papéis', description: 'Matriz de capacidades.' },
          { to: '/admin/audit', label: 'Auditoria', description: 'Eventos recentes.' },
          { to: '/admin/iam/settings', label: 'Configurações', description: 'Política de sessão/convite.' },
        ]}
      />
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Últimos eventos</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-2 text-sm">
          {(audit?.items ?? []).length === 0 ? (
            <p className="text-muted-foreground">Sem eventos.</p>
          ) : (
            audit?.items.map((e) => (
              <div key={e.id} className="flex justify-between gap-4 border-b border-white/5 py-2">
                <span>
                  <span className="font-medium">{e.actor}</span> · {e.action}
                </span>
                <span className="shrink-0 text-muted-foreground">{formatDateTime(e.created_at)}</span>
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  )
}
