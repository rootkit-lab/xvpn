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
import { MongoBsonView } from '@/components/mongo-bson-view'
import { docsToCsv, downloadCsv } from '@/lib/mongo-csv'
import { Textarea } from '@/components/ui/textarea'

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
  const isPostgres = data.kind === 'postgres'
  const listPath =
    data.kind === 'mongo'
      ? '/admin/xmongodb/instances'
      : data.kind === 'redis'
        ? '/admin/xredis/instances'
        : data.kind === 'rabbitmq'
          ? '/admin/xmq/instances'
          : data.kind === 'lb'
            ? '/admin/xlb/instances'
            : data.kind === 'postgres'
              ? '/admin/xpostgres/instances'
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
            : data.kind === 'postgres'
              ? 'XPOSTGRES'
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
            {isPostgres && data.endpoint ? (
              <div className="rounded-md border border-white/10 p-3 text-xs">
                <p className="mb-1 text-muted-foreground">Connection URI (PostgreSQL)</p>
                <p className="font-mono break-all">
                  {data.password
                    ? `postgresql://postgres:${data.password}@${data.endpoint.replace(/^https?:\/\//, '')}/postgres`
                    : `postgresql://postgres@${data.endpoint.replace(/^https?:\/\//, '')}/postgres`}
                </p>
                {!data.password ? (
                  <p className="mt-1 text-muted-foreground">
                    A senha root só aparece na criação ou ao rotacionar — use o endpoint acima com a senha guardada.
                  </p>
                ) : null}
              </div>
            ) : null}
            {data.hostname ? (
              <p className="text-muted-foreground">
                {data.hostname} → {data.listen}:{data.port}
              </p>
            ) : null}
            {data.error ? <p className="text-destructive">{data.error}</p> : null}
            {isMongo && data.status === 'ready' ? <MongoMetricsCards slug={data.slug} /> : null}
            {isMongo && data.status === 'ready' ? (
              <MongoBackupPanel slug={data.slug} canWrite={canMongoWrite} />
            ) : null}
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

function MongoBackupPanel({ slug, canWrite }: { slug: string; canWrite: boolean }) {
  const fetchBackups = useCallback(() => api.listServiceMongoBackups(slug), [slug])
  const { data, loading, reload } = usePollingData(fetchBackups, 30_000)
  const [busy, setBusy] = useState('')

  async function runBackup() {
    setBusy('backup')
    try {
      const res = await api.backupServiceMongo(slug)
      toast.success(`Backup ${res.id}`)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no backup')
    } finally {
      setBusy('')
    }
  }

  async function runRestore(id: string, dryRun: boolean) {
    if (!dryRun && !window.confirm(`Restaurar ${id}? Isto substitui dados (mongorestore --drop).`)) return
    setBusy(id + (dryRun ? '-dry' : '-go'))
    try {
      await api.restoreServiceMongo(slug, dryRun ? { dry_run: true, id } : { confirm: true, id })
      toast.success(dryRun ? 'Dry-run OK' : 'Restore concluído')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no restore')
    } finally {
      setBusy('')
    }
  }

  const latest = data?.items?.[0]

  return (
    <div className="rounded-[18px] border border-white/5 p-3">
      <p className="text-xs text-muted-foreground">Backup (isolado por cliente)</p>
      <p className="mt-1 font-mono text-xs break-all text-muted-foreground">{data?.root ?? '…'}</p>
      {latest ? (
        <p className="mt-1 font-mono text-xs">último: {latest.id}</p>
      ) : (
        <p className="mt-1 text-xs text-muted-foreground">{loading ? 'A carregar…' : 'Nenhum snapshot.'}</p>
      )}
      {canWrite ? (
        <div className="mt-2 flex flex-wrap gap-2">
          <Button type="button" size="sm" variant="outline" disabled={!!busy} onClick={() => void runBackup()}>
            {busy === 'backup' ? 'A fazer backup…' : 'Backup agora'}
          </Button>
          {latest ? (
            <>
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={!!busy}
                onClick={() => void runRestore(latest.id, true)}
              >
                Restore dry-run
              </Button>
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={!!busy}
                onClick={() => void runRestore(latest.id, false)}
              >
                Restore…
              </Button>
            </>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

function docIdOf(doc: unknown): string {
  if (!doc || typeof doc !== 'object') return ''
  const id = (doc as Record<string, unknown>)._id
  if (typeof id === 'string') return id
  if (id && typeof id === 'object' && typeof (id as { $oid?: string }).$oid === 'string') {
    return (id as { $oid: string }).$oid
  }
  return String(id ?? '')
}

function MongoDatabasesPanel({ slug, canWrite }: { slug: string; canWrite: boolean }) {
  const fetchDbs = useCallback(() => api.listServiceMongoDatabases(slug), [slug])
  const { data, loading, reload } = usePollingData(fetchDbs, 15_000)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [db, setDb] = useState('')
  const [coll, setColl] = useState('')
  const [filterText, setFilterText] = useState('{}')
  const [skip, setSkip] = useState(0)
  const [docs, setDocs] = useState<unknown[] | null>(null)
  const [count, setCount] = useState<number | null>(null)
  const [cols, setCols] = useState<{ name: string; count: number }[]>([])
  const [exploring, setExploring] = useState(false)
  const [docDraft, setDocDraft] = useState('{\n  \n}')
  const [editId, setEditId] = useState('')
  const [indexes, setIndexes] = useState<Record<string, unknown>[] | null>(null)
  const [indexKeys, setIndexKeys] = useState('{"email":1}')
  const [indexName, setIndexName] = useState('')
  const [indexUnique, setIndexUnique] = useState(false)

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

  async function loadCollections(dbName: string) {
    setDb(dbName)
    setColl('')
    setDocs(null)
    setCount(null)
    setIndexes(null)
    setExploring(true)
    try {
      const res = await api.listServiceMongoCollections(slug, dbName)
      setCols(res.items)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao listar collections')
      setCols([])
    } finally {
      setExploring(false)
    }
  }

  async function loadIndexes(collection: string) {
    try {
      const res = await api.listServiceMongoIndexes(slug, db, collection)
      setIndexes(res.items)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao listar indexes')
      setIndexes([])
    }
  }

  async function runFind() {
    if (!db || !coll) return
    let filter: Record<string, unknown> = {}
    try {
      filter = JSON.parse(filterText || '{}') as Record<string, unknown>
      if (filter === null || Array.isArray(filter) || typeof filter !== 'object') {
        toast.error('Filter deve ser um object JSON')
        return
      }
    } catch {
      toast.error('Filter JSON inválido')
      return
    }
    setExploring(true)
    try {
      const [found, counted] = await Promise.all([
        api.findServiceMongoDocs(slug, db, coll, { filter, skip, limit: 20 }),
        api.countServiceMongoDocs(slug, db, coll, { filter }),
      ])
      setDocs(found.items)
      setCount(counted.count)
      void loadIndexes(coll)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no find')
    } finally {
      setExploring(false)
    }
  }

  async function insertDoc() {
    let document: Record<string, unknown>
    try {
      document = JSON.parse(docDraft) as Record<string, unknown>
      if (!document || Array.isArray(document) || typeof document !== 'object') {
        toast.error('Documento deve ser object JSON')
        return
      }
    } catch {
      toast.error('JSON inválido')
      return
    }
    setBusy(true)
    try {
      await api.insertServiceMongoDoc(slug, db, coll, document)
      toast.success('Documento inserido')
      setDocDraft('{\n  \n}')
      void runFind()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no insert')
    } finally {
      setBusy(false)
    }
  }

  async function saveEdit() {
    if (!editId) return
    let document: Record<string, unknown>
    try {
      document = JSON.parse(docDraft) as Record<string, unknown>
    } catch {
      toast.error('JSON inválido')
      return
    }
    setBusy(true)
    try {
      await api.replaceServiceMongoDoc(slug, db, coll, editId, document)
      toast.success('Documento actualizado')
      setEditId('')
      setDocDraft('{\n  \n}')
      void runFind()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no replace')
    } finally {
      setBusy(false)
    }
  }

  async function removeDoc(id: string) {
    if (!window.confirm(`Apagar documento ${id}?`)) return
    setBusy(true)
    try {
      await api.deleteServiceMongoDoc(slug, db, coll, id)
      toast.success('Documento apagado')
      void runFind()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no delete')
    } finally {
      setBusy(false)
    }
  }

  async function createIndex() {
    let keys: Record<string, unknown>
    try {
      keys = JSON.parse(indexKeys) as Record<string, unknown>
    } catch {
      toast.error('Keys JSON inválido')
      return
    }
    setBusy(true)
    try {
      await api.createServiceMongoIndex(slug, db, coll, {
        keys,
        name: indexName.trim() || undefined,
        unique: indexUnique,
      })
      toast.success('Index criado')
      void loadIndexes(coll)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha create index')
    } finally {
      setBusy(false)
    }
  }

  async function dropIndex(name: string) {
    if (name === '_id_') return
    if (!window.confirm(`Dropar index ${name}?`)) return
    setBusy(true)
    try {
      await api.dropServiceMongoIndex(slug, db, coll, name)
      toast.success('Index dropado')
      void loadIndexes(coll)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha drop index')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Databases</CardTitle>
        <CardDescription>Explora collections / documentos; CRUD e indexes com permissão manage.</CardDescription>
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
            <li key={d.name} className="flex items-center gap-2 font-mono text-xs">
              <button
                type="button"
                className={`underline-offset-2 hover:underline ${db === d.name ? 'text-primary' : ''}`}
                onClick={() => void loadCollections(d.name)}
              >
                {d.name}
              </button>
            </li>
          ))}
          {data && data.items.length === 0 ? <li className="text-muted-foreground">Nenhum database ainda.</li> : null}
        </ul>

        {db ? (
          <div className="flex flex-col gap-3 border-t border-border/40 pt-4">
            <p className="text-sm font-medium">Explorer · {db}</p>
            {exploring && cols.length === 0 && !docs ? <Skeleton className="h-10 w-full" /> : null}
            <div className="flex flex-wrap gap-2">
              {cols.map((c) => (
                <Button
                  key={c.name}
                  type="button"
                  size="sm"
                  variant={coll === c.name ? 'default' : 'outline'}
                  onClick={() => {
                    setColl(c.name)
                    setDocs(null)
                    setCount(null)
                    setIndexes(null)
                    setEditId('')
                    void loadIndexes(c.name)
                  }}
                >
                  {c.name}
                  <span className="ml-1 opacity-60">({c.count})</span>
                </Button>
              ))}
              {cols.length === 0 && !exploring ? (
                <p className="text-xs text-muted-foreground">Sem collections (ou DB vazio).</p>
              ) : null}
            </div>
            {coll ? (
              <div className="flex flex-col gap-2">
                <Label htmlFor="mongo-filter">Filter JSON</Label>
                <Input
                  id="mongo-filter"
                  className="font-mono text-xs"
                  value={filterText}
                  onChange={(e) => setFilterText(e.target.value)}
                />
                <div className="flex flex-wrap items-end gap-2">
                  <div className="flex flex-col gap-1">
                    <Label htmlFor="mongo-skip">Skip</Label>
                    <Input
                      id="mongo-skip"
                      type="number"
                      min={0}
                      className="w-24"
                      value={skip}
                      onChange={(e) => setSkip(Number(e.target.value) || 0)}
                    />
                  </div>
                  <Button type="button" disabled={exploring} onClick={() => void runFind()}>
                    {exploring ? 'Buscando…' : 'Buscar'}
                  </Button>
                  {docs && docs.length > 0 ? (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() =>
                        downloadCsv(`${db}-${coll}-page.csv`, docsToCsv(docs))
                      }
                    >
                      Export CSV
                    </Button>
                  ) : null}
                  {count !== null ? (
                    <span className="text-xs text-muted-foreground">count: {count}</span>
                  ) : null}
                </div>
                {docs ? (
                  <div className="flex flex-col gap-3">
                    {docs.map((doc, i) => {
                      const id = docIdOf(doc)
                      return (
                        <div key={id || i} className="rounded-md border border-border/40 p-2">
                          <div className="mb-1 flex flex-wrap gap-2">
                            {canWrite && id ? (
                              <>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  onClick={() => {
                                    setEditId(id)
                                    setDocDraft(JSON.stringify(doc, null, 2))
                                  }}
                                >
                                  Editar
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  disabled={busy}
                                  onClick={() => void removeDoc(id)}
                                >
                                  Apagar
                                </Button>
                              </>
                            ) : null}
                          </div>
                          <MongoBsonView value={doc} />
                        </div>
                      )
                    })}
                  </div>
                ) : null}

                {canWrite ? (
                  <div className="flex flex-col gap-2 border-t border-border/40 pt-3">
                    <Label htmlFor="mongo-doc">{editId ? `Replace · ${editId}` : 'Inserir documento'}</Label>
                    <Textarea
                      id="mongo-doc"
                      className="min-h-28 font-mono text-xs"
                      value={docDraft}
                      onChange={(e) => setDocDraft(e.target.value)}
                    />
                    <div className="flex flex-wrap gap-2">
                      {editId ? (
                        <>
                          <Button type="button" disabled={busy} onClick={() => void saveEdit()}>
                            Guardar replace
                          </Button>
                          <Button
                            type="button"
                            variant="outline"
                            onClick={() => {
                              setEditId('')
                              setDocDraft('{\n  \n}')
                            }}
                          >
                            Cancelar
                          </Button>
                        </>
                      ) : (
                        <Button type="button" disabled={busy} onClick={() => void insertDoc()}>
                          Inserir
                        </Button>
                      )}
                    </div>
                  </div>
                ) : null}

                {indexes ? (
                  <div className="flex flex-col gap-2 border-t border-border/40 pt-3">
                    <p className="text-sm font-medium">Indexes</p>
                    <ul className="flex flex-col gap-1 font-mono text-xs">
                      {indexes.map((idx, i) => {
                        const n = String(idx.name ?? `idx-${i}`)
                        return (
                          <li key={n} className="flex flex-wrap items-center gap-2">
                            <span>{n}</span>
                            <span className="text-muted-foreground">{JSON.stringify(idx.key)}</span>
                            {canWrite && n !== '_id_' ? (
                              <Button type="button" size="sm" variant="ghost" onClick={() => void dropIndex(n)}>
                                Drop
                              </Button>
                            ) : null}
                          </li>
                        )
                      })}
                    </ul>
                    {canWrite ? (
                      <div className="flex flex-wrap items-end gap-2">
                        <div className="flex flex-col gap-1">
                          <Label htmlFor="idx-keys">Keys JSON</Label>
                          <Input
                            id="idx-keys"
                            className="w-48 font-mono text-xs"
                            value={indexKeys}
                            onChange={(e) => setIndexKeys(e.target.value)}
                          />
                        </div>
                        <div className="flex flex-col gap-1">
                          <Label htmlFor="idx-name">Nome (opcional)</Label>
                          <Input id="idx-name" value={indexName} onChange={(e) => setIndexName(e.target.value)} />
                        </div>
                        <label className="flex items-center gap-1 text-xs">
                          <input
                            type="checkbox"
                            checked={indexUnique}
                            onChange={(e) => setIndexUnique(e.target.checked)}
                          />
                          unique
                        </label>
                        <Button type="button" disabled={busy} onClick={() => void createIndex()}>
                          Criar index
                        </Button>
                      </div>
                    ) : null}
                  </div>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : null}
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
