import { useCallback, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type XVDIWorkspace } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { XEC2StatusBadge } from '@/components/xec2/status-badge'
import { openXVDIConnect } from '@/pages/xvdi-admin-page'

/** Self-service XVDI station for XPORTAL Services (#177). */
export function XPortalXVDIPage() {
  const { user } = useAuth()
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal, loading: portalLoading } = usePollingData(fetchPortal, 60_000)
  const planEntitled = portal?.usage.find((u) => u.product === 'xvdi')?.entitled === true
  const entitled = planEntitled || isAdminRole(user?.role)

  const fetchList = useCallback(() => api.listXVDIWorkspaces(), [])
  const { data, loading, error, reload } = usePollingData(fetchList, 12_000)

  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  if (portalLoading && !portal) {
    return <Skeleton className="h-40 w-full" />
  }

  if (!entitled) {
    return (
      <Card className="border-white/5" data-testid="xvdi-portal-denied">
        <CardHeader>
          <CardTitle className="text-base">Fora do plano</CardTitle>
          <CardDescription>XVDI não está no seu plano actual (entitlement xvdi).</CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild>
            <Link to="/billing">Ver upgrade</Link>
          </Button>
        </CardContent>
      </Card>
    )
  }

  if (loading && !data) {
    return <Skeleton className="h-40 w-full" data-testid="xvdi-portal-loading" />
  }
  if (error) {
    return (
      <div className="flex flex-col gap-2" data-testid="xvdi-portal-error">
        <p className="text-sm text-destructive">{error}</p>
        <Button size="sm" variant="outline" onClick={() => void reload()}>
          Retry
        </Button>
      </div>
    )
  }

  const stations = (data?.items ?? []).filter((w) => !w.terminated_at)
  const primary = stations[0]

  async function onLaunch(e: FormEvent) {
    e.preventDefault()
    const slug = (name.trim() || `ws-${Date.now().toString(36)}`).toLowerCase()
    setBusy(true)
    try {
      await api.createXVDIWorkspace({ name: slug, plan_name: 'ec2.small' })
      toast.success('Estação a provisionar')
      setName('')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao lançar')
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

  async function onStop(ws: XVDIWorkspace) {
    setBusy(true)
    try {
      await api.stopXVDIWorkspace(ws.id)
      toast.success('Parada')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  async function onStart(ws: XVDIWorkspace) {
    setBusy(true)
    try {
      await api.startXVDIWorkspace(ws.id)
      toast.success('A iniciar')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6" data-testid="xvdi-portal-page">
      <div>
        <p className="hud-label text-muted-foreground/70">Compute</p>
        <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">XVDI — Estações</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Desktop na nuvem com XVPN, VSCode e Cursor. Connect só pela VPN.
        </p>
      </div>

      {!primary ? (
        <Card className="border-white/5" data-testid="xvdi-portal-empty">
          <CardHeader>
            <CardTitle className="text-base">Ainda não tens estação</CardTitle>
            <CardDescription>Lança uma golden image ami-xvdi-ubuntu-2404.</CardDescription>
          </CardHeader>
          <CardContent>
            <form className="flex flex-col gap-3 sm:flex-row sm:items-end" onSubmit={(e) => void onLaunch(e)}>
              <div className="space-y-1.5 sm:flex-1">
                <Label htmlFor="xvdi-launch-name">Nome (opcional)</Label>
                <Input
                  id="xvdi-launch-name"
                  className="font-mono"
                  placeholder="ws-dev"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  disabled={busy}
                />
              </div>
              <Button type="submit" disabled={busy}>
                Lançar estação
              </Button>
            </form>
          </CardContent>
        </Card>
      ) : (
        <Card className="border-white/5" data-testid="xvdi-portal-station">
          <CardHeader>
            <CardTitle className="font-mono text-base">{primary.name}</CardTitle>
            <CardDescription>
              {primary.image_id} · {primary.plan_name}
              {primary.status ? (
                <>
                  {' · '}
                  <XEC2StatusBadge status={primary.status} />
                </>
              ) : null}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-wrap gap-2">
            <Button
              disabled={primary.status !== 'running' || busy}
              onClick={() => void onConnect(primary)}
            >
              Conectar
            </Button>
            {primary.status === 'running' ? (
              <Button variant="outline" disabled={busy} onClick={() => void onStop(primary)}>
                Parar
              </Button>
            ) : null}
            {primary.status === 'stopped' || primary.status === 'error' ? (
              <Button variant="outline" disabled={busy} onClick={() => void onStart(primary)}>
                Iniciar
              </Button>
            ) : null}
          </CardContent>
        </Card>
      )}

      {stations.length > 1 ? (
        <p className="text-xs text-muted-foreground">
          Tens {stations.length} estações; a UI mostra a mais recente. Gestão completa no XADMIN.
        </p>
      ) : null}
    </div>
  )
}
