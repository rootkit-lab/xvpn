import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Container, Plus, Play, Square, Trash2, Terminal, Rocket } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type Project, type XContainer } from '@/lib/api'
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
const EXTRA_PORTS = [3000, 3001, 5000, 8000, 8080, 8443] as const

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
      header: 'URLs',
      cell: (c) => (
        <div className="flex flex-col gap-1">
          {c.status === 'running' ? (
            <a href={c.url} target="_blank" rel="noreferrer" className="font-mono text-xs underline underline-offset-4">
              {c.fqdn}
            </a>
          ) : (
            <span className="text-muted-foreground font-mono text-xs">{c.fqdn}</span>
          )}
          {(c.extra_ports ?? []).map((ep) =>
            c.status === 'running' ? (
              <a
                key={ep.container_port}
                href={ep.url}
                target="_blank"
                rel="noreferrer"
                className="font-mono text-xs underline underline-offset-4"
              >
                {ep.fqdn}
              </a>
            ) : (
              <span key={ep.container_port} className="text-muted-foreground font-mono text-xs">
                {ep.fqdn}
              </span>
            ),
          )}
          {c.console_url ? (
            <a
              href={c.console_url}
              target="_blank"
              rel="noreferrer"
              className="font-mono text-xs text-muted-foreground underline underline-offset-4"
              title="Só na VPN"
            >
              console (VPN)
            </a>
          ) : null}
        </div>
      ),
    },
    { key: 'owner', header: 'Dono', cell: (c) => <span className="text-muted-foreground">{c.owner ?? '—'}</span> },
    {
      key: 'actions',
      header: '',
      cell: (c) => (
        <div className="flex gap-1 justify-end items-center flex-wrap">
          {canWrite && c.status === 'running' ? <DeployControl name={c.name} onDone={reload} /> : null}
          {canWrite ? <EnvControl name={c.name} env={c.env} onDone={reload} /> : null}
          {canWrite && c.status === 'running' ? <AddPortControl name={c.name} used={c.extra_ports ?? []} onDone={reload} /> : null}
          {canWrite && c.status === 'running' && (c.extra_ports ?? []).length > 0 ? (
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label="Remover última porta extra"
              title="Remover última porta extra"
              onClick={async (e) => {
                e.stopPropagation()
                const last = (c.extra_ports ?? [])[(c.extra_ports ?? []).length - 1]
                if (!last || !confirm(`Remover porta ${last.container_port}?`)) return
                try {
                  await api.deleteXContainerPort(c.name, last.container_port)
                  toast.success('Porta removida')
                  reload()
                } catch (err) {
                  toast.error(err instanceof ApiError ? err.message : 'Falha')
                }
              }}
            >
              <Trash2 className="size-3.5 opacity-60" />
            </Button>
          ) : null}
          {c.console_url && c.status === 'running' ? (
            <a
              href={c.console_url}
              target="_blank"
              rel="noreferrer"
              aria-label="Console VPN"
              title="Console VPN"
              className="inline-flex size-9 items-center justify-center rounded-md hover:bg-accent"
              onClick={(e) => e.stopPropagation()}
            >
              <Terminal className="size-4" />
            </a>
          ) : null}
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

function EnvControl({
  name,
  env,
  onDone,
}: {
  name: string
  env?: Record<string, string>
  onDone: () => void
}) {
  const [open, setOpen] = useState(false)
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    const lines = Object.entries(env ?? {})
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([k, v]) => `${k}=${v}`)
    setText(lines.join('\n'))
  }, [open, env])

  if (!open) {
    return (
      <Button
        type="button"
        size="sm"
        variant="ghost"
        aria-label="Env"
        title="Variáveis de ambiente"
        onClick={(e) => {
          e.stopPropagation()
          setOpen(true)
        }}
      >
        env
      </Button>
    )
  }

  return (
    <div className="flex flex-col gap-1 min-w-[16rem]" onClick={(e) => e.stopPropagation()}>
      <textarea
        className="min-h-[6rem] w-full rounded-md border bg-background px-2 py-1 font-mono text-xs"
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder={'KEY=value\nPORT=80'}
        spellCheck={false}
      />
      <div className="flex gap-1 justify-end">
        <Button type="button" size="sm" variant="ghost" onClick={() => setOpen(false)}>
          Cancelar
        </Button>
        <Button
          type="button"
          size="sm"
          disabled={busy}
          onClick={async () => {
            const next: Record<string, string> = {}
            for (const line of text.split('\n')) {
              const trimmed = line.trim()
              if (!trimmed || trimmed.startsWith('#')) continue
              const i = trimmed.indexOf('=')
              if (i <= 0) {
                toast.error(`Linha inválida: ${trimmed}`)
                return
              }
              next[trimmed.slice(0, i).trim()] = trimmed.slice(i + 1)
            }
            setBusy(true)
            try {
              await api.setXContainerEnv(name, { env: next })
              toast.success('Env aplicado (container reiniciado)')
              setOpen(false)
              onDone()
            } catch (err) {
              toast.error(err instanceof ApiError ? err.message : 'Falha no env')
            } finally {
              setBusy(false)
            }
          }}
        >
          Salvar
        </Button>
      </div>
    </div>
  )
}

function DeployControl({ name, onDone }: { name: string; onDone: () => void }) {
  const [projects, setProjects] = useState<Project[]>([])
  const [repo, setRepo] = useState('')
  const [mode, setMode] = useState<'static' | 'image'>('static')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    void api
      .listProjects('mine')
      .then((r) => setProjects(r.items ?? []))
      .catch(() => setProjects([]))
  }, [])

  if (projects.length === 0) return null

  return (
    <div className="flex items-center gap-1" onClick={(e) => e.stopPropagation()}>
      <Select value={repo} onValueChange={setRepo}>
        <SelectTrigger className="h-8 w-[14rem]" aria-label="Projecto">
          <SelectValue placeholder="projecto forge" />
        </SelectTrigger>
        <SelectContent>
          {projects.map((p) => {
            const key = p.full_name || `${p.org}/${p.slug}`
            return (
              <SelectItem key={key} value={key}>
                {key}
              </SelectItem>
            )
          })}
        </SelectContent>
      </Select>
      <Select value={mode} onValueChange={(v) => setMode(v as 'static' | 'image')}>
        <SelectTrigger className="h-8 w-[8.5rem]" aria-label="Modo deploy" title={mode === 'image' ? 'Requer imagem no registry.corp' : 'git archive → nginx'}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="static">static (git)</SelectItem>
          <SelectItem value="image">image (registry)</SelectItem>
        </SelectContent>
      </Select>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        aria-label="Deploy"
        disabled={!repo || busy}
        onClick={async () => {
          const [org, slug] = repo.split('/')
          if (!org || !slug) return
          setBusy(true)
          try {
            await api.deployXContainer(name, {
              org,
              slug,
              mode,
              ref: mode === 'image' ? 'latest' : 'main',
            })
            toast.success(`Deploy ${mode}: ${repo}`)
            onDone()
          } catch (err) {
            toast.error(err instanceof ApiError ? err.message : 'Falha no deploy')
          } finally {
            setBusy(false)
          }
        }}
      >
        <Rocket className="size-4" />
      </Button>
    </div>
  )
}

function AddPortControl({
  name,
  used,
  onDone,
}: {
  name: string
  used: { container_port: number }[]
  onDone: () => void
}) {
  const usedSet = new Set(used.map((u) => u.container_port))
  const available = EXTRA_PORTS.filter((p) => !usedSet.has(p))
  if (available.length === 0 || used.length >= 2) return null
  return (
    <Select
      onValueChange={async (v) => {
        try {
          await api.addXContainerPort(name, Number(v))
          toast.success(`Porta ${v} publicada`)
          onDone()
        } catch (err) {
          toast.error(err instanceof ApiError ? err.message : 'Falha')
        }
      }}
    >
      <SelectTrigger className="h-8 w-[7.5rem]" aria-label="Publicar porta" onClick={(e) => e.stopPropagation()}>
        <SelectValue placeholder="+ porta" />
      </SelectTrigger>
      <SelectContent>
        {available.map((p) => (
          <SelectItem key={p} value={String(p)}>
            :{p}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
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
          Ubuntu allowlist em Docker. HTTPS em <span className="font-mono">nome.container.ihuull.com</span>; extras{' '}
          <span className="font-mono">nome-3000.container…</span>; console ttyd em{' '}
          <span className="font-mono">xc-nome.corp</span> (só VPN). Sem porta nova no ufw.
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
