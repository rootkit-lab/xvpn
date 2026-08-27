import { useCallback, useState, type FormEvent } from 'react'
import { Container, Plus, Play, Square, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type XContainer } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { DataTable, type DataTableColumn } from '@/components/data-table'

const IMAGES = ['ubuntu:24.04', 'ubuntu:22.04', 'nginx:alpine'] as const

export function XContainersPage() {
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'containers')
  const fetchItems = useCallback(() => api.listXContainers('all'), [])
  const { data, loading, reload } = usePollingData(fetchItems, 15_000)

  const columns: DataTableColumn<XContainer>[] = [
    { key: 'name', header: 'Nome', cell: (c) => <span className="font-medium">{c.name}</span> },
    { key: 'image', header: 'Imagem', cell: (c) => <span className="text-muted-foreground font-mono text-xs">{c.image}</span> },
    {
      key: 'status',
      header: 'Status',
      cell: (c) => (
        <Badge variant={c.status === 'running' ? 'secondary' : c.status === 'error' ? 'destructive' : 'outline'}>
          {c.status}
        </Badge>
      ),
    },
    {
      key: 'url',
      header: 'URL',
      cell: (c) =>
        c.status === 'running' ? (
          <a href={c.url} target="_blank" rel="noreferrer" className="font-mono text-xs underline underline-offset-4">
            {c.fqdn}
          </a>
        ) : (
          <span className="text-muted-foreground font-mono text-xs">{c.fqdn}</span>
        ),
    },
    { key: 'owner', header: 'Dono', cell: (c) => <span className="text-muted-foreground">{c.owner ?? '—'}</span> },
    {
      key: 'actions',
      header: '',
      cell: (c) => (
        <div className="flex gap-1 justify-end">
          {canWrite && c.status !== 'running' ? (
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label="Iniciar"
              onClick={async (e) => {
                e.stopPropagation()
                try {
                  await api.startXContainer(c.name)
                  toast.success('Iniciado')
                  reload()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : 'Falha')
                }
              }}
            >
              <Play className="size-4" />
            </Button>
          ) : null}
          {canWrite && c.status === 'running' ? (
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label="Parar"
              onClick={async (e) => {
                e.stopPropagation()
                try {
                  await api.stopXContainer(c.name)
                  toast.success('Parado')
                  reload()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : 'Falha')
                }
              }}
            >
              <Square className="size-4" />
            </Button>
          ) : null}
          {canWrite ? (
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label="Apagar"
              onClick={async (e) => {
                e.stopPropagation()
                if (!confirm(`Apagar ${c.name}?`)) return
                try {
                  await api.deleteXContainer(c.name)
                  toast.success('Apagado')
                  reload()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : 'Falha')
                }
              }}
            >
              <Trash2 className="size-4" />
            </Button>
          ) : null}
        </div>
      ),
    },
  ]

  return (
    <div className="flex flex-col gap-6">
      {canWrite ? <CreateForm onCreated={reload} /> : null}
      <DataTable
        columns={columns}
        rows={data?.items ?? []}
        rowKey={(c) => c.name}
        loading={loading || !data}
        emptyTitle="Nenhum container ainda."
        page={1}
        perPage={50}
        total={data?.items.length ?? 0}
        onPageChange={() => undefined}
      />
    </div>
  )
}

function CreateForm({ onCreated }: { onCreated: () => void }) {
  const [name, setName] = useState('')
  const [image, setImage] = useState<string>(IMAGES[0])
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      const created = await api.createXContainer({
        name: name.trim().toLowerCase(),
        image,
        network: 'public',
      })
      setName('')
      toast.success(`Criado: ${created.url}`)
      onCreated()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Container className="size-4" />
          Novo container
        </CardTitle>
        <CardDescription>
          Ubuntu allowlist em Docker. HTTPS em <span className="font-mono">nome.container.ihuull.com</span> (porta 80 do
          container → Nginx). Sem porta nova no ufw.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form className="flex flex-wrap items-end gap-3" onSubmit={submit}>
          <div className="grid gap-1.5">
            <Label htmlFor="xc-name">Nome</Label>
            <Input
              id="xc-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="my-app"
              pattern="[a-z][a-z0-9-]{1,30}[a-z0-9]"
              required
              className="w-40"
            />
          </div>
          <div className="grid gap-1.5">
            <Label>Imagem</Label>
            <Select value={image} onValueChange={setImage}>
              <SelectTrigger className="w-44">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {IMAGES.map((img) => (
                  <SelectItem key={img} value={img}>
                    {img}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <Button type="submit" disabled={busy}>
            <Plus className="size-4" />
            Criar
          </Button>
        </form>
      </CardContent>
    </Card>
  )
}
