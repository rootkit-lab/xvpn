import { type FormEvent, useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type ProjectRole } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import { Skeleton } from '@/components/ui/skeleton'
import { MarkdownPreview } from '@/components/markdown-doc'
import { autolinkForgeMarkdown } from '@/lib/forge-autolink'
import { cn } from '@/lib/utils'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

export function XgitComparePage() {
  const { org = '', slug = '' } = useParams()
  const [searchParams, setSearchParams] = useSearchParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [tab, setTab] = useState<'write' | 'preview'>('write')
  const [assignees, setAssignees] = useState<string[]>([])
  const [labels, setLabels] = useState<string[]>([])
  const [labelDraft, setLabelDraft] = useState('')
  const [draft, setDraft] = useState(false)
  const [busy, setBusy] = useState(false)

  const fetchBranches = useCallback(() => api.listProjectBranches(`${org}/${slug}`), [org, slug])
  const fetchRecent = useCallback(() => api.listRecentBranches(`${org}/${slug}`, 12), [org, slug])
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchLabels = useCallback(() => api.listIssueLabels(`${org}/${slug}`), [org, slug])
  const { data: branchData } = usePollingData(fetchBranches, 30_000)
  const { data: recentData } = usePollingData(fetchRecent, 60_000)
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: labelData } = usePollingData(fetchLabels, 30_000)

  const heads = branchData?.items ?? []
  const defaultBase = heads.includes('main') ? 'main' : heads[0] || 'main'
  const base = searchParams.get('base') || defaultBase
  const head =
    searchParams.get('head') ||
    heads.find((b) => b !== base) ||
    heads[0] ||
    ''

  useEffect(() => {
    if (!heads.length) return
    const next = new URLSearchParams(searchParams)
    let dirty = false
    if (!searchParams.get('base') && defaultBase) {
      next.set('base', defaultBase)
      dirty = true
    }
    if (!searchParams.get('head') && head) {
      next.set('head', head)
      dirty = true
    }
    if (dirty) setSearchParams(next, { replace: true })
  }, [heads, defaultBase, head, searchParams, setSearchParams])

  const same = Boolean(base && head && base === head)
  const fetchCompare = useCallback(
    () => api.compareBranches(`${org}/${slug}`, base, head),
    [org, slug, base, head],
  )
  const { data: cmp, loading: cmpLoading, error: cmpError } = usePollingData(
    fetchCompare,
    15_000,
    !same && Boolean(base && head),
  )

  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.developer)

  useEffect(() => {
    if (!cmp?.commits?.length || title.trim()) return
    setTitle(cmp.commits[0]?.subject ?? '')
  }, [cmp?.commits, title])

  const mergeableLabel = useMemo(() => {
    if (!cmp) return null
    if (cmp.mergeable === 'clean') return { text: 'Able to merge', className: 'text-safe' }
    if (cmp.mergeable === 'conflict') return { text: 'Can’t automatically merge', className: 'text-destructive' }
    return { text: 'Merge status unknown', className: 'text-muted-foreground' }
  }, [cmp])

  function setBranch(kind: 'base' | 'head', value: string) {
    const next = new URLSearchParams(searchParams)
    next.set(kind, value)
    setSearchParams(next)
  }

  function toggleAssignee(name: string) {
    setAssignees((cur) => (cur.includes(name) ? cur.filter((n) => n !== name) : [...cur, name]))
  }

  function addLabel(raw: string) {
    const s = raw.trim()
    if (!s || labels.includes(s)) return
    setLabels((cur) => [...cur, s])
    setLabelDraft('')
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!canCreate || same || !base || !head) return
    setBusy(true)
    try {
      const mr = await api.createMergeRequest(`${org}/${slug}`, {
        title: title.trim(),
        description: description.trim() || undefined,
        source_branch: head,
        target_branch: base,
        labels: labels.length ? labels : undefined,
        assignees: assignees.length ? assignees : undefined,
        draft: draft || undefined,
      })
      toast.success(draft ? `Draft PR #${mr.number} criado` : `PR #${mr.number} aberto`)
      navigate(xgitPath(`${org}/${slug}/pulls/${mr.number}`))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao abrir PR')
    } finally {
      setBusy(false)
    }
  }

  if (!canCreate) {
    return (
      <p className="text-sm text-muted-foreground">
        Sem permissão para abrir pull request.{' '}
        <Link to={xgitPath(`${org}/${slug}/pulls`)} className="text-primary hover:underline">
          Voltar
        </Link>
      </p>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-xl font-semibold">Compare changes</h2>
        <Link to={xgitPath(`${org}/${slug}/pulls`)} className="text-sm text-muted-foreground hover:underline">
          Cancel
        </Link>
      </div>

      <div className="watch-complication flex flex-wrap items-center gap-2 rounded-[18px] p-4">
        <Label className="sr-only" htmlFor="cmp-base">
          base
        </Label>
        <select
          id="cmp-base"
          className="field-glass h-9 rounded-md px-2 text-sm"
          value={base}
          onChange={(e) => setBranch('base', e.target.value)}
        >
          {heads.map((b) => (
            <option key={b} value={b}>
              base: {b}
            </option>
          ))}
        </select>
        <span className="text-muted-foreground">←</span>
        <Label className="sr-only" htmlFor="cmp-head">
          compare
        </Label>
        <select
          id="cmp-head"
          className="field-glass h-9 rounded-md px-2 text-sm"
          value={head}
          onChange={(e) => setBranch('head', e.target.value)}
        >
          {heads.map((b) => (
            <option key={b} value={b}>
              compare: {b}
            </option>
          ))}
        </select>
        {mergeableLabel && !same ? (
          <span className={cn('ml-auto text-sm', mergeableLabel.className)}>{mergeableLabel.text}</span>
        ) : null}
      </div>

      {same ? (
        <div className="watch-complication rounded-[18px] p-6 text-sm text-muted-foreground">
          <p className="font-medium text-foreground">Choose different branches to discuss and review changes.</p>
          <p className="mt-2">Example comparisons</p>
          <ul className="mt-3 divide-y divide-border/60">
            {(recentData?.items ?? [])
              .filter((b) => b.name !== base)
              .slice(0, 8)
              .map((b) => (
                <li key={b.name}>
                  <button
                    type="button"
                    className="flex w-full items-center justify-between gap-3 px-1 py-2 text-left hover:text-foreground"
                    onClick={() => setBranch('head', b.name)}
                  >
                    <span className="font-mono text-sm text-primary">{b.name}</span>
                    <span className="text-xs text-muted-foreground">{formatRelativeTime(b.date)}</span>
                  </button>
                </li>
              ))}
          </ul>
        </div>
      ) : (
        <>
          {cmpLoading || !cmp ? (
            cmpError ? (
              <p className="text-sm text-destructive">{cmpError}</p>
            ) : (
              <Skeleton className="h-32 w-full" />
            )
          ) : (
            <>
              <p className="text-sm text-muted-foreground">
                Showing {cmp.ahead} commit{cmp.ahead === 1 ? '' : 's'} and diff · {cmp.behind} behind
              </p>
              <div className="watch-complication overflow-hidden rounded-[18px]">
                <p className="border-b border-border/60 px-4 py-2 text-sm font-medium">Commits</p>
                {(cmp.commits ?? []).length === 0 ? (
                  <p className="p-4 text-sm text-muted-foreground">No commits between these branches.</p>
                ) : (
                  <ul className="divide-y divide-border/60">
                    {cmp.commits.map((c) => (
                      <li key={c.sha} className="flex flex-wrap items-start justify-between gap-3 px-4 py-3">
                        <div className="min-w-0">
                          <Link
                            to={xgitPath(`${org}/${slug}/commit/${c.sha}`)}
                            className="truncate text-sm font-medium text-primary hover:underline"
                          >
                            {c.subject}
                          </Link>
                          <p className="mt-0.5 text-xs text-muted-foreground">
                            {c.author} · {formatRelativeTime(c.date)}
                          </p>
                        </div>
                        <Link
                          to={xgitPath(`${org}/${slug}/commit/${c.sha}`)}
                          className="font-mono text-xs text-primary hover:underline"
                        >
                          {c.sha.slice(0, 7)}
                        </Link>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
              <pre className="watch-complication max-h-64 overflow-auto rounded-[18px] p-4 font-mono text-[11px] leading-relaxed">
                {cmp.diff || 'No diff.'}
              </pre>
            </>
          )}

          <form onSubmit={submit} className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_240px]">
            <div className="flex flex-col gap-4">
              <div className="space-y-1.5">
                <Label htmlFor="pr-title">Title</Label>
                <Input
                  id="pr-title"
                  className="field-glass"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  required
                  maxLength={120}
                />
              </div>
              <div className="space-y-2">
                <Label>Description</Label>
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
                      className="min-h-36 rounded-none border-0"
                      value={description}
                      onChange={(e) => setDescription(e.target.value)}
                      rows={8}
                      placeholder="Describe your changes…"
                    />
                  ) : (
                    <div className="min-h-36 p-4">
                      <MarkdownPreview text={autolinkForgeMarkdown(description || '_No description_', org, slug)} />
                    </div>
                  )}
                </div>
              </div>
              <label className="inline-flex items-center gap-2 text-sm">
                <Checkbox checked={draft} onCheckedChange={(v) => setDraft(v === true)} />
                Create as draft
              </label>
              <Button type="submit" disabled={busy || !title.trim() || !head || head === base}>
                {busy ? 'Creating…' : draft ? 'Create draft pull request' : 'Create pull request'}
              </Button>
            </div>
            <aside className="flex flex-col gap-5 text-sm">
              <div>
                <p className="hud-label mb-2 text-muted-foreground/70">Assignees</p>
                <ul className="flex flex-col gap-1">
                  {(project?.members ?? []).map((m) => (
                    <li key={m.user_id}>
                      <label className="inline-flex items-center gap-2">
                        <input
                          type="checkbox"
                          checked={assignees.includes(m.username)}
                          onChange={() => toggleAssignee(m.username)}
                        />
                        {m.username}
                      </label>
                    </li>
                  ))}
                </ul>
              </div>
              <div>
                <p className="hud-label mb-2 text-muted-foreground/70">Labels</p>
                {labels.length === 0 ? (
                  <p className="mb-2 text-muted-foreground">None yet</p>
                ) : (
                  <div className="mb-2 flex flex-wrap gap-1">
                    {labels.map((lb) => (
                      <Badge
                        key={lb}
                        variant="outline"
                        className="cursor-pointer"
                        onClick={() => setLabels((cur) => cur.filter((x) => x !== lb))}
                      >
                        {lb} ×
                      </Badge>
                    ))}
                  </div>
                )}
                <Input
                  className="field-glass h-8"
                  value={labelDraft}
                  onChange={(e) => setLabelDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault()
                      addLabel(labelDraft)
                    }
                  }}
                  placeholder="Add label"
                />
                {(labelData?.items ?? []).length > 0 ? (
                  <div className="mt-2 flex flex-wrap gap-1">
                    {labelData?.items.map((lb) => (
                      <button
                        key={lb.name}
                        type="button"
                        className="text-xs text-muted-foreground hover:text-foreground"
                        onClick={() => addLabel(lb.name)}
                      >
                        {lb.name}
                      </button>
                    ))}
                  </div>
                ) : null}
              </div>
            </aside>
          </form>
        </>
      )}
    </div>
  )
}
