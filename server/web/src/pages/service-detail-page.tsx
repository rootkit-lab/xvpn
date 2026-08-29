import { useCallback, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  api,
  ApiError,
  type ManagedService,
  type MongoDBRole,
  type ServiceMongoDatabase,
  type ServiceMongoMetrics,
  type ServiceMongoUser,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { ServiceStatusBadge } from '@/pages/services-page'
import { xgitPath } from '@/lib/xgit'

type Tab = 'overview' | 'databases' | 'users'

export function ServiceDetailPage() {
  const { slug = '' } = useParams()
  const { user } = useAuth()
  const navigate = useNavigate()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'managed')
  const canMongoWrite = isAdminRole(user?.role) // handler enforces managed|ProjectMember
  const fetchService = useCallback(() => api.getService(slug), [slug])
  const { data, loading, error, reload } = usePollingData(fetchService, 10_000)
  const [busy, setBusy] = useState('')
  const [once, setOnce] = useState('')
  const [tab, setTab] = useState<Tab>('overview')

  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  async function run(label: string, fn: () => Promise<ManagedService | { ok: boolean }>) {
    setBusy(label)
    try {
      const out = await fn()
      if ('password' in out && out.password) setOnce(out.password)
      toast.success('Atualizado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy('')
    }
  }

  const isMongo = data.kind === 'mongo'
  const listPath =
    data.kind === 'mongo'
      ? '/admin/xmongodb/instances'
      : data.kind === 'redis'
        ? '/admin/xredis/instances'
        : data.kind === 'rabbitmq'
          ? '/admin/xmq/instances'
          : data.kind === 'lb'
            ? '/admin/xlb/instances'
            : '/admin/xmongodb/instances'
  const listLabel =
    data.kind === 'mongo'
      ? 'XMONGODB'
      : data.kind === 'redis'
        ? 'XREDIS'
        : data.kind === 'rabbitmq'
          ? 'XMQ'
          : data.kind === 'lb'
            ? 'XLB'
            : 'Instâncias'

  return (
    <div className="flex flex-col gap-6">
      <p className="text-sm text-muted-foreground">
        <Link to={listPath} className="hover:underline">
          {listLabel}
        </Link>
        <span className="px-1.5">/</span>
        <span className="text-foreground">{data.slug}</span>
      </p>

      {isMongo ? (
        <div className="flex flex-wrap gap-2">
          {(
            [
              ['overview', 'Overview'],
              ['databases', 'Databases'],
              ['users', 'Database Users'],
            ] as const
          ).map(([id, label]) => (
            <Button key={id} type="button" size="sm" variant={tab === id ? 'default' : 'outline'} onClick={() => setTab(id)}>
              {label}
            </Button>
          ))}
        </div>
      ) : null}

      {tab === 'overview' || !isMongo ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{data.slug}</CardTitle>
            <CardDescription>
              {data.kind} · {data.host === 'local' ? 'este VPS' : data.mesh_hostname || 'malha'} · bind {data.bind}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3 text-sm">
            <div className="flex flex-wrap items-center gap-2">
              <ServiceStatusBadge status={data.status} />
              {data.project_slug ? (
                <Link to={xgitPath(data.project_slug)} className="hover:underline">
                  {data.project_slug}
                </Link>
              ) : null}
            </div>
            <p className="font-mono text-xs break-all">{data.endpoint}</p>
            {data.hostname ? (
              <p className="text-muted-foreground">
                {data.hostname} → {data.listen}:{data.port}
              </p>
            ) : null}
            {data.error ? <p className="text-destructive">{data.error}</p> : null}
            {isMongo && data.status === 'ready' ? <MongoMetricsCards slug={data.slug} /> : null}
            {once ? (
              <pre className="watch-complication overflow-x-auto rounded-[18px] p-4 font-mono text-xs">
                {`senha root (copie agora):\n${once}`}
              </pre>
            ) : (
              <p className="text-muted-foreground">A senha root só aparece na criação ou ao rotacionar.</p>
            )}
            {canWrite ? (
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" disabled={!!busy} onClick={() => void run('apply', () => api.applyService(data.slug))}>
                  {busy === 'apply' ? 'Aplicando…' : 'Reaplicar'}
                </Button>
                <Button type="button" variant="outline" disabled={!!busy} onClick={() => void run('rotate', () => api.rotateService(data.slug))}>
                  {busy === 'rotate' ? 'Gerando…' : 'Nova senha'}
                </Button>
                <Button type="button" variant="outline" disabled={!!busy} onClick={() => void run('stop', () => api.stopService(data.slug))}>
                  {busy === 'stop' ? 'Parando…' : 'Parar'}
                </Button>
                <Button
                  type="button"
                  variant="destructive"
                  disabled={!!busy}
                  onClick={() => {
                    if (!window.confirm(`Apagar ${data.slug}? A unit some deste host.`)) return
                    void (async () => {
                      setBusy('del')
                      try {
                        await api.deleteService(data.slug)
                        toast.success('Removido')
                        navigate(listPath)
                      } catch (err) {
                        toast.error(err instanceof ApiError ? err.message : 'Falha')
                      } finally {
                        setBusy('')
                      }
                    })()
                  }}
                >
                  Apagar
                </Button>
              </div>
            ) : null}
          </CardContent>
        </Card>
      ) : null}

      {isMongo && tab === 'databases' ? <MongoDatabasesPanel slug={data.slug} canWrite={canMongoWrite} /> : null}
      {isMongo && tab === 'users' ? <MongoUsersPanel slug={data.slug} canWrite={canMongoWrite} /> : null}
    </div>
  )
}

function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return '0 B'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let v = n
  let i = 0
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v < 10 && i > 0 ? v.toFixed(1) : Math.round(v)} ${units[i]}`
}

function MongoMetricsCards({ slug }: { slug: string }) {
  const fetchMetrics = useCallback(() => api.getServiceMongoMetrics(slug), [slug])
  const { data, loading, error } = usePollingData(fetchMetrics, 15_000)

  if (loading && !data) {
    return <Skeleton className="h-20 w-full" />
  }
  if (error) {
    return <p className="text-sm text-muted-foreground">Métricas indisponíveis: {error}</p>
  }
  if (!data) return null

  return <MetricsGrid data={data} />
}

function MetricsGrid({ data }: { data: ServiceMongoMetrics }) {
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="rounded-[18px] border border-white/5 p-3">
        <p className="text-xs text-muted-foreground">Conexões</p>
        <p className="mt-1 font-mono text-sm">
          {data.connections.current} current / {data.connections.available} available
        </p>
      </div>
      <div className="rounded-[18px] border border-white/5 p-3">
        <p className="text-xs text-muted-foreground">Storage</p>
        <p className="mt-1 font-mono text-sm">
          {formatBytes(data.data_size)} data · {formatBytes(data.index_size)} index
        </p>
        {data.storage_engine ? (
          <p className="mt-1 text-xs text-muted-foreground">{data.storage_engine}</p>
        ) : null}
      </div>
    </div>
  )
}

function MongoDatabasesPanel({ slug, canWrite }: { slug: string; canWrite: boolean }) {
  const fetchDbs = useCallback(() => api.listServiceMongoDatabases(slug), [slug])
  const { data, loading, reload } = usePollingData(fetchDbs, 15_000)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createServiceMongoDatabase(slug, name.trim())
      setName('')
      toast.success('Database criado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Databases</CardTitle>
        <CardDescription>Cria um DB vazio na instância (collection `_xvpn`).</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {canWrite ? (
          <form onSubmit={(e) => void submit(e)} className="flex flex-wrap items-end gap-3">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="db-name">Nome</Label>
              <Input id="db-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="appdata" required />
            </div>
            <Button type="submit" disabled={busy || !name.trim()}>
              {busy ? 'Criando…' : 'Criar'}
            </Button>
          </form>
        ) : null}
        {loading && !data ? <Skeleton className="h-16 w-full" /> : null}
        <ul className="flex flex-col gap-2 text-sm">
          {(data?.items ?? []).map((d: ServiceMongoDatabase) => (
            <li key={d.name} className="font-mono text-xs">
              {d.name}
            </li>
          ))}
          {data && data.items.length === 0 ? <li className="text-muted-foreground">Nenhum database ainda.</li> : null}
        </ul>
      </CardContent>
    </Card>
  )
}

function MongoUsersPanel({ slug, canWrite }: { slug: string; canWrite: boolean }) {
  const fetchUsers = useCallback(() => api.listServiceMongoUsers(slug), [slug])
  const { data, loading, reload } = usePollingData(fetchUsers, 15_000)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [db, setDb] = useState('')
  const [role, setRole] = useState<MongoDBRole>('readWrite')
  const [busy, setBusy] = useState(false)
  const [once, setOnce] = useState('')

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      const created = await api.createServiceMongoUser(slug, {
        username: username.trim(),
        password,
        roles: [{ role, db: db.trim() }],
      })
      setUsername('')
      setPassword('')
      setOnce(created.password ? `${created.password}\n${created.uri_hint ?? ''}` : '')
      toast.success('User criado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  async function revoke(u: string) {
    if (!window.confirm(`Revogar ${u}?`)) return
    try {
      await api.deleteServiceMongoUser(slug, u)
      toast.success('Revogado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Database Users</CardTitle>
        <CardDescription>
          Roles nativos Mongo (`read` / `readWrite` / `dbAdmin`). Senha só na criação. URI template sem senha no GET.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {canWrite ? (
          <form onSubmit={(e) => void submit(e)} className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="mu-user">Username</Label>
              <Input id="mu-user" value={username} onChange={(e) => setUsername(e.target.value)} required />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="mu-pass">Senha</Label>
              <Input id="mu-pass" type="password" value={password} onChange={(e) => setPassword(e.target.value)} minLength={8} required />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="mu-db">Database</Label>
              <Input id="mu-db" value={db} onChange={(e) => setDb(e.target.value)} placeholder="appdata" required />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label>Role</Label>
              <Select value={role} onValueChange={(v) => setRole(v as MongoDBRole)}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="read">read</SelectItem>
                  <SelectItem value="readWrite">readWrite</SelectItem>
                  <SelectItem value="dbAdmin">dbAdmin</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <Button type="submit" disabled={busy} className="sm:col-span-2 lg:col-span-4 w-fit">
              {busy ? 'Criando…' : 'Criar user'}
            </Button>
          </form>
        ) : null}
        {once ? (
          <pre className="watch-complication overflow-x-auto rounded-[18px] p-4 font-mono text-xs">{`copie agora:\n${once}`}</pre>
        ) : null}
        {loading && !data ? <Skeleton className="h-16 w-full" /> : null}
        <ul className="flex flex-col gap-3 text-sm">
          {(data?.items ?? []).map((u: ServiceMongoUser) => (
            <li key={u.username} className="flex flex-col gap-1 rounded-[14px] border border-border/40 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-medium">{u.username}</span>
                {canWrite ? (
                  <Button type="button" size="sm" variant="outline" onClick={() => void revoke(u.username)}>
                    Revogar
                  </Button>
                ) : null}
              </div>
              <p className="text-xs text-muted-foreground">
                {u.roles.map((r) => `${r.role}@${r.db}`).join(', ')}
              </p>
              {u.uri_hint ? <p className="font-mono text-xs break-all">{u.uri_hint}</p> : null}
            </li>
          ))}
          {data && data.items.length === 0 ? <li className="text-muted-foreground">Nenhum user ainda.</li> : null}
        </ul>
      </CardContent>
    </Card>
  )
}
