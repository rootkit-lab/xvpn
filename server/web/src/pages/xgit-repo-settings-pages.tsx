import { type FormEvent, useCallback, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  api,
  ApiError,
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
import { Checkbox } from '@/components/ui/checkbox'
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

function ComingSoon({
  title,
  description,
  githubHint,
}: {
  title: string
  description: string
  githubHint: string
}) {
  return (
    <div>
      <PageHeader title={title} description={description} />
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Em breve</CardTitle>
          <CardDescription>
            Ainda não há API/UI no XGIT. No GitHub: {githubHint}
          </CardDescription>
        </CardHeader>
        <CardContent className="text-sm text-muted-foreground">
          Quando existir backend, esta página deixa de ser placeholder.
        </CardContent>
      </Card>
    </div>
  )
}

export function XgitRepoSettingsGeneralPage() {
  const { canWrite, data, reload } = useProjectSettings()
  if (!data) return <Skeleton className="h-40 w-full" />
  return (
    <div>
      <PageHeader
        title="General"
        description="Nome, visibilidade, network, arquivos XDRIVER e runners do projeto."
      />
      {canWrite ? <RulesForm project={data} onSaved={reload} /> : <RulesRead project={data} />}
    </div>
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

export function XgitRepoSettingsBranchesPage() {
  const { org, slug, user, canWrite } = useProjectSettings()
  return (
    <div>
      <PageHeader
        title="Branches"
        description="Default branch, clone URL e padrões de branch protegida."
      />
      <GitCard org={org} slug={slug} username={user?.username ?? ''} canWrite={canWrite} />
    </div>
  )
}

export function XgitRepoSettingsActionsPage() {
  const { org, slug } = useProjectSettings()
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
    </div>
  )
}

export function XgitRepoSettingsSecretsPage() {
  const { org, slug, user, data } = useProjectSettings()
  if (!data) return <Skeleton className="h-40 w-full" />
  return (
    <div>
      <PageHeader
        title="Secrets and variables"
        description="Secrets mascarados e variáveis de Actions (equivalente a Settings → Secrets and variables → Actions no GitHub)."
      />
      <CodespacesEnvCard
        org={org}
        slug={slug}
        myRole={data.members?.find((m) => m.user_id === user?.id)?.role}
      />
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
  return (
    <ComingSoon
      title="Environments"
      description="Ambientes de deploy com secrets e regras de proteção."
      githubHint="Settings → Environments (staging/production + required reviewers)."
    />
  )
}
