import { useCallback, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Plus } from 'lucide-react'
import { toast } from 'sonner'
import {
  api,
  ApiError,
  type ServiceAccountAPIKey,
  type ServiceAccountAPIKeySecret,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { formatDateTime, formatRelativeTime } from '@/lib/format'
import { useAuth } from '@/lib/auth-context'
import { isAdminRole } from '@/lib/roles'
import { CopyField } from '@/components/copy-field'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { DataTable, type DataTableColumn } from '@/components/data-table'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

const DEFAULT_SCOPES = 'forge,git'

export function ServiceAccountDetailPage() {
  const { id = '' } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { user: caller } = useAuth()
  const canWrite = isAdminRole(caller?.role)

  const fetchSA = useCallback(async () => {
    // Sem GET /:id — resolve via list (paginado).
    const page = await api.listServiceAccounts({ page: 1, per_page: 100, q: id })
    const found = page.items.find((sa) => sa.id === id)
    if (!found) {
      const all = await api.listServiceAccounts({ page: 1, per_page: 100 })
      const hit = all.items.find((sa) => sa.id === id)
      if (!hit) throw new ApiError(404, 'Service account não encontrada')
      return hit
    }
    return found
  }, [id])

  const fetchKeys = useCallback(async () => {
    const res = await api.listServiceAccountKeys(id)
    return res.items
  }, [id])

  const { data: sa, loading: saLoading, error: saError, reload: reloadSA } = usePollingData(fetchSA, 60_000)
  const { data: keys, loading: keysLoading, error: keysError, reload: reloadKeys } = usePollingData(
    fetchKeys,
    20_000,
  )

  const [createOpen, setCreateOpen] = useState(false)
  const [scopesText, setScopesText] = useState(DEFAULT_SCOPES)
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [secretOnce, setSecretOnce] = useState<ServiceAccountAPIKeySecret | null>(null)
  const [revokeKey, setRevokeKey] = useState<ServiceAccountAPIKey | null>(null)
  const [disableOpen, setDisableOpen] = useState(false)

  const activeKeys = useMemo(() => (keys ?? []).filter((k) => !k.disabled).length, [keys])

  function showSecret(payload: ServiceAccountAPIKeySecret) {
    setSecretOnce(payload)
  }

  async function handleCreateKey(event: FormEvent) {
    event.preventDefault()
    if (!canWrite || !sa || sa.disabled) return
    setFormError(null)
    setBusy(true)
    try {
      const scopes = scopesText
        .split(/[,\s]+/)
        .map((s) => s.trim())
        .filter(Boolean)
      const created = await api.createServiceAccountKey(id, { scopes })
      setCreateOpen(false)
      setScopesText(DEFAULT_SCOPES)
      reloadKeys()
      showSecret(created)
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : 'Falha ao criar key')
    } finally {
      setBusy(false)
    }
  }

  async function handleRotate(key: ServiceAccountAPIKey) {
    if (!canWrite || !sa || sa.disabled || key.disabled) return
    setBusy(true)
    try {
      const rotated = await api.rotateServiceAccountKey(id, key.id)
      reloadKeys()
      showSecret(rotated)
      toast.success('Key rodada — actualize XGIT_TOKEN no ProjectEnv')
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao rodar key')
    } finally {
      setBusy(false)
    }
  }

  async function confirmRevoke() {
    if (!revokeKey || !canWrite) return
    setBusy(true)
    try {
      await api.revokeServiceAccountKey(id, revokeKey.id)
      toast.success('Key revogada')
      setRevokeKey(null)
      reloadKeys()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao revogar')
    } finally {
      setBusy(false)
    }
  }

  async function confirmDisableSA() {
    if (!canWrite || !sa || sa.disabled) return
    setBusy(true)
    try {
      await api.disableServiceAccount(id)
      toast.success('Service account desactivada')
      setDisableOpen(false)
      reloadSA()
      reloadKeys()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao desactivar')
    } finally {
      setBusy(false)
    }
  }

  const columns: DataTableColumn<ServiceAccountAPIKey>[] = [
    {
      key: 'prefix',
      header: 'Prefix',
      cell: (k) => <code className="text-xs">{k.prefix}…</code>,
    },
    {
      key: 'scopes',
      header: 'Scopes',
      cell: (k) => (
        <span className="flex flex-wrap gap-1">
          {(k.scopes ?? []).length === 0 ? (
            <span className="text-muted-foreground">—</span>
          ) : (
            k.scopes.map((s) => (
              <Badge key={s} variant="outline">
                {s}
              </Badge>
            ))
          )}
        </span>
      ),
    },
    {
      key: 'expires',
      header: 'Expires',
      cell: (k) => (
        <span className="text-muted-foreground">{k.expires_at ? formatDateTime(k.expires_at) : '—'}</span>
      ),
    },
    {
      key: 'last',
      header: 'Last used',
      cell: (k) => (
        <span className="text-muted-foreground">
          {k.last_used_at ? formatRelativeTime(k.last_used_at) : '—'}
        </span>
      ),
    },
    {
      key: 'status',
      header: 'Status',
      cell: (k) => (
        <Badge variant={k.disabled ? 'outline' : 'secondary'}>{k.disabled ? 'revoked' : 'active'}</Badge>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      cell: (k) =>
        canWrite && !k.disabled && sa && !sa.disabled ? (
          <div className="flex flex-wrap gap-1" onClick={(e) => e.stopPropagation()}>
            <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void handleRotate(k)}>
              Rotate
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setRevokeKey(k)}>
              Revoke
            </Button>
          </div>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
    },
  ]

  if (saError) {
    return (
      <Card className="border-destructive/40">
        <CardContent className="flex flex-wrap items-center justify-between gap-3 py-6">
          <p className="text-sm text-destructive">{saError}</p>
          <div className="flex gap-2">
            <Button type="button" variant="outline" size="sm" onClick={() => reloadSA()}>
              Retry
            </Button>
            <Button type="button" variant="ghost" size="sm" onClick={() => navigate('/admin/iam/service-accounts')}>
              Voltar
            </Button>
          </div>
        </CardContent>
      </Card>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        <Link to="/admin/iam" className="hover:text-foreground">
          IAM
        </Link>
        <span>/</span>
        <Link to="/admin/iam/service-accounts" className="hover:text-foreground">
          Service accounts
        </Link>
        <span>/</span>
        <span className="text-foreground">{sa?.name ?? id}</span>
      </div>

      <Card>
        <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
          <div>
            <CardTitle className="text-lg">{saLoading && !sa ? '…' : sa?.name}</CardTitle>
            <CardDescription className="mt-1 flex flex-wrap gap-3 font-mono text-xs">
              <span>id={id}</span>
              <span>forge={sa?.forge_username?.trim() ? sa.forge_username : '—'}</span>
              {sa ? (
                <Badge variant={sa.disabled ? 'outline' : 'secondary'}>
                  {sa.disabled ? 'disabled' : 'active'}
                </Badge>
              ) : null}
            </CardDescription>
          </div>
          {canWrite && sa && !sa.disabled ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => setDisableOpen(true)}>
              Disable SA
            </Button>
          ) : null}
        </CardHeader>
      </Card>

      <Card>
        <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
          <div>
            <CardTitle className="text-base">ApiKeys</CardTitle>
            <CardDescription>
              {keysLoading && !keys ? '…' : `${activeKeys} activas · ${(keys ?? []).length} total`}
            </CardDescription>
          </div>
          {canWrite && sa && !sa.disabled ? (
            <Button type="button" size="sm" onClick={() => setCreateOpen(true)} disabled={busy}>
              <Plus className="size-4" />
              Create key
            </Button>
          ) : null}
        </CardHeader>
        <CardContent>
          {keysError ? (
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 px-3 py-2">
              <p className="text-sm text-destructive">{keysError}</p>
              <Button type="button" variant="outline" size="sm" onClick={() => reloadKeys()}>
                Retry
              </Button>
            </div>
          ) : null}
          <DataTable
            columns={columns}
            rows={keys ?? []}
            rowKey={(k) => k.id}
            loading={keysLoading || !keys}
            emptyTitle="Nenhuma ApiKey."
            emptyDescription={canWrite && sa && !sa.disabled ? 'Crie uma key para CI/bots.' : undefined}
            page={1}
            perPage={Math.max((keys ?? []).length, 1)}
            total={(keys ?? []).length}
            onPageChange={() => undefined}
          />
        </CardContent>
      </Card>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <form onSubmit={handleCreateKey}>
            <DialogHeader>
              <DialogTitle>Create ApiKey</DialogTitle>
              <DialogDescription>O secret só será mostrado uma vez após criar.</DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-3 py-4">
              <div className="flex flex-col gap-2">
                <Label htmlFor="key-scopes">Scopes (vírgula)</Label>
                <Input
                  id="key-scopes"
                  value={scopesText}
                  onChange={(e) => setScopesText(e.target.value)}
                  placeholder="forge,git"
                />
              </div>
              {formError ? <p className="text-sm text-destructive">{formError}</p> : null}
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)} disabled={busy}>
                Cancelar
              </Button>
              <Button type="submit" disabled={busy}>
                {busy ? 'Criando…' : 'Criar'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog
        open={secretOnce != null}
        onOpenChange={(open) => {
          if (!open) setSecretOnce(null)
        }}
      >
        <DialogContent className="sm:max-w-lg" showCloseButton={false}>
          <DialogHeader>
            <DialogTitle>Secret (só agora)</DialogTitle>
            <DialogDescription>
              Guarde em ProjectEnv — não volta a ser mostrado.
              {secretOnce?.revoked_key_id ? (
                <>
                  {' '}
                  Key antiga <code className="text-xs">{secretOnce.revoked_key_id}</code> foi revogada.
                </>
              ) : null}
            </DialogDescription>
          </DialogHeader>
          {secretOnce ? (
            <div className="flex flex-col gap-3 py-2">
              <CopyField label="Secret" value={secretOnce.secret} />
              <p className="text-xs text-muted-foreground">
                Actualize <code className="text-[11px]">XGIT_TOKEN</code> no runner / ProjectEnv antes de
                fechar, senão a CI quebra após rotate.
              </p>
            </div>
          ) : null}
          <DialogFooter>
            <Button type="button" onClick={() => setSecretOnce(null)}>
              Fechar
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={revokeKey != null} onOpenChange={(open) => !open && setRevokeKey(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revogar ApiKey?</AlertDialogTitle>
            <AlertDialogDescription>
              Prefix <code>{revokeKey?.prefix}…</code> deixa de autenticar. Não há secret para recuperar.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Cancelar</AlertDialogCancel>
            <AlertDialogAction disabled={busy} onClick={() => void confirmRevoke()}>
              Revogar
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={disableOpen} onOpenChange={setDisableOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Desactivar service account?</AlertDialogTitle>
            <AlertDialogDescription>
              Revoga todas as keys e marca a SA como disabled. Não apaga o registo.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Cancelar</AlertDialogCancel>
            <AlertDialogAction disabled={busy} onClick={() => void confirmDisableSA()}>
              Disable
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
