import { useCallback, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { toast } from 'sonner'
import { Plus, Layers, MonitorPlay, Power, PowerOff, Trash2 } from 'lucide-react'
import { api, ApiError, type XVDIWorkspace } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { XEC2StatusBadge } from '@/components/xec2/status-badge'
import { openXVDIConnect } from '@/pages/xvdi-admin-page'

import xvdiStackManifest from '@/data/xvdi-stack.json'

/** Software included on ami-xvdi-ubuntu-2404 (rootkitOs workstation) — AMI snapshot. */
export const XVDI_STACK_AMI_VERSION = xvdiStackManifest.ami_version
export const XVDI_STACK_IMAGE_ID = xvdiStackManifest.image_id
export const XVDI_STACK_GROUPS: { title: string; items: string[] }[] = xvdiStackManifest.groups

function useXVDIEntitled() {
  const { user } = useAuth()
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data: portal, loading: portalLoading } = usePollingData(fetchPortal, 60_000)
  const usage = portal?.usage.find((u) => u.product === 'xvdi')
  const planEntitled = usage?.entitled === true
  const entitled = planEntitled || isAdminRole(user?.role)
  return { entitled, portalLoading, portal, usage }
}

function formatXVDIQuota(
  usage: { used: number; limit: number; entitled: boolean } | undefined,
  operatorBypass: boolean,
) {
  if (operatorBypass) {
    const used = usage?.used ?? 0
    return `${used} / ∞`
  }
  if (!usage?.entitled) return null
  if (usage.limit <= 0) return `${usage.used} / ∞`
  return `${usage.used} / ${usage.limit}`
}

function xvdiQuotaFull(
  usage: { used: number; limit: number; entitled: boolean } | undefined,
  operatorBypass: boolean,
) {
  if (operatorBypass) return false
  if (!usage?.entitled) return true
  if (usage.limit <= 0) return false
  return usage.used >= usage.limit
}

function CreateStationDialog({
  open,
  onOpenChange,
  onCreated,
  quotaLabel,
  quotaFull,
}: {
  open: boolean
  onOpenChange: (v: boolean) => void
  onCreated: () => void | Promise<void>
  quotaLabel: string | null
  quotaFull: boolean
}) {
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (quotaFull) {
      toast.error('Quota do plano atingida')
      return
    }
    const slug = (name.trim() || `ws-${Date.now().toString(36)}`).toLowerCase()
    setBusy(true)
    try {
      await api.createXVDIWorkspace({ name: slug, plan_name: 'ec2.small' })
      toast.success('Estação a provisionar')
      setName('')
      onOpenChange(false)
      await onCreated()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao lançar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md" data-testid="xvdi-create-dialog">
        <DialogHeader>
          <DialogTitle>Criar estação XVDI</DialogTitle>
          <DialogDescription>
            Golden image <span className="font-mono">{XVDI_STACK_IMAGE_ID}</span> · plano{' '}
            <span className="font-mono">ec2.small</span>
            {quotaLabel ? (
              <>
                {' '}
                · quota <span className="font-mono">{quotaLabel}</span>
              </>
            ) : null}
            . Login da sessão = conta XAUTH.
          </DialogDescription>
        </DialogHeader>
        <form className="flex flex-col gap-4" onSubmit={(e) => void onSubmit(e)}>
          <div className="space-y-1.5">
            <Label htmlFor="xvdi-create-name">Nome (opcional)</Label>
            <Input
              id="xvdi-create-name"
              className="font-mono"
              placeholder="ws-lab"
              value={name}
              onChange={(e) => setName(e.target.value)}
              disabled={busy}
              autoFocus
            />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" disabled={busy} onClick={() => onOpenChange(false)}>
              Cancelar
            </Button>
            <Button type="submit" disabled={busy || quotaFull}>
              {busy ? 'A lançar…' : quotaFull ? 'Quota cheia' : 'Lançar'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function StackDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg" data-testid="xvdi-stack-dialog">
        <DialogHeader>
          <DialogTitle>Stack da estação (rootkitOs)</DialogTitle>
          <DialogDescription>
            AMI <span className="font-mono">{XVDI_STACK_IMAGE_ID}</span> @{' '}
            <span className="font-mono">{XVDI_STACK_AMI_VERSION}</span>. Connect só via VPN (XVPN).
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-4 text-sm">
          {XVDI_STACK_GROUPS.map((g) => (
            <div key={g.title}>
              <p className="hud-label mb-1 text-muted-foreground/80">{g.title}</p>
              <ul className="list-inside list-disc space-y-0.5 text-muted-foreground">
                {g.items.map((item) => (
                  <li key={item} className="text-foreground/90">
                    {item}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
        <DialogFooter>
          <Button type="button" onClick={() => onOpenChange(false)}>
            Fechar
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function StationCard({
  ws,
  busy,
  onConnect,
  onStart,
  onStop,
  onTerminate,
}: {
  ws: XVDIWorkspace
  busy: boolean
  onConnect: (ws: XVDIWorkspace) => void
  onStart: (ws: XVDIWorkspace) => void
  onStop: (ws: XVDIWorkspace) => void
  onTerminate: (ws: XVDIWorkspace) => void
}) {
  return (
    <Card className="border-white/5" data-testid={`xvdi-station-${ws.id}`}>
      <CardHeader className="pb-3">
        <CardTitle className="font-mono text-base">{ws.name}</CardTitle>
        <CardDescription className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span>
            {ws.image_id} · {ws.plan_name}
          </span>
          {ws.status ? <XEC2StatusBadge status={ws.status} /> : null}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap gap-2">
        <Button
          size="sm"
          disabled={(ws.status !== 'running' && ws.status !== 'pending') || busy}
          onClick={() => onConnect(ws)}
        >
          <MonitorPlay className="mr-1.5 size-3.5" />
          {ws.status === 'pending' ? 'A iniciar…' : 'Conectar'}
        </Button>
        {ws.status === 'running' ? (
          <Button size="sm" variant="outline" disabled={busy} onClick={() => onStop(ws)}>
            <PowerOff className="mr-1.5 size-3.5" />
            Parar
          </Button>
        ) : null}
        {ws.status === 'stopped' || ws.status === 'error' ? (
          <Button size="sm" variant="outline" disabled={busy} onClick={() => onStart(ws)}>
            <Power className="mr-1.5 size-3.5" />
            Iniciar
          </Button>
        ) : null}
        <Button
          size="sm"
          variant="ghost"
          className="text-destructive hover:text-destructive"
          disabled={busy}
          onClick={() => onTerminate(ws)}
        >
          <Trash2 className="mr-1.5 size-3.5" />
          Terminar
        </Button>
      </CardContent>
    </Card>
  )
}

/** Self-service XVDI stations — XEC2-style multi-card + create/stack dialogs (#179). */
export function XPortalXVDIPage() {
  const { user } = useAuth()
  const { entitled, portalLoading, usage } = useXVDIEntitled()
  const operatorBypass = isAdminRole(user?.role)
  const quotaLabel = formatXVDIQuota(usage, operatorBypass)
  const quotaFull = xvdiQuotaFull(usage, operatorBypass)
  const fetchList = useCallback(() => api.listXVDIWorkspaces(), [])
  const { data, loading, error, reload } = usePollingData(fetchList, 12_000)
  const [busy, setBusy] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [stackOpen, setStackOpen] = useState(false)

  if (portalLoading) {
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

  async function onTerminate(ws: XVDIWorkspace) {
    if (!window.confirm(`Terminar a estação “${ws.name}”? Isto não se desfaz.`)) return
    setBusy(true)
    try {
      await api.terminateXVDIWorkspace(ws.id)
      toast.success('Terminada')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6" data-testid="xvdi-portal-page">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <p className="hud-label text-muted-foreground/70">Compute</p>
          <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">XVDI — Estações</h1>
          <p className="mt-1 text-sm text-muted-foreground">
            Desktop na nuvem (rootkitOs). Sessão = XAUTH · connect só pela VPN.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" onClick={() => setStackOpen(true)}>
            <Layers className="mr-1.5 size-3.5" />
            Stack
          </Button>
          <Button size="sm" asChild>
            <Link to="/xvdi/launch">
              <Plus className="mr-1.5 size-3.5" />
              Criar estação
            </Link>
          </Button>
          <Button size="sm" variant="secondary" onClick={() => setCreateOpen(true)}>
            Criar rápido
          </Button>
        </div>
      </div>

      {stations.length === 0 ? (
        <Card className="border-white/5" data-testid="xvdi-portal-empty">
          <CardHeader>
            <CardTitle className="text-base">Ainda não tens estação</CardTitle>
            <CardDescription>
              Lança uma golden <span className="font-mono">ami-xvdi-ubuntu-2404</span>. Podes ter várias.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-wrap gap-2">
            <Button onClick={() => setCreateOpen(true)}>
              <Plus className="mr-1.5 size-3.5" />
              Criar estação
            </Button>
            <Button variant="outline" onClick={() => setStackOpen(true)}>
              Ver stack
            </Button>
          </CardContent>
        </Card>
      ) : (
        <div className="grid gap-4 md:grid-cols-2" data-testid="xvdi-portal-station-list">
          {stations.map((ws) => (
            <StationCard
              key={ws.id}
              ws={ws}
              busy={busy}
              onConnect={(w) => void onConnect(w)}
              onStart={(w) => void onStart(w)}
              onStop={(w) => void onStop(w)}
              onTerminate={(w) => void onTerminate(w)}
            />
          ))}
        </div>
      )}

      <CreateStationDialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        onCreated={reload}
        quotaLabel={quotaLabel}
        quotaFull={quotaFull}
      />
      <StackDialog open={stackOpen} onOpenChange={setStackOpen} />
    </div>
  )
}

/** Full-page launch (sidebar “Lançar”) — same create flow as dialog. */
export function XPortalXVDILaunchPage() {
  const { user } = useAuth()
  const { entitled, portalLoading, usage } = useXVDIEntitled()
  const operatorBypass = isAdminRole(user?.role)
  const quotaLabel = formatXVDIQuota(usage, operatorBypass)
  const quotaFull = xvdiQuotaFull(usage, operatorBypass)
  const navigate = useNavigate()
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)

  if (portalLoading) return <Skeleton className="h-40 w-full" />
  if (!entitled) {
    return (
      <Card className="border-white/5">
        <CardHeader>
          <CardTitle className="text-base">Fora do plano</CardTitle>
        </CardHeader>
        <CardContent>
          <Button asChild>
            <Link to="/billing">Ver upgrade</Link>
          </Button>
        </CardContent>
      </Card>
    )
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (quotaFull) {
      toast.error('Quota do plano atingida')
      return
    }
    const slug = (name.trim() || `ws-${Date.now().toString(36)}`).toLowerCase()
    setBusy(true)
    try {
      await api.createXVDIWorkspace({ name: slug, plan_name: 'ec2.small' })
      toast.success('Estação a provisionar')
      navigate('/xvdi')
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao lançar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mx-auto flex max-w-lg flex-col gap-6" data-testid="xvdi-launch-page">
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight">Lançar estação XVDI</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Imagem <span className="font-mono">{XVDI_STACK_IMAGE_ID}</span> · plano{' '}
          <span className="font-mono">ec2.small</span>
          {quotaLabel ? (
            <>
              {' '}
              · quota <span className="font-mono">{quotaLabel}</span>
            </>
          ) : null}
        </p>
      </div>
      <Card className="border-white/5">
        <CardContent className="pt-6">
          <form className="flex flex-col gap-4" onSubmit={(e) => void onSubmit(e)}>
            <div className="space-y-1.5">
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
            <div className="flex gap-2">
              <Button type="submit" disabled={busy || quotaFull}>
                {quotaFull ? 'Quota cheia' : 'Lançar'}
              </Button>
              <Button type="button" variant="outline" asChild>
                <Link to="/xvdi">Cancelar</Link>
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}

/** Full-page stack catalog (sidebar “Stack”). */
export function XPortalXVDIStackPage() {
  return (
    <div className="flex flex-col gap-6" data-testid="xvdi-stack-page">
      <div>
        <h1 className="font-display text-2xl font-semibold tracking-tight">Stack XVDI</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Golden <span className="font-mono">{XVDI_STACK_IMAGE_ID}</span> @{' '}
          <span className="font-mono">{XVDI_STACK_AMI_VERSION}</span>. Sessão = XAUTH.
        </p>
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        {XVDI_STACK_GROUPS.map((g) => (
          <Card key={g.title} className="border-white/5">
            <CardHeader className="pb-2">
              <CardTitle className="text-base">{g.title}</CardTitle>
            </CardHeader>
            <CardContent>
              <ul className="list-inside list-disc space-y-1 text-sm text-muted-foreground">
                {g.items.map((item) => (
                  <li key={item} className="text-foreground/90">
                    {item}
                  </li>
                ))}
              </ul>
            </CardContent>
          </Card>
        ))}
      </div>
      <Button variant="outline" className="w-fit" asChild>
        <Link to="/xvdi">Voltar às estações</Link>
      </Button>
    </div>
  )
}
