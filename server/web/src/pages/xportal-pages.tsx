import { useCallback } from 'react'
import { Link } from 'react-router-dom'
import { api, type PortalDashboard } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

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
          <Card key={u.product} className="border-white/5 bg-card/60">
            <CardHeader className="pb-2">
              <CardDescription className="hud-label">{u.product}</CardDescription>
              <CardTitle className="font-mono text-2xl">
                {u.used}
                <span className="text-base text-muted-foreground">
                  /{u.limit < 0 ? '∞' : u.limit}
                </span>
              </CardTitle>
            </CardHeader>
            <CardContent className="text-xs text-muted-foreground">uso vs limite do plano</CardContent>
          </Card>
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
      </div>
      <Card className="border-white/5">
        <CardContent className="flex flex-col gap-2 py-4 text-sm">
          <div className="flex justify-between">
            <span className="text-muted-foreground">Slug</span>
            <span className="font-mono">{data.client.slug}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-muted-foreground">Status</span>
            <span>{data.client.status}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-muted-foreground">Rede</span>
            <span>{data.client.network_id ? `#${data.client.network_id}` : '—'}</span>
          </div>
          <div className="flex justify-between">
            <span className="text-muted-foreground">Papel</span>
            <span>{data.client.member_role ?? '—'}</span>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

export function XPortalBillingStub() {
  return (
    <div className="flex flex-col gap-4">
      <div>
        <p className="hud-label text-muted-foreground/70">FATURAS</p>
        <h1 className="font-display mt-1 text-2xl font-semibold">Billing</h1>
      </div>
      <Card className="border-dashed border-white/15">
        <CardContent className="py-10 text-center text-sm text-muted-foreground">
          Sem faturas nesta versão — milestone 2027-Q1 (#57).
        </CardContent>
      </Card>
    </div>
  )
}
