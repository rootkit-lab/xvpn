import { useCallback, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitRepoPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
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
  return (
    <ComingSoon
      title="Webhooks"
      description="Notificações HTTP para eventos do repositório."
      githubHint="Settings → Webhooks (push, PR, release…)."
    />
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
