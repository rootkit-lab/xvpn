import { useCallback, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import {
  api,
  ApiError,
  type XEC2Instance,
  type XEC2InstanceStatus,
  type XEC2SecurityGroup,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'

export type XEC2AdminSection = 'instances' | 'plans' | 'security-groups'

function StatusBadge({ status }: { status: XEC2InstanceStatus }) {
  const variant =
    status === 'running' ? 'secondary' : status === 'error' || status === 'terminated' ? 'destructive' : 'outline'
  return <Badge variant={variant}>{status}</Badge>
}

function instanceIP(inst: XEC2Instance): string {
  return inst.ip_address || inst.private_ip || '—'
}

export function XEC2AdminPage({ section }: { section: XEC2AdminSection }) {
  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XEC2</p>
        <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">
          {section === 'instances' ? 'Instâncias' : section === 'plans' ? 'Planos & Quotas' : 'Security Groups'}
        </h1>
        <p className="mt-1 text-sm text-muted-foreground">
          {section === 'instances'
            ? 'VMs KVM de todos os clientes (scope=all).'
            : section === 'plans'
              ? 'Catálogo de SKUs e orçamento do host nc-ph-3726.'
              : 'Grupos e regras (default-deny).'}
        </p>
      </div>
      <nav className="flex flex-wrap gap-2">
        {(
          [
            ['instances', 'Instâncias', '/admin/xec2/instances'],
            ['plans', 'Planos & Quotas', '/admin/xec2/plans'],
            ['security-groups', 'Security Groups', '/admin/xec2/security-groups'],
          ] as const
        ).map(([id, label, to]) => (
          <Button key={id} asChild size="sm" variant={section === id ? 'default' : 'outline'}>
            <Link to={to}>{label}</Link>
          </Button>
        ))}
      </nav>
      {section === 'instances' ? <XEC2InstancesAdmin /> : null}
      {section === 'plans' ? <XEC2PlansAdmin /> : null}
      {section === 'security-groups' ? <XEC2SecurityGroupsAdmin /> : null}
    </div>
  )
}

function XEC2InstancesAdmin() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'compute')
  const fetchList = useCallback(() => api.listXEC2Instances({ scope: 'all' }), [])
  const { data, loading, reload, error } = usePollingData(fetchList, 10_000)
  const [busy, setBusy] = useState('')

  async function run(label: string, fn: () => Promise<unknown>) {
    setBusy(label)
    try {
      await fn()
      toast.success('Atualizado')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy('')
    }
  }

  if (loading && !data) return <Skeleton className="h-48 w-full" />
  if (error) return <p className="text-sm text-destructive">{error}</p>

  const items = data?.items ?? []

  return (
    <div className="flex flex-col gap-3">
      {items.map((inst) => (
        <Card key={inst.id} className="border-white/5">
          <CardHeader className="flex flex-col gap-3 py-4 sm:flex-row sm:items-start sm:justify-between">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="font-mono text-base">{inst.name}</CardTitle>
                <StatusBadge status={inst.status} />
                <Badge variant="outline">client #{inst.client_id}</Badge>
              </div>
              <CardDescription className="mt-1">
                {inst.plan_name} · IP {instanceIP(inst)} · {inst.hostname || '—'} · {inst.os_type}
              </CardDescription>
            </div>
            {canWrite ? (
              <div className="flex flex-wrap gap-1">
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!!busy || (inst.status !== 'stopped' && inst.status !== 'pending')}
                  onClick={() => void run(`start-${inst.id}`, () => api.startXEC2Instance(inst.id))}
                >
                  Start
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!!busy || inst.status !== 'running'}
                  onClick={() => void run(`stop-${inst.id}`, () => api.stopXEC2Instance(inst.id))}
                >
                  Stop
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!!busy || inst.status !== 'running'}
                  onClick={() => void run(`reboot-${inst.id}`, () => api.rebootXEC2Instance(inst.id))}
                >
                  Reboot
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!!busy || inst.status === 'terminated'}
                  onClick={() => {
                    if (!confirm(`Terminar ${inst.name}?`)) return
                    void run(`term-${inst.id}`, () => api.terminateXEC2Instance(inst.id))
                  }}
                >
                  Terminar
                </Button>
              </div>
            ) : null}
          </CardHeader>
        </Card>
      ))}
      {items.length === 0 ? <p className="text-sm text-muted-foreground">Nenhuma instância.</p> : null}
    </div>
  )
}

function XEC2PlansAdmin() {
  const fetchPlans = useCallback(() => api.listXEC2Plans(), [])
  const { data, loading, error } = usePollingData(fetchPlans, 60_000)
  const fetchInstances = useCallback(() => api.listXEC2Instances({ scope: 'all' }), [])
  const { data: instancesData } = usePollingData(fetchInstances, 20_000)

  if (loading && !data) return <Skeleton className="h-48 w-full" />
  if (error) return <p className="text-sm text-destructive">{error}</p>

  const active = (instancesData?.items ?? []).filter((i) => i.status !== 'terminated')
  const usedVcpu = active.reduce((sum, i) => sum + (i.vcpu ?? 0), 0)
  const usedRam = active.reduce((sum, i) => sum + (i.memory_mb ?? 0), 0)
  const usedDisk = active.reduce((sum, i) => sum + (i.disk_gb ?? 0), 0)

  return (
    <div className="flex flex-col gap-4">
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Host {data?.host ?? 'nc-ph-3726'}</CardTitle>
          <CardDescription>Orçamento alocável (Σ VMs não terminated).</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-2 text-sm sm:grid-cols-3">
          <p>
            vCPU: <span className="font-mono">{usedVcpu}</span> / {data?.max_vcpu ?? '—'}
          </p>
          <p>
            RAM: <span className="font-mono">{usedRam}</span> / {data?.max_memory_mb ?? '—'} MB
          </p>
          <p>
            Disco: <span className="font-mono">{usedDisk}</span> / {data?.max_disk_gb ?? '—'} GB
          </p>
        </CardContent>
      </Card>
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
        {(data?.items ?? []).map((plan) => (
          <Card key={plan.name} className="border-white/5">
            <CardHeader className="pb-2">
              <CardTitle className="font-mono text-base">{plan.name}</CardTitle>
              <CardDescription>
                {plan.vcpu} vCPU · {plan.memory_mb || plan.ram_mb} MB · {plan.disk_gb} GB
              </CardDescription>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">
              OS: {(plan.os_types || plan.allowed_os || []).join(', ') || '—'}
              {plan.price_cents_hour != null ? ` · ${plan.price_cents_hour}¢/h` : null}
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  )
}

function XEC2SecurityGroupsAdmin() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'compute')
  const fetchList = useCallback(() => api.listXEC2SecurityGroups(), [])
  const { data, loading, reload, error } = usePollingData(fetchList, 20_000)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [busy, setBusy] = useState(false)
  const [ruleSg, setRuleSg] = useState<number | null>(null)
  const [direction, setDirection] = useState('ingress')
  const [protocol, setProtocol] = useState('tcp')
  const [portRange, setPortRange] = useState('22')
  const [cidr, setCidr] = useState('10.66.66.0/24')

  async function onCreate(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createXEC2SecurityGroup({ name: name.trim(), description: description.trim() || undefined })
      setName('')
      setDescription('')
      toast.success('Security group criado')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  async function onAddRule(e: FormEvent) {
    e.preventDefault()
    if (ruleSg == null) return
    setBusy(true)
    try {
      await api.addXEC2SecurityRule(ruleSg, {
        direction,
        protocol,
        port_range: portRange,
        cidr,
        action: 'allow',
      })
      toast.success('Regra adicionada')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  if (loading && !data) return <Skeleton className="h-48 w-full" />
  if (error) return <p className="text-sm text-destructive">{error}</p>

  const groups: XEC2SecurityGroup[] = data?.items ?? []

  return (
    <div className="flex flex-col gap-4">
      {canWrite ? (
        <Card className="border-white/5">
          <CardHeader>
            <CardTitle className="text-base">Novo security group</CardTitle>
          </CardHeader>
          <CardContent>
            <form onSubmit={onCreate} className="flex flex-wrap items-end gap-3">
              <div className="space-y-1">
                <Label htmlFor="sg-name">Nome</Label>
                <Input id="sg-name" value={name} onChange={(e) => setName(e.target.value)} required />
              </div>
              <div className="space-y-1">
                <Label htmlFor="sg-desc">Descrição</Label>
                <Input id="sg-desc" value={description} onChange={(e) => setDescription(e.target.value)} />
              </div>
              <Button type="submit" disabled={busy || !name.trim()}>
                Criar
              </Button>
            </form>
          </CardContent>
        </Card>
      ) : null}

      {groups.map((sg) => (
        <Card key={sg.id} className="border-white/5">
          <CardHeader>
            <CardTitle className="font-mono text-base">{sg.name}</CardTitle>
            <CardDescription>
              client #{sg.client_id}
              {sg.description ? ` · ${sg.description}` : ''}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3 text-sm">
            {(sg.rules ?? []).length === 0 ? (
              <p className="text-muted-foreground">Sem regras (default-deny).</p>
            ) : (
              <ul className="space-y-1 font-mono text-xs">
                {(sg.rules ?? []).map((r) => (
                  <li key={r.id}>
                    {r.direction}/{r.protocol}{' '}
                    {r.port_range ||
                      (r.port_range_min != null
                        ? r.port_range_max && r.port_range_max !== r.port_range_min
                          ? `${r.port_range_min}-${r.port_range_max}`
                          : String(r.port_range_min)
                        : '—')}{' '}
                    {r.cidr} {r.action || r.description || ''}
                  </li>
                ))}
              </ul>
            )}
            {canWrite ? (
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => setRuleSg(ruleSg === sg.id ? null : sg.id)}
              >
                {ruleSg === sg.id ? 'Fechar formulário' : 'Adicionar regra'}
              </Button>
            ) : null}
            {canWrite && ruleSg === sg.id ? (
              <form onSubmit={onAddRule} className="grid gap-2 sm:grid-cols-2">
                <div className="space-y-1">
                  <Label>Direction</Label>
                  <select
                    className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                    value={direction}
                    onChange={(e) => setDirection(e.target.value)}
                  >
                    <option value="ingress">ingress</option>
                    <option value="egress">egress</option>
                  </select>
                </div>
                <div className="space-y-1">
                  <Label>Protocol</Label>
                  <select
                    className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                    value={protocol}
                    onChange={(e) => setProtocol(e.target.value)}
                  >
                    <option value="tcp">tcp</option>
                    <option value="udp">udp</option>
                    <option value="icmp">icmp</option>
                  </select>
                </div>
                <div className="space-y-1">
                  <Label>Port range</Label>
                  <Input value={portRange} onChange={(e) => setPortRange(e.target.value)} placeholder="22 ou 8000-8010" />
                </div>
                <div className="space-y-1">
                  <Label>CIDR</Label>
                  <Input value={cidr} onChange={(e) => setCidr(e.target.value)} />
                </div>
                <div className="sm:col-span-2">
                  <Button type="submit" disabled={busy}>
                    Guardar regra
                  </Button>
                </div>
              </form>
            ) : null}
          </CardContent>
        </Card>
      ))}
      {groups.length === 0 ? <p className="text-sm text-muted-foreground">Nenhum security group.</p> : null}
    </div>
  )
}
