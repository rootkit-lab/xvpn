import { useCallback, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { Plus } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type ServiceAccount } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { formatDateTime } from '@/lib/format'
import { useAuth } from '@/lib/auth-context'
import { isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { FilterBar } from '@/components/filter-bar'
import { DataTable, type DataTableColumn } from '@/components/data-table'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

export function ServiceAccountsPage() {
  const { user: caller } = useAuth()
  const canWrite = isAdminRole(caller?.role)
  const navigate = useNavigate()
  const [page, setPage] = useState(1)
  const [q, setQ] = useState('')
  const [createOpen, setCreateOpen] = useState(false)
  const [name, setName] = useState('')
  const [forgeUsername, setForgeUsername] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)

  const fetchSAs = useCallback(
    () => api.listServiceAccounts({ page, per_page: 25, q: q || undefined }),
    [page, q],
  )
  const { data, loading, error, reload } = usePollingData(fetchSAs, 30_000)

  const columns: DataTableColumn<ServiceAccount>[] = [
    { key: 'name', header: 'Nome', cell: (sa) => <span className="font-medium">{sa.name}</span> },
    {
      key: 'forge',
      header: 'Forge user',
      cell: (sa) => (
        <span className="text-muted-foreground">{sa.forge_username?.trim() ? sa.forge_username : '—'}</span>
      ),
    },
    {
      key: 'status',
      header: 'Estado',
      cell: (sa) => (
        <Badge variant={sa.disabled ? 'outline' : 'secondary'}>{sa.disabled ? 'disabled' : 'activa'}</Badge>
      ),
    },
    {
      key: 'created',
      header: 'Criada em',
      cell: (sa) => <span className="text-muted-foreground">{formatDateTime(sa.created_at)}</span>,
    },
  ]

  const activeCount = (data?.items ?? []).filter((sa) => !sa.disabled).length

  async function handleCreate(event: FormEvent) {
    event.preventDefault()
    if (!canWrite) return
    setFormError(null)
    setSubmitting(true)
    try {
      const sa = await api.createServiceAccount({
        name: name.trim(),
        forge_username: forgeUsername.trim() || undefined,
      })
      toast.success('Service account criada')
      setCreateOpen(false)
      setName('')
      setForgeUsername('')
      reload()
      navigate(`/admin/iam/service-accounts/${encodeURIComponent(sa.id)}`)
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : 'Falha ao criar')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          <h2 className="text-lg font-semibold tracking-tight">Service accounts</h2>
          <p className="text-sm text-muted-foreground">
            Contas de máquina (ApiKey) para CI e bots. Secrets só aparecem uma vez após create/rotate.
          </p>
        </div>
        {canWrite && (
          <Button type="button" onClick={() => setCreateOpen(true)}>
            <Plus className="size-4" />
            Nova SA
          </Button>
        )}
      </div>

      <div className="grid gap-3 lg:grid-cols-[1fr_220px]">
        <div className="flex flex-col gap-4">
          <FilterBar
            q={q}
            onQChange={(next) => {
              setQ(next)
              setPage(1)
            }}
            placeholder="Buscar por nome ou id"
          />

          {error ? (
            <Card className="border-destructive/40">
              <CardContent className="flex flex-wrap items-center justify-between gap-3 py-4">
                <p className="text-sm text-destructive">{error}</p>
                <Button type="button" variant="outline" size="sm" onClick={() => reload()}>
                  Retry
                </Button>
              </CardContent>
            </Card>
          ) : null}

          <Card>
            <CardHeader>
              <CardTitle className="text-base">Lista</CardTitle>
            </CardHeader>
            <CardContent>
              <DataTable
                columns={columns}
                rows={data?.items ?? []}
                rowKey={(sa) => sa.id}
                loading={loading || !data}
                emptyTitle="Nenhuma service account."
                emptyDescription={canWrite ? 'Crie uma com «Nova SA».' : undefined}
                onRowClick={(sa) => navigate(`/admin/iam/service-accounts/${encodeURIComponent(sa.id)}`)}
                page={data?.page ?? page}
                perPage={data?.per_page ?? 25}
                total={data?.total ?? 0}
                onPageChange={setPage}
              />
            </CardContent>
          </Card>
        </div>

        <Card className="h-fit border-white/5">
          <CardHeader className="pb-2">
            <CardTitle className="text-sm font-medium text-muted-foreground">Summary</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-3 text-sm">
            <div className="flex justify-between gap-2">
              <span className="text-muted-foreground">Activas (página)</span>
              <span className="font-mono">{loading && !data ? '…' : activeCount}</span>
            </div>
            <div className="flex justify-between gap-2">
              <span className="text-muted-foreground">Total</span>
              <span className="font-mono">{data?.total ?? '…'}</span>
            </div>
            <p className="text-xs text-muted-foreground">
              Após rotate, actualize <code className="text-[11px]">XGIT_TOKEN</code> no ProjectEnv / runner.
            </p>
            <Button asChild variant="outline" size="sm">
              <Link to="/admin/audit">Auditoria</Link>
            </Button>
          </CardContent>
        </Card>
      </div>

      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <form onSubmit={handleCreate}>
            <DialogHeader>
              <DialogTitle>Nova service account</DialogTitle>
              <DialogDescription>
                Opcionalmente cria um utilizador forge (RoleBot) ligado à SA.
              </DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-3 py-4">
              <div className="flex flex-col gap-2">
                <Label htmlFor="sa-name">Nome</Label>
                <Input
                  id="sa-name"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="ci-xvpn"
                  autoFocus
                />
              </div>
              <div className="flex flex-col gap-2">
                <Label htmlFor="sa-forge">Forge username (opcional)</Label>
                <Input
                  id="sa-forge"
                  value={forgeUsername}
                  onChange={(e) => setForgeUsername(e.target.value)}
                  placeholder="ci-xvpn"
                  pattern="[a-z0-9_-]{3,32}"
                  title="3–32 chars: minúsculas, dígitos, _ ou -"
                />
              </div>
              {formError ? <p className="text-sm text-destructive">{formError}</p> : null}
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)} disabled={submitting}>
                Cancelar
              </Button>
              <Button type="submit" disabled={submitting || !name.trim()}>
                {submitting ? 'Criando…' : 'Criar'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
