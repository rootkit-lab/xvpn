import { useCallback } from 'react'
import { Link, useParams } from 'react-router-dom'
import { Download, FileArchive, StickyNote } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type ProjectRole } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { ReleasesTagsToggle } from '@/pages/xgit-releases-page'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

export function XgitTagsPage() {
  const { org = '', slug = '' } = useParams()
  const { user } = useAuth()
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchTags = useCallback(() => api.listProjectTags(`${org}/${slug}`), [org, slug])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data, loading, error } = usePollingData(fetchTags, 15_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canWrite =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.developer)

  async function download(ref: string, format: 'zip' | 'tar.gz') {
    try {
      await api.downloadProjectArchive(`${org}/${slug}`, ref, format)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no download')
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="font-display text-xl font-semibold">Tags</h2>
          <ReleasesTagsToggle org={org} slug={slug} active="tags" />
        </div>
        {canWrite ? (
          <Button asChild size="sm" className="btn-glow">
            <Link to={xgitPath(`${org}/${slug}/releases/new`)}>New release</Link>
          </Button>
        ) : null}
      </div>

      <div className="watch-complication overflow-hidden rounded-[18px]">
        {loading || !data ? (
          error ? (
            <p className="p-5 text-sm text-destructive">{error}</p>
          ) : (
            <p className="p-5 text-sm text-muted-foreground">Carregando…</p>
          )
        ) : (data.items ?? []).length === 0 ? (
          <p className="p-8 text-center text-sm text-muted-foreground">Nenhuma tag neste repositório.</p>
        ) : (
          <ul className="divide-y divide-border/60">
            {data.items.map((t) => (
              <li key={t.name} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
                <div>
                  <p className="font-mono text-sm font-medium">{t.name}</p>
                  <p className="text-xs text-muted-foreground">
                    {t.sha ? t.sha.slice(0, 7) : '—'}
                    {t.has_release ? (
                      <>
                        {' · '}
                        <Badge variant="secondary" className="align-middle">
                          release
                        </Badge>
                      </>
                    ) : null}
                  </p>
                </div>
                <div className="flex flex-wrap gap-2">
                  <Button type="button" size="sm" variant="outline" onClick={() => void download(t.name, 'zip')}>
                    <Download className="size-3.5" /> zip
                  </Button>
                  <Button type="button" size="sm" variant="outline" onClick={() => void download(t.name, 'tar.gz')}>
                    <FileArchive className="size-3.5" /> tar.gz
                  </Button>
                  {t.has_release ? (
                    <Button asChild size="sm" variant="ghost">
                      <Link to={xgitPath(`${org}/${slug}/releases/${encodeURIComponent(t.name)}`)}>
                        <StickyNote className="size-3.5" /> Notes
                      </Link>
                    </Button>
                  ) : canWrite ? (
                    <Button asChild size="sm" variant="ghost">
                      <Link to={xgitPath(`${org}/${slug}/releases/new`)}>Create release</Link>
                    </Button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
