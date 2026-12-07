import { useCallback, useMemo, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { Monitor, Play, Square, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import {
  api,
  ApiError,
  type User,
  type XVDIConnectInfo,
  type XVDIWorkspace,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { XEC2StatusBadge } from '@/components/xec2/status-badge'

export type XVDIAdminSection = 'workspaces' | 'images'

export function XVDIAdminPage({ section }: { section: XVDIAdminSection }) {
  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XVDI</p>
        <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">
          {section === 'workspaces' ? 'Estações' : 'Golden images'}
        </h1>
        <p className="mt-1 text-sm text-muted-foreground">
          {section === 'workspaces'
            ? 'Estações de trabalho geridas (scope=all). Connect só via VPN.'
            : 'Imagens ami-xvdi-* do catálogo XEC2 (leitura).'}
        </p>
      </div>
      <nav className="flex flex-wrap gap-2">
        {(
          [
            ['workspaces', 'Workspaces', '/admin/xvdi/workspaces'],
            ['images', 'Images', '/admin/xvdi/images'],
          ] as const
        ).map(([id, label, to]) => (
          <Button key={id} asChild size="sm" variant={section === id ? 'default' : 'outline'}>
            <Link to={to}>{label}</Link>
          </Button>
        ))}
      </nav>
      {section === 'workspaces' ? <XVDIWorkspacesAdmin /> : <XVDIImagesAdmin />}
    </div>
  )
}

function XVDIWorkspacesAdmin() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'compute')
  const fetchList = useCallback(() => api.listXVDIWorkspaces({ scope: 'all' }), [])
  const { data, loading, error, reload } = usePollingData(fetchList, 15_000)
  const fetchUsers = useCallback(() => api.listUsers({ per_page: 100 }), [])
  const { data: usersPage } = usePollingData(fetchUsers, 120_000)
  const users = usersPage?.items ?? []
  const userById = useMemo(() => {
    const m = new Map<number, User>()
    for (const u of users) m.set(u.id, u)
    return m
  }, [users])

  const [name, setName] = useState('')
  const [ownerId, setOwnerId] = useState('')
  const [planName, setPlanName] = useState('ec2.small')
  const [busy, setBusy] = useState(false)

  async function onCreate(e: FormEvent) {
    e.preventDefault()
    if (!canWrite) return
    const slug = name.trim().toLowerCase()
    if (!slug) {
      toast.error('Nome obrigatório')
      return
    }
    setBusy(true)
    try {
      const body: { name: string; plan_name: string; owner_user_id?: number } = {
        name: slug,
        plan_name: planName || 'ec2.small',
      }
      const oid = Number(ownerId)
      if (oid > 0) body.owner_user_id = oid
      await api.createXVDIWorkspace(body)
      toast.success('Estação a provisionar')
      setName('')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar')
    } finally {
      setBusy(false)
    }
  }

  async function act(
    label: string,
    fn: () => Promise<unknown>,
  ) {
    if (!canWrite) return
    setBusy(true)
    try {
      await fn()
      toast.success(label)
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  async function onConnect(ws: XVDIWorkspace) {
    try {
      const info = await api.connectXVDIWorkspace(ws.id)
      openXVDIConnect(info)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no connect')
    }
  }

  if (loading && !data) return <Skeleton className="h-48 w-full" data-testid="xvdi-workspaces-loading" />
  if (error) {
    return (
      <div className="flex flex-col gap-2" data-testid="xvdi-workspaces-error">
        <p className="text-sm text-destructive">{error}</p>
        <Button size="sm" variant="outline" onClick={() => void reload()}>
          Retry
        </Button>
      </div>
    )
  }

  const items = (data?.items ?? []).filter((w) => !w.terminated_at)

  return (
    <div className="grid gap-6 lg:grid-cols-[1fr_280px]">
      <div className="flex flex-col gap-3">
        {items.length === 0 ? (
          <Card className="border-white/5" data-testid="xvdi-workspaces-empty">
            <CardHeader>
              <CardTitle className="text-base">Nenhuma estação</CardTitle>
              <CardDescription>Crie a primeira à direita.</CardDescription>
            </CardHeader>
          </Card>
        ) : (
          <div className="overflow-x-auto rounded-lg border border-white/5" data-testid="xvdi-workspaces-table">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-white/5 text-xs text-muted-foreground">
                <tr>
                  <th className="px-3 py-2 font-medium">Nome</th>
                  <th className="px-3 py-2 font-medium">Imagem</th>
                  <th className="px-3 py-2 font-medium">Dono</th>
                  <th className="px-3 py-2 font-medium">Estado</th>
                  <th className="px-3 py-2 font-medium">Acções</th>
                </tr>
              </thead>
              <tbody>
                {items.map((ws) => {
                  const owner = userById.get(ws.owner_user_id)
                  return (
                    <tr key={ws.id} className="border-b border-white/5 last:border-0">
                      <td className="px-3 py-2 font-mono">{ws.name}</td>
                      <td className="px-3 py-2 font-mono text-xs text-muted-foreground">{ws.image_id}</td>
                      <td className="px-3 py-2">
                        {owner?.username ?? `#${ws.owner_user_id}`}
                      </td>
                      <td className="px-3 py-2">
                        {ws.status ? <XEC2StatusBadge status={ws.status} /> : '—'}
                      </td>
                      <td className="px-3 py-2">
                        <div className="flex flex-wrap gap-1">
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={ws.status !== 'running'}
                            onClick={() => void onConnect(ws)}
                            title="Conectar via VPN"
                          >
                            <Monitor className="size-3.5" />
                          </Button>
                          {ws.status === 'stopped' || ws.status === 'error' ? (
                            <Button
                              size="sm"
                              variant="outline"
                              disabled={!canWrite || busy}
                              onClick={() => void act('Iniciada', () => api.startXVDIWorkspace(ws.id))}
                            >
                              <Play className="size-3.5" />
                            </Button>
                          ) : null}
                          {ws.status === 'running' ? (
                            <Button
                              size="sm"
                              variant="outline"
                              disabled={!canWrite || busy}
                              onClick={() => void act('Parada', () => api.stopXVDIWorkspace(ws.id))}
                            >
                              <Square className="size-3.5" />
                            </Button>
                          ) : null}
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={!canWrite || busy}
                            onClick={() => {
                              if (!confirm(`Terminar ${ws.name}?`)) return
                              void act('Terminada', () => api.terminateXVDIWorkspace(ws.id))
                            }}
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <Card className="h-fit border-white/5 lg:sticky lg:top-4">
        <CardHeader>
          <CardTitle className="text-base">Nova estação</CardTitle>
          <CardDescription>Atribui a um utilizador IAM.</CardDescription>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-3" onSubmit={(e) => void onCreate(e)}>
            <div className="space-y-1.5">
              <Label htmlFor="xvdi-name">Nome</Label>
              <Input
                id="xvdi-name"
                className="font-mono"
                placeholder="ws-ana"
                value={name}
                onChange={(e) => setName(e.target.value)}
                disabled={!canWrite || busy}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="xvdi-owner">Dono</Label>
              <select
                id="xvdi-owner"
                className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                value={ownerId}
                onChange={(e) => setOwnerId(e.target.value)}
                disabled={!canWrite || busy}
              >
                <option value="">Eu (operador)</option>
                {users.map((u) => (
                  <option key={u.id} value={u.id}>
                    {u.username} ({u.role})
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="xvdi-plan">Plano</Label>
              <Input
                id="xvdi-plan"
                className="font-mono"
                value={planName}
                onChange={(e) => setPlanName(e.target.value)}
                disabled={!canWrite || busy}
              />
            </div>
            <p className="text-xs text-muted-foreground">Imagem: ami-xvdi-ubuntu-2404</p>
            <Button type="submit" disabled={!canWrite || busy}>
              Criar
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}

function XVDIImagesAdmin() {
  const fetchImages = useCallback(() => api.listXEC2Images(), [])
  const { data, loading, error } = usePollingData(fetchImages, 60_000)
  if (loading && !data) return <Skeleton className="h-32 w-full" />
  if (error) return <p className="text-sm text-destructive">{error}</p>
  const items = (data?.items ?? []).filter((img) => img.image_id?.startsWith('ami-xvdi-'))
  if (items.length === 0) {
    return (
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Sem golden images</CardTitle>
          <CardDescription>
            Corra <code className="font-mono text-xs">scripts/xec2-fetch-images.sh --xvdi</code> no host.
          </CardDescription>
        </CardHeader>
      </Card>
    )
  }
  return (
    <div className="grid gap-2 sm:grid-cols-2" data-testid="xvdi-images-list">
      {items.map((img) => (
        <Card key={img.image_id} className="border-white/5">
          <CardHeader className="pb-2">
            <CardTitle className="font-mono text-base">{img.image_id}</CardTitle>
            <CardDescription>
              {img.name || img.distro || 'XVDI'} · min {img.min_disk_gb ?? '—'} GB / {img.min_ram_mb ?? '—'} MB
            </CardDescription>
          </CardHeader>
        </Card>
      ))}
    </div>
  )
}

/** Open VNC console (portal/admin) or show RDP host — never public bind.
 *  pending stations deep-link with ?wait=1 so the console shows Booting… */
export function openXVDIConnect(info: XVDIConnectInfo) {
  const booting = info.status === 'pending'
  if (!info.available && !booting) {
    toast.error(info.note || 'Estação não está running')
    return
  }
  if (info.method === 'vnc' && info.instance_id) {
    const onAdmin = window.location.pathname.startsWith('/admin')
    const base = onAdmin
      ? `/admin/xec2/instances/${info.instance_id}/vnc`
      : `/xec2/instances/${info.instance_id}/vnc`
    const path = booting ? `${base}?wait=1` : base
    window.open(path, '_blank', 'noopener,noreferrer')
    return
  }
  if (info.method === 'rdp') {
    toast.message(`RDP via VPN: ${info.rdp_host || '—'}:${info.rdp_port || 3389}`, {
      description: info.note,
    })
    return
  }
  toast.message(info.note || 'Connect')
}
