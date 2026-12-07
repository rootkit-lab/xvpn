import { useCallback } from 'react'
import { Link } from 'react-router-dom'
import { api, type ServiceKind } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { AdminProductDashboard } from '@/pages/admin-product-dashboard'
import { Skeleton } from '@/components/ui/skeleton'

function ManagedKindDashboard({
  kind,
  kicker,
  title,
  description,
  base,
}: {
  kind: ServiceKind
  kicker: string
  title: string
  description: string
  base: string
}) {
  const fetch = useCallback(() => api.listServices(), [])
  const { data, loading } = usePollingData(fetch, 20_000)
  const items = (data?.items ?? []).filter((s) => s.kind === kind)
  const ready = items.filter((s) => s.status === 'ready').length

  if (loading && !data) return <Skeleton className="h-48 w-full" />

  return (
    <AdminProductDashboard
      kicker={kicker}
      title={title}
      description={description}
      stats={[
        { label: 'Instâncias', value: String(items.length) },
        { label: 'Ready', value: String(ready) },
      ]}
      links={[
        { to: `${base}/instances`, label: 'Instâncias', description: `Listar e provisionar ${kicker}.` },
        { to: `${base}/settings`, label: 'Configurações', description: 'Política do produto (não runtime).' },
      ]}
    />
  )
}

export function XMongoDashboard() {
  return (
    <ManagedKindDashboard
      kind="mongo"
      kicker="XMONGODB"
      title="Dashboard"
      description="Instâncias Mongo gerenciadas na malha (bind wg0/loopback). Não é o Mongo do control-plane."
      base="/admin/xmongodb"
    />
  )
}

export function XRedisDashboard() {
  return (
    <ManagedKindDashboard
      kind="redis"
      kicker="XREDIS"
      title="Dashboard"
      description="Caches Redis gerenciados. Caches Redis gerenciados."
      base="/admin/xredis"
    />
  )
}

export function XMQDashboard() {
  return (
    <ManagedKindDashboard
      kind="rabbitmq"
      kicker="XMQ"
      title="Dashboard"
      description="Filas RabbitMQ gerenciadas na malha."
      base="/admin/xmq"
    />
  )
}

export function XLBDashboard() {
  return (
    <ManagedKindDashboard
      kind="lb"
      kicker="XLB"
      title="Dashboard"
      description="Load balancers internos (backends IPv4:porta na overlay)."
      base="/admin/xlb"
    />
  )
}

export function XgitAdminDashboard() {
  return (
    <AdminProductDashboard
      kicker="XGIT"
      title="Dashboard"
      description="Forge interno — repositórios, membros e settings do produto. App de sistema em xgit.corp."
      links={[
        { to: '/admin/xgit/repos', label: 'Repositórios', description: 'Lista e cria projetos no forge.' },
        { to: '/admin/xgit/settings', label: 'Configurações', description: 'Política do forge (membros, create).' },
      ]}
    />
  )
}

export function XContainersDashboard() {
  const fetch = useCallback(() => api.listXContainers('all'), [])
  const { data, loading } = usePollingData(fetch, 20_000)
  const items = data?.items ?? []
  const running = items.filter((c) => c.status === 'running').length

  if (loading && !data) return <Skeleton className="h-48 w-full" />

  return (
    <AdminProductDashboard
      kicker="XCONTAINERS"
      title="Dashboard"
      description="Containers Docker com FQDN nome.container.ihuull.com. Quotas e service token em Configurações."
      stats={[
        { label: 'Instâncias', value: String(items.length) },
        { label: 'Running', value: String(running) },
      ]}
      links={[
        { to: '/admin/xcontainers/instances', label: 'Instâncias', description: 'Criar, start/stop e URLs.' },
        {
          to: '/admin/xcontainers/settings',
          label: 'Configurações',
          description: 'Quotas, allowlist e service token LLM.',
        },
      ]}
    />
  )
}

export function DNSDashboard() {
  return (
    <AdminProductDashboard
      kicker="DNS"
      title="Dashboard"
      description="Zona corp (dnsmasq) e DNS público. Apply só grava ficheiros internos — sem :53 na eth0."
      links={[
        { to: '/admin/dns', label: 'Intranet', description: 'A records *.corp → 10.66.66.0/24.' },
        { to: '/admin/dns/public', label: 'Zonas', description: 'Zonas públicas (Cloudflare).' },
        { to: '/admin/dns/settings', label: 'Configurações', description: 'Forwarders e apply.' },
      ]}
    />
  )
}

export function ComputeDashboard() {
  return (
    <AdminProductDashboard
      kicker="COMPUTE"
      title="Dashboard"
      description="VPS da malha, BitLaunch e runners CI."
      links={[
        { to: '/admin/servers', label: 'Servidores', description: 'Peers mesh / runner.' },
        { to: '/admin/compute/settings', label: 'Configurações', description: 'Token BitLaunch e política.' },
      ]}
    />
  )
}

export function XEC2AdminDashboard() {
  const fetchPlans = useCallback(() => api.listXEC2Plans(), [])
  const { data: plansData, loading: plansLoading } = usePollingData(fetchPlans, 60_000)
  const fetchInstances = useCallback(() => api.listXEC2Instances({ scope: 'all' }), [])
  const { data, loading } = usePollingData(fetchInstances, 20_000)
  const items = data?.items ?? []
  const running = items.filter((i) => i.status === 'running').length
  const active = items.filter((i) => i.status !== 'terminated')

  if ((loading || plansLoading) && !data) return <Skeleton className="h-48 w-full" />

  return (
    <AdminProductDashboard
      kicker="XEC2"
      title="Dashboard"
      description={`VMs KVM no host ${plansData?.host ?? 'nc-ph-3726'}. Quotas: ${plansData?.max_vcpu ?? '—'} vCPU / ${plansData?.max_memory_mb ?? '—'} MB / ${plansData?.max_disk_gb ?? '—'} GB.`}
      stats={[
        { label: 'Instâncias', value: String(items.length) },
        { label: 'Running', value: String(running) },
        { label: 'Activas', value: String(active.length) },
      ]}
      links={[
        { to: '/admin/xec2/instances', label: 'Instâncias', description: 'Listar, start/stop/reboot/terminar.' },
        { to: '/admin/xec2/plans', label: 'Planos & Quotas', description: 'SKU catalog e orçamento do host.' },
        { to: '/admin/xec2/security-groups', label: 'Security Groups', description: 'Regras default-deny.' },
      ]}
    />
  )
}

/** Alias used by task wording — same as ManagedKindDashboard for postgres. */
export function ServicesDashboard({
  base,
  kind,
}: {
  base: string
  kind: ServiceKind
}) {
  const titles: Record<string, { kicker: string; title: string; description: string }> = {
    postgres: {
      kicker: 'XPOSTGRES',
      title: 'Dashboard',
      description: 'Instâncias PostgreSQL 16 geridas na malha (bind wg0/loopback).',
    },
    mongo: {
      kicker: 'XMONGODB',
      title: 'Dashboard',
      description: 'Instâncias Mongo gerenciadas na malha.',
    },
    redis: {
      kicker: 'XREDIS',
      title: 'Dashboard',
      description: 'Caches Redis gerenciados.',
    },
    rabbitmq: {
      kicker: 'XMQ',
      title: 'Dashboard',
      description: 'Filas RabbitMQ gerenciadas na malha.',
    },
    lb: {
      kicker: 'XLB',
      title: 'Dashboard',
      description: 'Load balancers internos.',
    },
  }
  const meta = titles[kind] ?? { kicker: kind.toUpperCase(), title: 'Dashboard', description: '' }
  return (
    <ManagedKindDashboard
      kind={kind}
      kicker={meta.kicker}
      title={meta.title}
      description={meta.description}
      base={base}
    />
  )
}

export function XPostgresDashboard() {
  return <ServicesDashboard base="/admin/xpostgres" kind="postgres" />
}


export function XDriverDashboard() {
  return (
    <AdminProductDashboard
      kicker="XDRIVER"
      title="Dashboard"
      description="Shares Samba e Drive — só na overlay / xdriver.corp."
      links={[
        { to: '/admin/shares', label: 'Shares e Drive', description: 'Partilhas e cota.' },
        {
          to: '/admin/xdriver/settings',
          label: 'Configurações',
          description: 'Política do produto (placeholder).',
        },
      ]}
    />
  )
}

export function ProductSettingsStub({
  kicker,
  backTo,
  blurb,
}: {
  kicker: string
  backTo: string
  blurb: string
}) {
  return (
    <div className="mx-auto flex w-full max-w-xl flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">{kicker}</p>
        <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">Configurações</h1>
        <p className="mt-2 text-sm text-muted-foreground">{blurb}</p>
      </div>
      <section className="watch-complication rounded-[18px] p-5">
        <p className="text-sm text-muted-foreground">
          Sem overrides nesta versão.{' '}
          <Link to={backTo} className="text-primary hover:underline">
            Voltar ao dashboard
          </Link>
          .
        </p>
      </section>
    </div>
  )
}
