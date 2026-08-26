import { type FormEvent, useCallback, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type ProjectRole } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Label } from '@/components/ui/label'
import { Checkbox } from '@/components/ui/checkbox'
import { MarkdownPreview } from '@/components/markdown-doc'
import { ReleasesTagsToggle } from '@/pages/xgit-releases-page'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

export function XgitReleaseNewPage() {
  const { org = '', slug = '' } = useParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const [tagName, setTagName] = useState('')
  const [target, setTarget] = useState('main')
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [draft, setDraft] = useState(false)
  const [prerelease, setPrerelease] = useState(false)
  const [tab, setTab] = useState<'write' | 'preview'>('write')
  const [busy, setBusy] = useState(false)

  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchBranches = useCallback(() => api.listProjectBranches(`${org}/${slug}`), [org, slug])
  const fetchTags = useCallback(() => api.listProjectTags(`${org}/${slug}`), [org, slug])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: branchData } = usePollingData(fetchBranches, 30_000)
  const { data: tagData } = usePollingData(fetchTags, 30_000)
  const branches = branchData?.items ?? []
  const tags = tagData?.items ?? []
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canWrite =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.developer)

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!canWrite) return
    setBusy(true)
    try {
      const rel = await api.createRelease(`${org}/${slug}`, {
        tag_name: tagName.trim(),
        target: target.trim() || undefined,
        name: title.trim() || undefined,
        body: body.trim() || undefined,
        draft,
        prerelease,
      })
      toast.success(draft ? 'Draft criado' : 'Release publicada')
      navigate(xgitPath(`${org}/${slug}/releases/${encodeURIComponent(rel.tag_name)}`))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar release')
    } finally {
      setBusy(false)
    }
  }

  if (!canWrite) {
    return (
      <p className="text-sm text-muted-foreground">
        Sem permissão para criar release.{' '}
        <Link to={xgitPath(`${org}/${slug}/releases`)} className="text-primary hover:underline">
          Voltar
        </Link>
      </p>
    )
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="font-display text-xl font-semibold">New release</h2>
          <ReleasesTagsToggle org={org} slug={slug} active="releases" />
        </div>
      </div>

      <div className="watch-complication grid gap-4 rounded-[18px] p-5 lg:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="release-tag">Choose a tag *</Label>
          <Input
            id="release-tag"
            className="field-glass font-mono"
            list="release-tag-options"
            value={tagName}
            onChange={(e) => setTagName(e.target.value)}
            placeholder="v1.0.0"
            required
          />
          <datalist id="release-tag-options">
            {tags.map((t) => (
              <option key={t.name} value={t.name} />
            ))}
          </datalist>
          <p className="text-xs text-muted-foreground">Cria a tag se ainda não existir (a partir do target).</p>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="release-target">Target</Label>
          <Input
            id="release-target"
            className="field-glass font-mono"
            list="release-branch-options"
            value={target}
            onChange={(e) => setTarget(e.target.value)}
            placeholder="main"
          />
          <datalist id="release-branch-options">
            {branches.map((b) => (
              <option key={b} value={b} />
            ))}
          </datalist>
        </div>
      </div>

      <div className="space-y-1.5">
        <Label htmlFor="release-title">Release title</Label>
        <Input
          id="release-title"
          className="field-glass"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder={tagName.trim() || 'Release title'}
        />
      </div>

      <div className="space-y-2">
        <Label>Describe this release</Label>
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <div className="flex gap-1 border-b border-border/60 px-2 py-1">
            <Button type="button" size="sm" variant={tab === 'write' ? 'default' : 'ghost'} onClick={() => setTab('write')}>
              Write
            </Button>
            <Button
              type="button"
              size="sm"
              variant={tab === 'preview' ? 'default' : 'ghost'}
              onClick={() => setTab('preview')}
            >
              Preview
            </Button>
          </div>
          {tab === 'write' ? (
            <Textarea
              className="min-h-48 rounded-none border-0"
              value={body}
              onChange={(e) => setBody(e.target.value)}
              placeholder="## What's Changed&#10;- …"
              rows={10}
            />
          ) : (
            <div className="min-h-48 p-4">
              <MarkdownPreview text={body} />
            </div>
          )}
        </div>
      </div>

      <div className="flex flex-wrap gap-4 text-sm">
        <label className="flex items-center gap-2">
          <Checkbox checked={draft} onCheckedChange={(v) => setDraft(v === true)} />
          Set as a draft release
        </label>
        <label className="flex items-center gap-2">
          <Checkbox checked={prerelease} onCheckedChange={(v) => setPrerelease(v === true)} />
          Set as a pre-release
        </label>
      </div>

      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="ghost" onClick={() => navigate(xgitPath(`${org}/${slug}/releases`))}>
          Cancel
        </Button>
        <Button type="submit" className="btn-glow" disabled={busy || !tagName.trim()}>
          {busy ? 'Saving…' : draft ? 'Save draft' : 'Publish release'}
        </Button>
      </div>
    </form>
  )
}
