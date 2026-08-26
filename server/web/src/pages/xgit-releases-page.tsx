import { useCallback, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { Pencil, Plus, Tag, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type ProjectRelease, type ProjectRole } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Label } from '@/components/ui/label'
import { Checkbox } from '@/components/ui/checkbox'
import { MarkdownPreview } from '@/components/markdown-doc'
import { cn } from '@/lib/utils'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

export function ReleasesTagsToggle({
  org,
  slug,
  active,
}: {
  org: string
  slug: string
  active: 'releases' | 'tags'
}) {
  return (
    <div className="flex gap-1">
      <Button asChild size="sm" variant={active === 'releases' ? 'default' : 'ghost'}>
        <Link to={xgitPath(`${org}/${slug}/releases`)}>Releases</Link>
      </Button>
      <Button asChild size="sm" variant={active === 'tags' ? 'default' : 'ghost'}>
        <Link to={xgitPath(`${org}/${slug}/tags`)}>Tags</Link>
      </Button>
    </div>
  )
}

export function XgitReleasesPage() {
  const { org = '', slug = '', tag: tagParam } = useParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const selectedTag = tagParam ? decodeURIComponent(tagParam) : ''
  const [editing, setEditing] = useState(false)
  const [editName, setEditName] = useState('')
  const [editBody, setEditBody] = useState('')
  const [editDraft, setEditDraft] = useState(false)
  const [editPrerelease, setEditPrerelease] = useState(false)
  const [busy, setBusy] = useState(false)

  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchReleases = useCallback(() => api.listReleases(`${org}/${slug}`), [org, slug])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data, loading, error, reload } = usePollingData(fetchReleases, 15_000)
  const items = data?.items ?? []
  const selected = useMemo(
    () => items.find((r) => r.tag_name === selectedTag) ?? items[0] ?? null,
    [items, selectedTag],
  )
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canWrite =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.developer)

  function beginEdit(rel: ProjectRelease) {
    setEditName(rel.name)
    setEditBody(rel.body)
    setEditDraft(rel.draft)
    setEditPrerelease(rel.prerelease)
    setEditing(true)
  }

  async function saveEdit() {
    if (!selected) return
    setBusy(true)
    try {
      await api.updateRelease(`${org}/${slug}`, selected.tag_name, {
        name: editName.trim(),
        body: editBody,
        draft: editDraft,
        prerelease: editPrerelease,
      })
      toast.success('Release atualizada')
      setEditing(false)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao atualizar')
    } finally {
      setBusy(false)
    }
  }

  async function removeRelease(rel: ProjectRelease) {
    if (!confirm(`Apagar release ${rel.tag_name}? A tag git será preservada.`)) return
    setBusy(true)
    try {
      await api.deleteRelease(`${org}/${slug}`, rel.tag_name)
      toast.success('Release apagada (tag preservada)')
      setEditing(false)
      navigate(xgitPath(`${org}/${slug}/releases`))
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao apagar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="font-display text-xl font-semibold">Releases</h2>
          <ReleasesTagsToggle org={org} slug={slug} active="releases" />
        </div>
        {canWrite ? (
          <Button asChild size="sm" className="btn-glow">
            <Link to={xgitPath(`${org}/${slug}/releases/new`)}>
              <Plus className="size-3.5" /> Draft a new release
            </Link>
          </Button>
        ) : null}
      </div>

      {loading || !data ? (
        error ? (
          <p className="text-sm text-destructive">{error}</p>
        ) : (
          <p className="text-sm text-muted-foreground">Carregando…</p>
        )
      ) : items.length === 0 ? (
        <div className="watch-complication rounded-[18px] p-8 text-center text-sm text-muted-foreground">
          Nenhuma release ainda.
          {canWrite ? (
            <>
              {' '}
              <Link to={xgitPath(`${org}/${slug}/releases/new`)} className="text-primary hover:underline">
                Criar a primeira
              </Link>
            </>
          ) : null}
        </div>
      ) : (
        <div className="grid gap-4 lg:grid-cols-[240px_minmax(0,1fr)]">
          <aside className="watch-complication overflow-hidden rounded-[18px]">
            <ul className="divide-y divide-border/60">
              {items.map((rel) => {
                const active = selected?.tag_name === rel.tag_name
                return (
                  <li key={rel.id}>
                    <Link
                      to={xgitPath(`${org}/${slug}/releases/${encodeURIComponent(rel.tag_name)}`)}
                      className={cn('block px-3 py-2.5 text-sm hover:bg-muted/40', active && 'bg-muted/50')}
                      onClick={() => setEditing(false)}
                    >
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-medium">{rel.name || rel.tag_name}</span>
                        {rel.draft ? <Badge variant="outline">Draft</Badge> : null}
                        {rel.prerelease ? <Badge variant="secondary">Pre-release</Badge> : null}
                      </div>
                      <p className="mt-0.5 font-mono text-xs text-muted-foreground">{rel.tag_name}</p>
                    </Link>
                  </li>
                )
              })}
            </ul>
          </aside>

          {selected ? (
            <div className="watch-complication flex flex-col gap-4 rounded-[18px] p-5">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="font-display text-lg font-semibold">{selected.name || selected.tag_name}</h3>
                    {selected.draft ? <Badge variant="outline">Draft</Badge> : null}
                    {selected.prerelease ? <Badge variant="secondary">Pre-release</Badge> : null}
                  </div>
                  <p className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                    <Tag className="size-3.5" />
                    <span className="font-mono">{selected.tag_name}</span>
                    {selected.sha ? <span>· {selected.sha.slice(0, 7)}</span> : null}
                    {selected.author ? <span>· {selected.author}</span> : null}
                    <span>· {formatRelativeTime(selected.published_at || selected.created_at)}</span>
                  </p>
                </div>
                {canWrite || selected.can_write ? (
                  <div className="flex flex-wrap gap-2">
                    <Button type="button" size="sm" variant="outline" onClick={() => beginEdit(selected)}>
                      <Pencil className="size-3.5" /> Edit
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={busy}
                      onClick={() => void removeRelease(selected)}
                    >
                      <Trash2 className="size-3.5" /> Delete
                    </Button>
                  </div>
                ) : null}
              </div>

              {editing ? (
                <div className="flex flex-col gap-3 border-t border-border/60 pt-4">
                  <div className="space-y-1.5">
                    <Label htmlFor="edit-release-name">Title</Label>
                    <Input
                      id="edit-release-name"
                      className="field-glass"
                      value={editName}
                      onChange={(e) => setEditName(e.target.value)}
                    />
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="edit-release-body">Body</Label>
                    <Textarea
                      id="edit-release-body"
                      className="min-h-40"
                      value={editBody}
                      onChange={(e) => setEditBody(e.target.value)}
                    />
                  </div>
                  <div className="flex flex-wrap gap-4 text-sm">
                    <label className="flex items-center gap-2">
                      <Checkbox checked={editDraft} onCheckedChange={(v) => setEditDraft(v === true)} />
                      Draft
                    </label>
                    <label className="flex items-center gap-2">
                      <Checkbox checked={editPrerelease} onCheckedChange={(v) => setEditPrerelease(v === true)} />
                      Pre-release
                    </label>
                  </div>
                  <div className="flex gap-2">
                    <Button type="button" variant="ghost" onClick={() => setEditing(false)}>
                      Cancel
                    </Button>
                    <Button type="button" className="btn-glow" disabled={busy} onClick={() => void saveEdit()}>
                      Save
                    </Button>
                  </div>
                </div>
              ) : (
                <div className="border-t border-border/60 pt-4">
                  {selected.body.trim() ? (
                    <MarkdownPreview text={selected.body} />
                  ) : (
                    <p className="text-sm text-muted-foreground">Sem notas de release.</p>
                  )}
                </div>
              )}
            </div>
          ) : null}
        </div>
      )}
    </div>
  )
}
