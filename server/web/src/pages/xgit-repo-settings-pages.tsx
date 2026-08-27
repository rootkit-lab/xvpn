import { type FormEvent, useCallback, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  api,
  ApiError,
  type Project,
  type ProjectCodespaceEnv,
  type ProjectEnvironment,
  type WebhookDelivery,
  type WebhookEvent,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitRepoPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { Checkbox } from '@/components/ui/checkbox'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import {
  GitCard,
  MembersForm,
  MembersRead,
  RulesForm,
  RulesRead,
} from '@/pages/project-detail-page'
import { CodespacesEnvCard } from '@/pages/xgit-codespaces-settings'

function useProjectSettings() {
  const { org = '', slug = '' } = useParams()
  const { user } = useAuth()
  const canWrite = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const { data, reload } = usePollingData(fetchProject, 20_000)
  return { org, slug, user, canWrite, data, reload }
}

function PageHeader({ title, description }: { title: string; description: string }) {
  return (
    <div className="mb-6 border-b border-border/60 pb-4">
      <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
      <p className="mt-1 text-sm text-muted-foreground">{description}</p>
    </div>
  )
}

export function XgitRepoSettingsGeneralPage() {
  const { org, slug, canWrite, data, reload } = useProjectSettings()
  if (!data) return <Skeleton className="h-40 w-full" />
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="General"
        description="Nome, visibilidade, network, arquivos XDRIVER e runners do projeto."
      />
      {canWrite ? <RulesForm project={data} onSaved={reload} /> : <RulesRead project={data} />}
      {canWrite ? (
        <DangerZoneCard project={data} org={org} slug={slug} onChanged={reload} />
      ) : null}
    </div>
  )
}

function DangerZoneCard({
  project,
  org,
  slug,
  onChanged,
}: {
  project: Project
  org: string
  slug: string
  onChanged: () => void
}) {
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [destOrg, setDestOrg] = useState('')
  const [confirmSlug, setConfirmSlug] = useState('')
  const archived = Boolean(project.archived_at)
  const full = `${org}/${slug}`

  async function toggleArchive() {
    setBusy(true)
    try {
      await api.updateProject(full, { archived: !archived })
      toast.success(archived ? 'Repositório desarquivado' : 'Repositório arquivado')
      onChanged()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao arquivar')
    } finally {
      setBusy(false)
    }
  }

  async function transfer() {
    const target = destOrg.trim().toLowerCase()
    if (!target || target === org) {
      toast.error('Informe a org de destino')
      return
    }
    setBusy(true)
    try {
      const next = await api.transferProject(full, target)
      toast.success(`Transferido para ${next.org}/${next.slug}`)
      navigate(xgitRepoPath(next.org, next.slug, 'settings/general'))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao transferir')
      setBusy(false)
    }
  }

  async function destroy() {
    if (confirmSlug !== slug) {
      toast.error(`Digite ${slug} para confirmar`)
      return
    }
    setBusy(true)
    try {
      await api.deleteProject(full, confirmSlug)
      toast.success('Repositório apagado')
      navigate('/xgit')
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao apagar')
      setBusy(false)
    }
  }

  return (
    <Card className="border-destructive/50">
      <CardHeader>
        <CardTitle className="text-base text-destructive">Danger zone</CardTitle>
        <CardDescription>
          Ações irreversíveis. Só admin com produto forge. Sem rename de slug.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <p className="text-sm font-medium">{archived ? 'Unarchive repository' : 'Archive repository'}</p>
            <p className="text-xs text-muted-foreground">
              Arquivados saem das listagens; o bare e os metadados permanecem.
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            className="border-destructive/40 text-destructive hover:bg-destructive/10"
            disabled={busy}
            onClick={toggleArchive}
          >
            {archived ? 'Unarchive' : 'Archive'}
          </Button>
        </div>

        <div className="border-t border-border/60 pt-4">
          <p className="text-sm font-medium">Transfer ownership</p>
          <p className="mb-2 text-xs text-muted-foreground">
            Muda a organização e move o bare se o path mudar. Maintainer+ na origem e no destino.
          </p>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              placeholder="org destino"
              value={destOrg}
              onChange={(e) => setDestOrg(e.target.value)}
              disabled={busy}
              className="sm:max-w-xs"
            />
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button
                  type="button"
                  variant="outline"
                  className="border-destructive/40 text-destructive hover:bg-destructive/10"
                  disabled={busy || !destOrg.trim()}
                >
                  Transfer
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>Transferir {full}?</AlertDialogTitle>
                  <AlertDialogDescription>
                    O repositório passará a {destOrg.trim().toLowerCase()}/{slug}. Remotes e URLs
                    mudam.
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>Cancelar</AlertDialogCancel>
                  <AlertDialogAction onClick={transfer}>Transferir</AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </div>
        </div>

        <div className="border-t border-border/60 pt-4">
          <p className="text-sm font-medium">Delete this repository</p>
          <p className="mb-2 text-xs text-muted-foreground">
            Apaga bare, membros, secrets/envs e webhooks. Digite o slug para confirmar.
          </p>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              placeholder={slug}
              value={confirmSlug}
              onChange={(e) => setConfirmSlug(e.target.value)}
              disabled={busy}
              className="sm:max-w-xs"
              autoComplete="off"
            />
            <AlertDialog>
              <AlertDialogTrigger asChild>
                <Button type="button" variant="destructive" disabled={busy || confirmSlug !== slug}>
                  Delete
                </Button>
              </AlertDialogTrigger>
              <AlertDialogContent>
                <AlertDialogHeader>
                  <AlertDialogTitle>Apagar {full}?</AlertDialogTitle>
                  <AlertDialogDescription>
                    Irreversível. Confirme que digitou o slug corretamente.
                  </AlertDialogDescription>
                </AlertDialogHeader>
                <AlertDialogFooter>
                  <AlertDialogCancel>Cancelar</AlertDialogCancel>
                  <AlertDialogAction onClick={destroy}>Apagar</AlertDialogAction>
                </AlertDialogFooter>
              </AlertDialogContent>
            </AlertDialog>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}

export function XgitRepoSettingsCollaboratorsPage() {
  const { canWrite, data, reload } = useProjectSettings()
  if (!data) return <Skeleton className="h-40 w-full" />
  return (
    <div>
      <PageHeader
        title="Collaborators"
        description="Membros do repositório e papéis (owner, maintainer, developer…)."
      />
      {canWrite ? <MembersForm project={data} onSaved={reload} /> : <MembersRead project={data} />}
    </div>
  )
}

export function XgitRepoSettingsDeployKeysPage() {
  const { org, slug, canWrite } = useProjectSettings()
  const full = `${org}/${slug}`
  const fetchKeys = useCallback(() => api.listProjectDeployKeys(full), [full])
  const { data, reload } = usePollingData(fetchKeys, 20_000)
  const [title, setTitle] = useState('')
  const [publicKey, setPublicKey] = useState('')
  const [readOnly, setReadOnly] = useState(true)
  const [busy, setBusy] = useState(false)

  async function onAdd(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createProjectDeployKey(full, {
        title: title.trim(),
        public_key: publicKey.trim(),
        read_only: readOnly,
      })
      setTitle('')
      setPublicKey('')
      setReadOnly(true)
      toast.success('Deploy key adicionada')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao adicionar')
    } finally {
      setBusy(false)
    }
  }

  async function onDelete(id: number) {
    setBusy(true)
    try {
      await api.deleteProjectDeployKey(full, id)
      toast.success('Deploy key removida')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao remover')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Deploy keys"
        description="Chaves SSH só deste repositório (não são as chaves pessoais do usuário)."
      />
      {canWrite ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Add deploy key</CardTitle>
            <CardDescription>Read-only bloqueia git push (receive-pack).</CardDescription>
          </CardHeader>
          <CardContent>
            <form className="flex flex-col gap-3" onSubmit={onAdd}>
              <div className="space-y-1">
                <Label htmlFor="dk-title">Title</Label>
                <Input
                  id="dk-title"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  required
                  disabled={busy}
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="dk-key">Key</Label>
                <Input
                  id="dk-key"
                  value={publicKey}
                  onChange={(e) => setPublicKey(e.target.value)}
                  placeholder="ssh-ed25519 AAAA…"
                  required
                  disabled={busy}
                  className="font-mono text-xs"
                />
              </div>
              <label className="flex items-center gap-2 text-sm">
                <Checkbox checked={readOnly} onCheckedChange={(v) => setReadOnly(v === true)} />
                Allow read-only access (no push)
              </label>
              <Button type="submit" disabled={busy || !title.trim() || !publicKey.trim()}>
                Add key
              </Button>
            </form>
          </CardContent>
        </Card>
      ) : null}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Keys</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {!data ? <Skeleton className="h-16 w-full" /> : null}
          {data?.items.length === 0 ? (
            <p className="text-sm text-muted-foreground">Nenhuma deploy key.</p>
          ) : null}
          {data?.items.map((k) => (
            <div
              key={k.id}
              className="flex flex-col gap-1 border-b border-border/50 pb-3 last:border-0 sm:flex-row sm:items-center sm:justify-between"
            >
              <div>
                <p className="text-sm font-medium">{k.title}</p>
                <p className="font-mono text-xs text-muted-foreground">{k.fingerprint}</p>
                <p className="text-xs text-muted-foreground">
                  {k.read_only ? 'read-only' : 'read/write'}
                </p>
              </div>
              {canWrite ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  onClick={() => onDelete(k.id)}
                >
                  Delete
                </Button>
              ) : null}
            </div>
          ))}
        </CardContent>
      </Card>
    </div>
  )
}

export function XgitRepoSettingsBranchesPage() {
  const { org, slug, user, canWrite } = useProjectSettings()
  return (
    <div>
      <PageHeader
        title="Branches"
        description="Default branch, proteções e Rules (approvals + status checks) do repositório."
      />
      <GitCard org={org} slug={slug} username={user?.username ?? ''} canWrite={canWrite} />
    </div>
  )
}

export function XgitRepoSettingsActionsPage() {
  const { org, slug, canWrite, data, reload } = useProjectSettings()
  const [busy, setBusy] = useState(false)
  const [platformsDraft, setPlatformsDraft] = useState<string | null>(null)
  const full = `${org}/${slug}`

  const loadedPlatforms = (data?.act_platforms ?? []).join('\n')
  const platformsText = platformsDraft ?? loadedPlatforms
  const platformsDirty = platformsDraft !== null && platformsDraft !== loadedPlatforms

  async function toggleForkPRs(next: boolean) {
    setBusy(true)
    try {
      await api.updateProject(full, { actions_fork_prs: next })
      toast.success(next ? 'Actions em PRs externos ligados' : 'Actions em PRs externos desligados')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao salvar')
    } finally {
      setBusy(false)
    }
  }

  async function saveActPlatforms(e: FormEvent) {
    e.preventDefault()
    if (!canWrite) return
    const act_platforms = platformsText
      .split(/[\n,]+/)
      .map((line) => line.trim())
      .filter(Boolean)
    setBusy(true)
    try {
      await api.updateProject(full, { act_platforms })
      toast.success('Imagem CI do repositório actualizada')
      setPlatformsDraft(null)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao salvar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Actions"
        description="Workflows CI no forge (act + runner da malha). Secrets ficam em Secrets and variables."
      />
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Workflows</CardTitle>
          <CardDescription>
            Arquivos em <code className="text-xs">.github/workflows/*.yml</code>. Runners do projeto
            configuram-se em General.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild variant="outline" size="sm">
            <Link to={xgitRepoPath(org, slug, 'actions')}>Abrir Actions</Link>
          </Button>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle className="text-base">CI runner image</CardTitle>
          <CardDescription>
            Mapeamento <code className="text-xs">runs-on</code> → imagem no{' '}
            <code className="text-xs">registry.corp</code> (formato{' '}
            <code className="text-xs">ubuntu-latest=registry.corp…/org/slug:ci-tag</code>). Sobrepõe
            o fallback global <code className="text-xs">XVPN_ACT_PLATFORMS</code> do peer.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {!data ? (
            <Skeleton className="h-24 w-full" />
          ) : (
            <form className="flex flex-col gap-3" onSubmit={(e) => void saveActPlatforms(e)}>
              <Label htmlFor="act-platforms">Act platforms</Label>
              <Textarea
                id="act-platforms"
                rows={3}
                className="font-mono text-xs"
                placeholder="ubuntu-latest=registry.corp.ihuull.com/xcorp/meu-repo:ci-2026-08-27"
                value={platformsText}
                disabled={!canWrite || busy}
                onChange={(e) => setPlatformsDraft(e.target.value)}
              />
              {canWrite ? (
                <Button type="submit" size="sm" disabled={busy || !platformsDirty}>
                  Guardar imagem CI
                </Button>
              ) : null}
            </form>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Permissions</CardTitle>
          <CardDescription>
            Com a opção desligada (default), só developer+ (ou forge) dispara workflows ao abrir PR —
            equivalente a não correr Actions de fork PRs no GitHub. O XGIT ainda não tem forks
            first-class.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {!data ? (
            <Skeleton className="h-8 w-48" />
          ) : (
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={Boolean(data.actions_fork_prs)}
                disabled={!canWrite || busy}
                onCheckedChange={(v) => {
                  if (canWrite) void toggleForkPRs(v === true)
                }}
              />
              Run workflows from external / fork-like pull requests
            </label>
          )}
        </CardContent>
      </Card>
    </div>
  )
}

export function XgitRepoSettingsSecretsPage() {
  const { org, slug, user, data } = useProjectSettings()
  if (!data) return <Skeleton className="h-40 w-full" />
  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Secrets and variables"
        description="Secrets e variáveis no nível do repositório (Repository). Para staging/production, use Environments."
      />
      <p className="text-sm text-muted-foreground">
        Escopo: <strong>Repository</strong>. Secrets por ambiente ficam em{' '}
        <Link className="underline underline-offset-4" to={xgitRepoPath(org, slug, 'settings/environments')}>
          Environments
        </Link>
        .
      </p>
      <CodespacesEnvCard
        org={org}
        slug={slug}
        myRole={data.members?.find((m) => m.user_id === user?.id)?.role}
      />
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Codespaces machine</CardTitle>
          <CardDescription>
            Imagem e CPU são fixos na plataforma — não há picker de machine type (gap vs GitHub).
          </CardDescription>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          <p>
            Imagem <code className="text-xs">ihuull/codespace:1.98.2</code> · ~1,5 GiB / 1 vCPU ·
            idle-stop 30 min. Detalhe em{' '}
            <code className="text-xs">docs/runbooks/codespaces.md</code>.
          </p>
        </CardContent>
      </Card>
    </div>
  )
}

export function XgitRepoSettingsPagesPage() {
  const { org, slug, canWrite } = useProjectSettings()
  const repo = `${org}/${slug}`
  const fetchPages = useCallback(() => api.getProjectPages(repo), [repo])
  const { data, reload } = usePollingData(fetchPages, 20_000)
  const [busy, setBusy] = useState(false)

  async function publish(source: 'docs' | 'public') {
    setBusy(true)
    try {
      const res = await api.publishProjectPages(repo, source)
      toast.success(res.url ? `Pages: ${res.url}` : 'Pages publicados')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao publicar Pages')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <PageHeader
        title="Pages"
        description="Site estático do repositório a partir de docs/ ou public/ (intranet)."
      />
      {!data ? (
        <Skeleton className="h-32 w-full" />
      ) : (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">GitHub Pages (XGIT)</CardTitle>
            <CardDescription>
              {data.published
                ? 'Site publicado. Fonte tipicamente docs/ ou public/ no default branch.'
                : 'Ainda não publicado. Maintainer/admin pode publicar a partir da pasta docs ou public.'}
            </CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            {data.url ? (
              <p className="text-sm">
                URL:{' '}
                <a className="underline underline-offset-4" href={data.url} target="_blank" rel="noreferrer">
                  {data.url}
                </a>
              </p>
            ) : (
              <p className="text-sm text-muted-foreground">Sem URL ainda.</p>
            )}
            {canWrite ? (
              <div className="flex flex-wrap gap-2">
                <Button type="button" size="sm" disabled={busy} onClick={() => publish('docs')}>
                  Publicar de docs/
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => publish('public')}
                >
                  Publicar de public/
                </Button>
              </div>
            ) : null}
          </CardContent>
        </Card>
      )}
    </div>
  )
}

export function XgitRepoSettingsSecurityPage() {
  const { org, slug } = useProjectSettings()
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Code security"
        description="Findings (Dependabot / code / secret scanning) e relatórios privados."
      />
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Security overview</CardTitle>
          <CardDescription>
            A UI completa de alertas fica na aba Security do repositório (como no GitHub).
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Button asChild variant="outline" size="sm">
            <Link to={xgitRepoPath(org, slug, 'security')}>Abrir Security</Link>
          </Button>
        </CardContent>
      </Card>
    </div>
  )
}

export function XgitRepoSettingsWebhooksPage() {
  const { org, slug, user, canWrite, data } = useProjectSettings()
  const members = data?.members ?? []
  const myRole = members.find((m) => m.user_id === user?.id)?.role
  const canManage =
    canWrite || myRole === 'owner' || myRole === 'maintainer'

  const path = `${org}/${slug}`
  const fetchHooks = useCallback(() => api.listProjectWebhooks(path), [path])
  const { data: hooksData, reload } = usePollingData(fetchHooks, 15_000)

  const [url, setUrl] = useState('')
  const [secret, setSecret] = useState('')
  const [events, setEvents] = useState<Record<WebhookEvent, boolean>>({
    push: true,
    pull_request: true,
    release: false,
  })
  const [busy, setBusy] = useState(false)
  const [selectedId, setSelectedId] = useState<number | null>(null)

  const fetchDeliveries = useCallback(() => {
    if (selectedId == null) return Promise.resolve({ items: [] as WebhookDelivery[] })
    return api.listWebhookDeliveries(path, selectedId)
  }, [path, selectedId])
  const { data: deliveriesData, reload: reloadDeliveries } = usePollingData(fetchDeliveries, 10_000)

  function toggleEvent(ev: WebhookEvent) {
    setEvents((cur) => ({ ...cur, [ev]: !cur[ev] }))
  }

  async function createHook(e: FormEvent) {
    e.preventDefault()
    const selected = (Object.keys(events) as WebhookEvent[]).filter((k) => events[k])
    if (!url.trim() || selected.length === 0) {
      toast.error('URL e ao menos um evento são obrigatórios')
      return
    }
    setBusy(true)
    try {
      await api.createProjectWebhook(path, {
        url: url.trim(),
        secret: secret.trim() || undefined,
        events: selected,
        active: true,
      })
      toast.success('Webhook criado')
      setUrl('')
      setSecret('')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar webhook')
    } finally {
      setBusy(false)
    }
  }

  async function setActive(id: number, active: boolean) {
    try {
      await api.patchProjectWebhook(path, id, { active })
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao atualizar')
    }
  }

  async function removeHook(id: number) {
    if (!confirm('Remover este webhook?')) return
    try {
      await api.deleteProjectWebhook(path, id)
      if (selectedId === id) setSelectedId(null)
      toast.success('Webhook removido')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao remover')
    }
  }

  if (!data) return <Skeleton className="h-40 w-full" />

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Webhooks"
        description="POST JSON em cada evento (push, pull_request, release). Headers X-XGIT-Event / X-XGIT-Delivery / X-XGIT-Signature."
      />

      {canManage && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Adicionar webhook</CardTitle>
            <CardDescription>
              URL http(s); redes da malha (10.x) permitidas. Loopback e metadata bloqueados.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <form className="flex flex-col gap-4" onSubmit={createHook}>
              <div className="grid gap-1">
                <Label htmlFor="hook-url">Payload URL</Label>
                <Input
                  id="hook-url"
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                  placeholder="https://example.corp/hooks/xgit"
                  spellCheck={false}
                />
              </div>
              <div className="grid gap-1">
                <Label htmlFor="hook-secret">Secret (opcional)</Label>
                <Input
                  id="hook-secret"
                  type="password"
                  value={secret}
                  onChange={(e) => setSecret(e.target.value)}
                  placeholder="HMAC-SHA256 → X-XGIT-Signature"
                  autoComplete="new-password"
                />
              </div>
              <div className="flex flex-wrap gap-4">
                {(['push', 'pull_request', 'release'] as WebhookEvent[]).map((ev) => (
                  <label key={ev} className="flex items-center gap-2 text-sm">
                    <Checkbox
                      checked={events[ev]}
                      onCheckedChange={() => toggleEvent(ev)}
                    />
                    <code className="text-xs">{ev}</code>
                  </label>
                ))}
              </div>
              <Button type="submit" disabled={busy} className="w-fit">
                {busy ? 'Salvando…' : 'Add webhook'}
              </Button>
            </form>
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Hooks configurados</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {!hooksData ? (
            <Skeleton className="h-16 w-full" />
          ) : hooksData.items.length === 0 ? (
            <p className="text-sm text-muted-foreground">Nenhum webhook ainda.</p>
          ) : (
            hooksData.items.map((h) => (
              <div
                key={h.id}
                className="flex flex-col gap-2 rounded-md border border-border/60 p-3 sm:flex-row sm:items-center sm:justify-between"
              >
                <div className="min-w-0">
                  <button
                    type="button"
                    className="truncate text-left text-sm font-medium hover:underline"
                    onClick={() => {
                      setSelectedId(h.id)
                      void reloadDeliveries()
                    }}
                  >
                    {h.url}
                  </button>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {h.events.join(', ')}
                    {h.has_secret ? ' · secret' : ''}
                    {h.active ? '' : ' · inativo'}
                  </p>
                </div>
                {canManage && (
                  <div className="flex shrink-0 gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => void setActive(h.id, !h.active)}
                    >
                      {h.active ? 'Desativar' : 'Ativar'}
                    </Button>
                    <Button
                      type="button"
                      variant="destructive"
                      size="sm"
                      onClick={() => void removeHook(h.id)}
                    >
                      Remover
                    </Button>
                  </div>
                )}
              </div>
            ))
          )}
        </CardContent>
      </Card>

      {selectedId != null && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Recent deliveries</CardTitle>
            <CardDescription>Últimas entregas do hook #{selectedId}.</CardDescription>
          </CardHeader>
          <CardContent>
            {!deliveriesData ? (
              <Skeleton className="h-24 w-full" />
            ) : deliveriesData.items.length === 0 ? (
              <p className="text-sm text-muted-foreground">Sem entregas ainda.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead>
                    <tr className="border-b border-border/60 text-muted-foreground">
                      <th className="py-2 pr-3 font-medium">Event</th>
                      <th className="py-2 pr-3 font-medium">Status</th>
                      <th className="py-2 pr-3 font-medium">OK</th>
                      <th className="py-2 font-medium">When</th>
                    </tr>
                  </thead>
                  <tbody>
                    {deliveriesData.items.map((d) => (
                      <tr key={d.id} className="border-b border-border/40">
                        <td className="py-2 pr-3">
                          <code className="text-xs">{d.event}</code>
                        </td>
                        <td className="py-2 pr-3">{d.status_code || '—'}</td>
                        <td className="py-2 pr-3">{d.success ? 'yes' : d.error || 'no'}</td>
                        <td className="py-2 text-muted-foreground">
                          {new Date(d.created_at).toLocaleString()}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  )
}

export function XgitRepoSettingsEnvironmentsPage() {
  const { org, slug, user, canWrite, data } = useProjectSettings()
  const members = data?.members ?? []
  const myRole = members.find((m) => m.user_id === user?.id)?.role
  const canManage = canWrite || myRole === 'owner' || myRole === 'maintainer'
  const path = `${org}/${slug}`

  const fetchEnvs = useCallback(() => api.listProjectEnvironments(path), [path])
  const { data: envData, reload } = usePollingData(fetchEnvs, 15_000)

  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [selected, setSelected] = useState<string | null>(null)
  const [secretRows, setSecretRows] = useState<
    { name: string; value: string; secret: boolean; has_value: boolean }[]
  >([])
  const [secretsBusy, setSecretsBusy] = useState(false)

  const loadSecrets = useCallback(async (envName: string) => {
    const res = await api.getProjectEnvironmentSecrets(path, envName)
    setSecretRows(
      res.items.map((it: ProjectCodespaceEnv) => ({
        name: it.name,
        value: it.value ?? '',
        secret: it.secret,
        has_value: it.has_value,
      })),
    )
  }, [path])

  async function createEnv(e: FormEvent) {
    e.preventDefault()
    const n = name.trim()
    if (!n) {
      toast.error('Nome obrigatório')
      return
    }
    setBusy(true)
    try {
      await api.createProjectEnvironment(path, { name: n })
      toast.success('Environment criado')
      setName('')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar environment')
    } finally {
      setBusy(false)
    }
  }

  async function removeEnv(envName: string) {
    if (!confirm(`Remover environment "${envName}" e seus secrets?`)) return
    try {
      await api.deleteProjectEnvironment(path, envName)
      if (selected === envName) {
        setSelected(null)
        setSecretRows([])
      }
      toast.success('Environment removido')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao remover')
    }
  }

  async function selectEnv(envName: string) {
    setSelected(envName)
    try {
      await loadSecrets(envName)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao carregar secrets')
    }
  }

  async function saveSecrets(e: FormEvent) {
    e.preventDefault()
    if (!selected) return
    setSecretsBusy(true)
    try {
      await api.putProjectEnvironmentSecrets(
        path,
        selected,
        secretRows
          .filter((r) => r.name.trim())
          .map((r) => ({ name: r.name.trim(), value: r.value, secret: r.secret })),
      )
      toast.success('Secrets do environment salvos')
      await loadSecrets(selected)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao salvar secrets')
    } finally {
      setSecretsBusy(false)
    }
  }

  if (!data) return <Skeleton className="h-40 w-full" />

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Environments"
        description="Ambientes de deploy (staging/production) com secrets próprios. Protection rules avançadas ficam para depois."
      />

      {canManage && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Novo environment</CardTitle>
            <CardDescription>Nome único no repositório (letras, números, _ e -).</CardDescription>
          </CardHeader>
          <CardContent>
            <form className="flex flex-wrap items-end gap-3" onSubmit={createEnv}>
              <div className="grid min-w-[12rem] flex-1 gap-1">
                <Label htmlFor="env-name">Nome</Label>
                <Input
                  id="env-name"
                  value={name}
                  onChange={(ev) => setName(ev.target.value)}
                  placeholder="staging"
                  spellCheck={false}
                />
              </div>
              <Button type="submit" disabled={busy}>
                {busy ? 'Criando…' : 'Criar'}
              </Button>
            </form>
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Environments</CardTitle>
          <CardDescription>
            Secrets de repositório ficam em{' '}
            <Link className="underline underline-offset-4" to={xgitRepoPath(org, slug, 'settings/secrets')}>
              Secrets and variables
            </Link>
            .
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {!envData ? (
            <Skeleton className="h-16 w-full" />
          ) : envData.items.length === 0 ? (
            <p className="text-sm text-muted-foreground">Nenhum environment ainda.</p>
          ) : (
            envData.items.map((env: ProjectEnvironment) => (
              <div
                key={env.id}
                className="flex flex-col gap-2 rounded-md border border-border/60 p-3 sm:flex-row sm:items-center sm:justify-between"
              >
                <button
                  type="button"
                  className="truncate text-left text-sm font-medium hover:underline"
                  onClick={() => void selectEnv(env.name)}
                >
                  {env.name}
                </button>
                {canManage && (
                  <Button type="button" variant="destructive" size="sm" onClick={() => void removeEnv(env.name)}>
                    Remover
                  </Button>
                )}
              </div>
            ))
          )}
        </CardContent>
      </Card>

      {selected && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Secrets — {selected}</CardTitle>
            <CardDescription>
              Entregues ao runner só se o job declarar este environment (o act atual ainda não envia o nome no claim).
            </CardDescription>
          </CardHeader>
          <CardContent>
            {canManage ? (
              <form className="flex flex-col gap-4" onSubmit={saveSecrets}>
                {secretRows.map((row, i) => (
                  <div key={i} className="grid gap-2 sm:grid-cols-[1fr_1fr_auto_auto] sm:items-end">
                    <div className="grid gap-1">
                      <Label htmlFor={`env-sec-name-${i}`}>Nome</Label>
                      <Input
                        id={`env-sec-name-${i}`}
                        value={row.name}
                        spellCheck={false}
                        placeholder="DEPLOY_KEY"
                        onChange={(ev) =>
                          setSecretRows((cur) =>
                            cur.map((r, j) => (j === i ? { ...r, name: ev.target.value } : r)),
                          )
                        }
                      />
                    </div>
                    <div className="grid gap-1">
                      <Label htmlFor={`env-sec-val-${i}`}>Valor</Label>
                      <Input
                        id={`env-sec-val-${i}`}
                        type={row.secret ? 'password' : 'text'}
                        value={row.value}
                        spellCheck={false}
                        placeholder={row.secret && row.has_value ? '•••• (vazio mantém)' : ''}
                        onChange={(ev) =>
                          setSecretRows((cur) =>
                            cur.map((r, j) => (j === i ? { ...r, value: ev.target.value } : r)),
                          )
                        }
                      />
                    </div>
                    <label className="flex items-center gap-2 pb-2 text-sm">
                      <Checkbox
                        checked={row.secret}
                        onCheckedChange={(v) =>
                          setSecretRows((cur) =>
                            cur.map((r, j) => (j === i ? { ...r, secret: v === true } : r)),
                          )
                        }
                      />
                      Secret
                    </label>
                    <Button
                      type="button"
                      variant="ghost"
                      onClick={() => setSecretRows((cur) => cur.filter((_, j) => j !== i))}
                    >
                      Remover
                    </Button>
                  </div>
                ))}
                <div className="flex gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() =>
                      setSecretRows((cur) => [
                        ...cur,
                        { name: '', value: '', secret: false, has_value: false },
                      ])
                    }
                    disabled={secretRows.length >= 32}
                  >
                    Adicionar
                  </Button>
                  <Button type="submit" disabled={secretsBusy}>
                    {secretsBusy ? 'Salvando…' : 'Salvar'}
                  </Button>
                </div>
              </form>
            ) : (
              <p className="text-sm text-muted-foreground">Somente maintainer+ edita secrets de environment.</p>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  )
}
