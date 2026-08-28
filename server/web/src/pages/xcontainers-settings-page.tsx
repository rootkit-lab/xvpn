import { useCallback, useState } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type XContainerSettings } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Badge } from '@/components/ui/badge'

export function XContainersSettingsPage() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'containers')
  const fetchSettings = useCallback(() => api.getXContainerSettings(), [])
  const { data, loading, error, reload } = usePollingData(fetchSettings, 30_000)
  const [plain, setPlain] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function rotateToken() {
    if (!confirm('Rodar o service token? Containers que usam o token antigo deixam de autenticar no /api/services/llm.')) {
      return
    }
    setBusy(true)
    setPlain(null)
    try {
      const got = await api.issueXContainerServiceToken()
      setPlain(got.service_token)
      toast.success('Token emitido — copie agora (só aparece uma vez)')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao emitir token')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XCONTAINERS</p>
        <h2 className="font-display text-2xl font-semibold tracking-tight">Configurações</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Política do produto. Env, portas e deploy ficam em cada{' '}
          <Link to="/admin/xcontainers" className="underline underline-offset-4">
            instância
          </Link>
          .
        </p>
      </div>

      {error && <p className="text-sm text-destructive">{error}</p>}
      {loading || !data ? (
        <Skeleton className="h-48 w-full" />
      ) : (
        <>
          <QuotasCard data={data} />
          <AllowlistCard data={data} />
          <ServiceTokenCard
            hasToken={data.has_service_token}
            canWrite={canWrite}
            busy={busy}
            plain={plain}
            onRotate={() => void rotateToken()}
            onClearPlain={() => setPlain(null)}
          />
        </>
      )}
    </div>
  )
}

function QuotasCard({ data }: { data: XContainerSettings }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Quotas</CardTitle>
        <CardDescription>
          Tetos do host (constantes do servidor). HTTP primary e extras partilham o pool de portas.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <dl className="grid gap-4 sm:grid-cols-3">
          <Item label="Por utilizador" value={String(data.max_per_user)} />
          <Item label="Por super_admin" value={String(data.max_per_user_super)} />
          <Item label="Global no host" value={String(data.max_total)} />
        </dl>
      </CardContent>
    </Card>
  )
}

function AllowlistCard({ data }: { data: XContainerSettings }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Imagens e portas</CardTitle>
        <CardDescription>Allowlist de imagens Docker e portas extra publicáveis (nome-PORT.container).</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <div>
          <p className="mb-2 text-sm text-muted-foreground">Imagens</p>
          <div className="flex flex-wrap gap-2">
            {data.images.map((img) => (
              <Badge key={img} variant="outline" className="font-mono text-xs">
                {img}
              </Badge>
            ))}
          </div>
        </div>
        <div>
          <p className="mb-2 text-sm text-muted-foreground">Portas extra</p>
          <div className="flex flex-wrap gap-2">
            {data.extra_ports.map((p) => (
              <Badge key={p} variant="secondary" className="font-mono text-xs">
                :{p}
              </Badge>
            ))}
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

function ServiceTokenCard({
  hasToken,
  canWrite,
  busy,
  plain,
  onRotate,
  onClearPlain,
}: {
  hasToken: boolean
  canWrite: boolean
  busy: boolean
  plain: string | null
  onRotate: () => void
  onClearPlain: () => void
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Service token LLM</CardTitle>
        <CardDescription>
          Bearer para containers da intranet (ex. intel-feed) em <code className="font-mono text-xs">/api/services/llm/*</code>.
          A key do provider fica no VPS — o container só recebe o texto. Catálogo LLM em{' '}
          <Link to="/admin/settings?tab=models" className="underline underline-offset-4">
            Core → Models
          </Link>
          .
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <p className="text-sm">
          Estado:{' '}
          <Badge variant={hasToken ? 'secondary' : 'outline'}>{hasToken ? 'configurado' : 'não configurado'}</Badge>
        </p>
        {plain ? (
          <div className="rounded-md border border-amber-500/40 bg-amber-500/5 p-3">
            <p className="mb-2 text-sm text-muted-foreground">Copie agora — não será mostrado de novo.</p>
            <code className="block break-all font-mono text-xs">{plain}</code>
            <Button type="button" size="sm" variant="ghost" className="mt-2" onClick={onClearPlain}>
              Ocultar
            </Button>
          </div>
        ) : null}
        {canWrite ? (
          <Button type="button" variant="outline" disabled={busy} onClick={onRotate}>
            {busy ? 'A emitir…' : hasToken ? 'Rodar token' : 'Emitir token'}
          </Button>
        ) : (
          <p className="text-sm text-muted-foreground">Sem permissão de escrita no produto containers.</p>
        )}
      </CardContent>
    </Card>
  )
}

function Item({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="font-medium font-mono">{value}</dd>
    </div>
  )
}
