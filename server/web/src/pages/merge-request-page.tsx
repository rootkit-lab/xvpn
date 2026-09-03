import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Terminal,
} from 'lucide-react'
import { openChat } from '@chat/messenger/open-chat'
import { api, ApiError, type CiJob, type GitCommit, type MergeRequestStatus, type MRReview, type MRReviewState, type ProjectMember } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { xgitPath, xgitReposPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { ForgeMarkdownComposer } from '@/components/forge-markdown-composer'
import { cn } from '@/lib/utils'
import { CiRunStatusIcon } from '@/pages/ci-job-page'
import { MarkdownPreview } from '@/components/markdown-doc'
import { ReviewReactionsBar } from '@/components/review-reactions-bar'
import { autolinkForgeMarkdown } from '@/lib/forge-autolink'

const STATUS_LABEL: Record<MergeRequestStatus, string> = {
  open: 'Open',
  merged: 'Merged',
  closed: 'Closed',
}

type Tab = 'conversation' | 'commits' | 'checks' | 'files'

export function MergeRequestPage() {
  const { org = '', slug = '', iid = '' } = useParams()
  const { user } = useAuth()
  const number = Number(iid)
  const [tab, setTab] = useState<Tab>('conversation')
  const [busy, setBusy] = useState(false)
  const [reviewBody, setReviewBody] = useState('')
  const [replyTo, setReplyTo] = useState<number | null>(null)
  const [replyBody, setReplyBody] = useState('')
  const [expandedResolved, setExpandedResolved] = useState<Set<number>>(() => new Set())
  const [selectedFile, setSelectedFile] = useState<string | null>(null)
  const [editing, setEditing] = useState(false)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [sideAssignees, setSideAssignees] = useState<string[]>([])
  const [sideReviewers, setSideReviewers] = useState<string[]>([])
  const [sideLabels, setSideLabels] = useState<string[]>([])
  const [labelDraft, setLabelDraft] = useState('')
  const [sideMilestone, setSideMilestone] = useState(0)
  const [metaDirty, setMetaDirty] = useState(false)
  const fetchMR = useCallback(() => api.getMergeRequest(`${org}/${slug}`, number), [org, slug, number])
  const fetchCommits = useCallback(() => api.listMRCommits(`${org}/${slug}`, number), [org, slug, number])
  const fetchDiff = useCallback(() => api.getMRDiff(`${org}/${slug}`, number), [org, slug, number])
  const fetchReviews = useCallback(() => api.listMRReviews(`${org}/${slug}`, number), [org, slug, number])
  const fetchJobs = useCallback(() => api.listCiJobs(`${org}/${slug}`, undefined, number), [org, slug, number])
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchLabels = useCallback(() => api.listIssueLabels(`${org}/${slug}`), [org, slug])
  const fetchMilestones = useCallback(() => api.listMilestones(`${org}/${slug}`, 'open'), [org, slug])
  const { data, loading, error, reload } = usePollingData(fetchMR, 15_000)
  const { data: commits } = usePollingData(fetchCommits, 20_000)
  const { data: diff } = usePollingData(fetchDiff, 20_000)
  const { data: reviews, reload: reloadReviews } = usePollingData(fetchReviews, 15_000)
  const { data: jobs } = usePollingData(fetchJobs, 8_000)
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: labelData } = usePollingData(fetchLabels, 30_000)
  const { data: msData } = usePollingData(fetchMilestones, 30_000)

  useEffect(() => {
    if (!data || metaDirty) return
    setSideAssignees(data.assignees ?? [])
    setSideReviewers(data.reviewers ?? [])
    setSideLabels(data.labels ?? [])
    setSideMilestone(data.milestone_number ?? 0)
  }, [data, metaDirty])

  const jobItems = jobs?.items ?? []
  const detailedChecks = useMemo(() => summarizeChecksDetailed(jobItems, org, slug), [jobItems, org, slug])
  const hasConflicts = data?.mergeable === 'conflict'
  const mergeBlocked = Boolean(data?.checks_block) || hasConflicts
  const diffStats = diff ? { additions: diff.additions, deletions: diff.deletions, files: diff.files?.length ?? 0 } : null
  const fileItems = diff?.files ?? []
  const activeFile = fileItems.find((f) => f.path === selectedFile) ?? fileItems[0]

  const agentReviews = useMemo(() => {
    const list: MRReview[] = []
    const seen = new Set<string>()
    for (const r of reviews?.items ?? []) {
      if (r.parent_id) continue
      if (r.agent_label && !seen.has(r.agent_label)) {
        seen.add(r.agent_label)
        list.push(r)
      }
    }
    return list
  }, [reviews?.items])

  const repliesByParent = useMemo(() => {
    const map = new Map<number, MRReview[]>()
    for (const r of reviews?.items ?? []) {
      if (!r.parent_id) continue
      const list = map.get(r.parent_id) ?? []
      list.push(r)
      map.set(r.parent_id, list)
    }
    for (const list of map.values()) {
      list.sort((a, b) => new Date(a.created_at).getTime() - new Date(b.created_at).getTime())
    }
    return map
  }, [reviews?.items])

  const allParticipants = useMemo(() => {
    const set = new Set<string>(data?.participants ?? [])
    if (data?.author) set.add(data.author)
    for (const r of reviews?.items ?? []) {
      if (r.agent_label) set.add(r.agent_label)
      else if (r.author) set.add(r.author)
    }
    return Array.from(set)
  }, [data?.participants, data?.author, reviews?.items])

  useEffect(() => {
    if (fileItems.length === 0) {
      setSelectedFile(null)
      return
    }
    if (!selectedFile || !fileItems.some((f) => f.path === selectedFile)) {
      setSelectedFile(fileItems[0].path)
    }
  }, [fileItems, selectedFile])

  const timeline = useMemo(() => {
    type Item =
      | { kind: 'commit'; at: string; commit: GitCommit }
      | { kind: 'review'; at: string; review: MRReview }
    const items: Item[] = []
    for (const c of commits?.items ?? []) items.push({ kind: 'commit', at: c.date, commit: c })
    for (const r of reviews?.items ?? []) {
      if (r.parent_id) continue
      items.push({ kind: 'review', at: r.created_at, review: r })
    }
    items.sort((a, b) => new Date(a.at).getTime() - new Date(b.at).getTime())
    return items
  }, [commits?.items, reviews?.items])

  if (!Number.isFinite(number) || number < 1) {
    return <p className="text-sm text-destructive">Pull request inválido.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  async function act(kind: 'merge' | 'close') {
    setBusy(true)
    try {
      if (kind === 'merge') await api.mergeMergeRequest(`${org}/${slug}`, number)
      else await api.closeMergeRequest(`${org}/${slug}`, number)
      toast.success(kind === 'merge' ? 'Pull request merged' : 'Pull request closed')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na ação')
    } finally {
      setBusy(false)
    }
  }

  async function toggleWatch() {
    if (!data) return
    const subscribed = Boolean(data.subscribed)
    setBusy(true)
    try {
      await api.watchMergeRequest(`${org}/${slug}`, number, !subscribed)
      toast.success(subscribed ? 'Unsubscribed' : 'Subscribed')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao atualizar subscription')
    } finally {
      setBusy(false)
    }
  }

  async function markReady() {
    setBusy(true)
    try {
      await api.patchMergeRequest(`${org}/${slug}`, number, { draft: false })
      toast.success('Pull request ready for review')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao publicar')
    } finally {
      setBusy(false)
    }
  }

  async function saveMeta() {
    setBusy(true)
    try {
      await api.patchMergeRequest(`${org}/${slug}`, number, { title: title.trim(), description: description.trim() })
      toast.success('Pull request updated')
      setEditing(false)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao editar')
    } finally {
      setBusy(false)
    }
  }

  async function saveSidebar() {
    setBusy(true)
    try {
      await api.patchMergeRequest(`${org}/${slug}`, number, {
        assignees: sideAssignees,
        reviewers: sideReviewers,
        labels: sideLabels,
        milestone_number: sideMilestone,
      })
      toast.success('Sidebar updated')
      setMetaDirty(false)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao salvar sidebar')
    } finally {
      setBusy(false)
    }
  }

  function toggleName(list: string[], name: string, set: (v: string[]) => void) {
    setMetaDirty(true)
    set(list.includes(name) ? list.filter((x) => x !== name) : [...list, name])
  }

  function addLabel(raw: string) {
    const s = raw.trim()
    if (!s || sideLabels.includes(s)) return
    setMetaDirty(true)
    setSideLabels((cur) => [...cur, s])
    setLabelDraft('')
  }

  async function review(state: MRReviewState) {
    setBusy(true)
    try {
      await api.createMRReview(`${org}/${slug}`, number, { state, body: reviewBody.trim() || undefined })
      toast.success('Review submitted')
      setReviewBody('')
      reloadReviews()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no review')
    } finally {
      setBusy(false)
    }
  }

  async function submitReply(parentId: number) {
    const body = replyBody.trim()
    if (!body) {
      toast.error('Escreva uma resposta')
      return
    }
    setBusy(true)
    try {
      await api.createMRReview(`${org}/${slug}`, number, {
        state: 'comment',
        body,
        parent_id: parentId,
      })
      toast.success('Reply submitted')
      setReplyBody('')
      setReplyTo(null)
      reloadReviews()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na resposta')
    } finally {
      setBusy(false)
    }
  }

  async function toggleResolve(review: MRReview) {
    setBusy(true)
    try {
      if (review.resolved) {
        await api.unresolveMRReview(`${org}/${slug}`, number, review.id)
        toast.success('Conversation reopened')
        setExpandedResolved((prev) => {
          const next = new Set(prev)
          next.delete(review.id)
          return next
        })
      } else {
        await api.resolveMRReview(`${org}/${slug}`, number, review.id)
        toast.success('Conversation resolved')
      }
      reloadReviews()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao actualizar')
    } finally {
      setBusy(false)
    }
  }

  function toggleExpandedResolved(id: number) {
    setExpandedResolved((prev) => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  async function toggleReaction(reviewId: number, emoji: string) {
    try {
      await api.toggleMRReviewReaction(`${org}/${slug}`, number, reviewId, emoji)
      reloadReviews()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na reação')
    }
  }

  const canEditSidebar = Boolean(data.can_edit && data.status === 'open')
  const members = project?.members ?? []

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_240px]">
      <div className="flex flex-col gap-5">
        <p className="text-sm text-muted-foreground">
          <Link to={xgitReposPath()} className="hover:underline">
            XGIT
          </Link>
          <span className="px-1.5">/</span>
          <Link to={xgitPath(`${org}/${slug}`)} className="hover:underline">
            {slug}
          </Link>
          <span className="px-1.5">/</span>
          <Link to={xgitPath(`${org}/${slug}/pulls`)} className="hover:underline">
            Pull requests
          </Link>
          <span className="px-1.5">/</span>
          <span className="text-foreground">#{data.number}</span>
        </p>

        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            {editing ? (
              <div className="flex flex-col gap-2">
                <Input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} />
                <ForgeMarkdownComposer
                  org={org}
                  slug={slug}
                  value={description}
                  onChange={setDescription}
                  rows={3}
                  minHeight="min-h-24"
                  members={members}
                />
                <div className="flex gap-2">
                  <Button type="button" size="sm" disabled={busy} onClick={() => void saveMeta()}>
                    Save
                  </Button>
                  <Button type="button" size="sm" variant="ghost" onClick={() => setEditing(false)}>
                    Cancel
                  </Button>
                </div>
              </div>
            ) : (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="font-display text-xl font-semibold">
                    {data.title} <span className="text-muted-foreground">#{data.number}</span>
                  </h2>
                  <StatusBadge status={data.status} />
                  {data.draft ? <Badge variant="outline">Draft</Badge> : null}
                </div>
                <p className="mt-1 text-sm text-muted-foreground">
                  <code className="font-mono text-xs">{data.source_branch}</code>
                  {' → '}
                  <code className="font-mono text-xs">{data.target_branch}</code>
                  {' · '}
                  {data.author}
                  {data.merged_by ? ` · merged by ${data.merged_by}` : null}
                  {diffStats && diffStats.files > 0 ? (
                    <>
                      {' · '}
                      <span className="text-safe">+{diffStats.additions}</span>
                      {' '}
                      <span className="text-destructive">−{diffStats.deletions}</span>
                    </>
                  ) : null}
                </p>
              </>
            )}
          </div>
          <div className="flex flex-wrap gap-2">
            {data.can_edit && data.status === 'open' && !editing ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => {
                  setTitle(data.title)
                  setDescription(data.description)
                  setEditing(true)
                }}
              >
                Edit
              </Button>
            ) : null}
            {data.status === 'open' ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={busy}
                onClick={() => void toggleWatch()}
              >
                {data.subscribed ? 'Unsubscribe' : 'Subscribe'}
              </Button>
            ) : null}
            {data.can_edit && data.status === 'open' && data.draft ? (
              <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void markReady()}>
                Ready for review
              </Button>
            ) : null}
            {data.status === 'open' ? (
              <>
                <Button type="button" disabled={busy || mergeBlocked} onClick={() => void act('merge')}>
                  {mergeBlocked ? 'Merge blocked' : busy ? '…' : 'Squash and merge'}
                </Button>
                {data.can_close ? (
                  <Button type="button" variant="outline" disabled={busy} onClick={() => void act('close')}>
                    Close pull request
                  </Button>
                ) : null}
              </>
            ) : null}
          </div>
        </div>

        {detailedChecks ? (
          <div className="watch-complication flex flex-wrap items-center gap-3 rounded-[18px] px-4 py-2.5 text-xs text-muted-foreground">
            <CiRunStatusIcon status={detailedChecks.worst} />
            <span className="font-medium text-foreground">{detailedChecks.label}</span>
            {detailedChecks.total > 0 ? <span>({detailedChecks.summaryText})</span> : null}
            {data.checks_block ? <span className="font-medium text-destructive">{data.checks_block}</span> : null}
          </div>
        ) : null}

        <nav className="flex flex-wrap gap-1 border-b border-border/60">
          {(
            [
              ['conversation', 'Conversation'],
              ['commits', `Commits${commits?.items?.length ? ` (${commits.items.length})` : ''}`],
              ['checks', `Checks${jobItems.length ? ` (${jobItems.length})` : ''}`],
              [
                'files',
                diffStats && diffStats.files > 0
                  ? `Files changed (${diffStats.files})`
                  : 'Files changed',
              ],
            ] as const
          ).map(([id, label]) => (
            <button
              key={id}
              type="button"
              className={cn(
                'border-b-2 px-3 py-2 text-sm',
                tab === id ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground',
              )}
              onClick={() => setTab(id)}
            >
              {label}
            </button>
          ))}
        </nav>

        {tab === 'conversation' ? (
          <div className="flex flex-col gap-4">
            {data.description ? (
              <div className="watch-complication rounded-[18px] p-5">
                <MarkdownPreview text={autolinkForgeMarkdown(data.description, org, slug)} />
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">No description provided.</p>
            )}
            {timeline.length > 0 ? (
              <ul className="flex flex-col gap-2">
                {timeline.map((item) =>
                  item.kind === 'commit' ? (
                    <li key={`c-${item.commit.sha}`} className="watch-complication rounded-[18px] px-4 py-3 text-sm">
                      <p className="text-xs text-muted-foreground">
                        {item.commit.author} committed {formatRelativeTime(item.at)}
                      </p>
                      <div className="mt-1 flex flex-wrap items-center gap-2">
                        <Link
                          to={xgitPath(`${org}/${slug}/commit/${item.commit.sha}`)}
                          className="font-medium text-primary hover:underline"
                        >
                          {item.commit.subject}
                        </Link>
                        <Link
                          to={xgitPath(`${org}/${slug}/commit/${item.commit.sha}`)}
                          className="font-mono text-xs text-muted-foreground hover:text-primary"
                        >
                          {item.commit.sha.slice(0, 7)}
                        </Link>
                      </div>
                    </li>
                  ) : item.review.resolved && !expandedResolved.has(item.review.id) ? (
                    <li key={`r-${item.review.id}`} className="watch-complication rounded-[18px] overflow-hidden text-sm">
                      <button
                        type="button"
                        className="flex w-full items-center justify-between gap-3 px-4 py-2.5 text-left hover:bg-muted/30 transition-colors"
                        onClick={() => toggleExpandedResolved(item.review.id)}
                      >
                        <div className="flex min-w-0 items-center gap-2">
                          <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
                          <span className="truncate font-mono text-xs text-muted-foreground">
                            {reviewThreadLabel(item.review)}
                          </span>
                          <Badge variant="outline" className="text-[10px] shrink-0">
                            Resolved
                          </Badge>
                          {(repliesByParent.get(item.review.id) ?? []).length > 0 ? (
                            <span className="text-[11px] text-muted-foreground shrink-0">
                              · {(repliesByParent.get(item.review.id) ?? []).length}{' '}
                              {(repliesByParent.get(item.review.id) ?? []).length === 1 ? 'reply' : 'replies'}
                            </span>
                          ) : null}
                        </div>
                        <span className="text-xs text-primary shrink-0">Show resolved</span>
                      </button>
                    </li>
                  ) : (
                    <li key={`r-${item.review.id}`} className="watch-complication rounded-[18px] px-4 py-3 text-sm">
                      {item.review.resolved ? (
                        <button
                          type="button"
                          className="mb-3 flex w-full items-center justify-between gap-3 rounded-lg border border-border/40 bg-muted/20 px-3 py-2 text-left hover:bg-muted/30"
                          onClick={() => toggleExpandedResolved(item.review.id)}
                        >
                          <div className="flex min-w-0 items-center gap-2">
                            <ChevronDown className="size-4 shrink-0 text-muted-foreground" />
                            <span className="truncate font-mono text-xs text-muted-foreground">
                              {reviewThreadLabel(item.review)}
                            </span>
                            <Badge variant="outline" className="text-[10px] shrink-0">
                              Resolved
                            </Badge>
                          </div>
                          <span className="text-xs text-primary shrink-0">Hide resolved</span>
                        </button>
                      ) : null}
                      <p className="font-medium">
                        {item.review.agent_label ? (
                          <>
                            <span className="text-primary">{item.review.agent_label}</span>
                            <span className="font-normal text-muted-foreground"> via {item.review.author}</span>
                          </>
                        ) : (
                          item.review.author
                        )}{' '}
                        <span className="font-normal text-muted-foreground">
                          {item.review.state === 'approve'
                            ? 'approved'
                            : item.review.state === 'request_changes'
                              ? 'requested changes'
                              : 'commented'}
                          {' · '}
                          {formatRelativeTime(item.review.created_at)}
                        </span>
                      </p>
                      {item.review.body ? (
                        <div className="mt-2">
                          <MarkdownPreview
                            text={item.review.body}
                            resolve={{ projectSlug: `${org}/${slug}`, ref: data.source_branch || 'HEAD' }}
                            applyRef={data.status === 'open' ? data.source_branch : undefined}
                          />
                        </div>
                      ) : null}
                      {(repliesByParent.get(item.review.id) ?? []).length > 0 ? (
                        <ul className="mt-3 space-y-2 border-l-2 border-border/60 pl-3">
                          {(repliesByParent.get(item.review.id) ?? []).map((reply) => (
                            <li key={reply.id} className="rounded-lg bg-muted/20 px-3 py-2">
                              <p className="text-xs font-medium">
                                {reply.agent_label ? (
                                  <>
                                    <span className="text-primary">{reply.agent_label}</span>
                                    <span className="font-normal text-muted-foreground"> via {reply.author}</span>
                                  </>
                                ) : (
                                  reply.author
                                )}{' '}
                                <span className="font-normal text-muted-foreground">
                                  replied · {formatRelativeTime(reply.created_at)}
                                </span>
                              </p>
                              {reply.body ? (
                                <div className="mt-1.5">
                                  <MarkdownPreview
                                    text={reply.body}
                                    resolve={{ projectSlug: `${org}/${slug}`, ref: data.source_branch || 'HEAD' }}
                                    applyRef={data.status === 'open' ? data.source_branch : undefined}
                                  />
                                </div>
                              ) : null}
                            </li>
                          ))}
                        </ul>
                      ) : null}
                      {item.review.resolved && item.review.resolved_by ? (
                        <p className="mt-3 text-xs text-muted-foreground">
                          Conversation marked as resolved by{' '}
                          <span className="font-medium text-foreground">{item.review.resolved_by}</span>
                          {item.review.resolved_at
                            ? ` · ${formatRelativeTime(item.review.resolved_at)}`
                            : null}
                        </p>
                      ) : null}
                      <div className="mt-3">
                        <ReviewReactionsBar
                          reactions={item.review.reactions}
                          disabled={busy || data.status !== 'open'}
                          onToggle={(emoji) => void toggleReaction(item.review.id, emoji)}
                        />
                      </div>
                      {data.status === 'open' ? (
                        <div className="mt-3 flex flex-wrap items-center gap-3">
                          {replyTo === item.review.id ? (
                            <div className="flex w-full flex-col gap-2 rounded-lg border border-border/50 bg-muted/10 p-3">
                              <ForgeMarkdownComposer
                                org={org}
                                slug={slug}
                                value={replyBody}
                                onChange={setReplyBody}
                                placeholder="Write a reply…"
                                rows={2}
                                minHeight="min-h-16"
                                members={members}
                              />
                              <div className="flex flex-wrap gap-2">
                                <Button
                                  type="button"
                                  size="sm"
                                  disabled={busy}
                                  onClick={() => void submitReply(item.review.id)}
                                >
                                  Reply
                                </Button>
                                <Button
                                  type="button"
                                  size="sm"
                                  variant="ghost"
                                  disabled={busy}
                                  onClick={() => {
                                    setReplyTo(null)
                                    setReplyBody('')
                                  }}
                                >
                                  Cancel
                                </Button>
                              </div>
                            </div>
                          ) : (
                            <button
                              type="button"
                              className="text-xs text-primary hover:underline"
                              onClick={() => {
                                setReplyTo(item.review.id)
                                setReplyBody('')
                              }}
                            >
                              Reply
                            </button>
                          )}
                          <button
                            type="button"
                            className="text-xs text-muted-foreground hover:text-foreground hover:underline"
                            disabled={busy}
                            onClick={() => void toggleResolve(item.review)}
                          >
                            {item.review.resolved ? 'Unresolve conversation' : 'Resolve conversation'}
                          </button>
                        </div>
                      ) : null}
                    </li>
                  ),
                )}
              </ul>
            ) : null}
            {data.status === 'open' ? (
              <MergeBox
                mergeable={data.mergeable}
                draft={Boolean(data.draft)}
                checksBlock={data.checks_block}
                detailedChecks={detailedChecks}
                sourceBranch={data.source_branch}
                targetBranch={data.target_branch}
                canMerge={Boolean(data.can_merge)}
                mergeBlocked={mergeBlocked}
                busy={busy}
                onMerge={() => void act('merge')}
              />
            ) : null}
            {data.status === 'open' ? (
              <div className="watch-complication flex flex-col gap-3 rounded-[18px] p-4">
                <ForgeMarkdownComposer
                  org={org}
                  slug={slug}
                  value={reviewBody}
                  onChange={setReviewBody}
                  placeholder="Leave a comment"
                  rows={3}
                  minHeight="min-h-24"
                  members={members}
                />
                <div className="flex flex-wrap gap-2">
                  <Button type="button" disabled={busy} onClick={() => void review('comment')}>
                    Comment
                  </Button>
                  <Button type="button" variant="outline" disabled={busy} onClick={() => void review('approve')}>
                    Approve
                  </Button>
                  <Button type="button" variant="outline" disabled={busy} onClick={() => void review('request_changes')}>
                    Request changes
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => openChat({ dmId: data.thread_id, title: `#${data.number} ${data.title}` })}
                  >
                    Open in XCHAT
                  </Button>
                </div>
              </div>
            ) : (
              <Button
                type="button"
                onClick={() => openChat({ dmId: data.thread_id, title: `#${data.number} ${data.title}` })}
              >
                Open in XCHAT
              </Button>
            )}
          </div>
        ) : null}

        {tab === 'commits' ? (
          <div className="watch-complication overflow-hidden rounded-[18px]">
            {(commits?.items ?? []).length === 0 ? (
              <p className="p-5 text-sm text-muted-foreground">No commits in this pull request.</p>
            ) : (
              <ul className="divide-y divide-border/60">
                {commits?.items.map((c) => (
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
        ) : null}

        {tab === 'checks' ? (
          <div className="watch-complication overflow-hidden rounded-[18px]">
            {jobItems.length === 0 ? (
              <p className="p-5 text-sm text-muted-foreground">No checks have run for this pull request yet.</p>
            ) : (
              <ul className="divide-y divide-border/60">
                {jobItems.flatMap((run) => {
                  const ghaJobs = run.graph?.jobs?.length ? run.graph.jobs : run.jobs?.length ? run.jobs : []
                  const childJobs = ghaJobs.filter((j) => j.name !== run.workflow)
                  if (childJobs.length === 0) {
                    return [
                      <li key={run.number} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
                        <div className="flex min-w-0 items-center gap-2">
                          <CiRunStatusIcon status={run.status} />
                          <span className="font-medium">{run.workflow || 'ci'}</span>
                          <span className="text-muted-foreground">#{run.number}</span>
                        </div>
                        <Link to={xgitPath(`${org}/${slug}/actions/${run.number}`)} className="text-primary hover:underline">
                          Details
                        </Link>
                      </li>,
                    ]
                  }
                  return [
                    <li key={`run-${run.number}`} className="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5 text-sm bg-muted/20">
                      <div className="flex min-w-0 items-center gap-2">
                        <CiRunStatusIcon status={run.status} />
                        <span className="font-medium">{run.workflow || 'ci'}</span>
                        <span className="text-muted-foreground">#{run.number}</span>
                      </div>
                      <Link to={xgitPath(`${org}/${slug}/actions/${run.number}`)} className="text-primary hover:underline">
                        Run
                      </Link>
                    </li>,
                    ...childJobs.map((job) => (
                      <li
                        key={`${run.number}-${job.id || job.name}`}
                        className="flex flex-wrap items-center justify-between gap-3 py-2 pl-10 pr-4 text-sm"
                      >
                        <div className="flex min-w-0 items-center gap-2">
                          <CiRunStatusIcon status={job.status} />
                          <span className="font-medium">{job.id || job.name}</span>
                          {job.status === 'skipped' ? (
                            <span className="text-xs text-muted-foreground">skipped</span>
                          ) : null}
                        </div>
                        <Link
                          to={xgitPath(`${org}/${slug}/actions/${run.number}?job=${encodeURIComponent(job.id || job.name)}`)}
                          className="text-primary hover:underline"
                        >
                          Log
                        </Link>
                      </li>
                    )),
                  ]
                })}
              </ul>
            )}
          </div>
        ) : null}

        {tab === 'files' ? (
          <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              {diffStats && diffStats.files > 0 ? (
                <p className="text-sm text-muted-foreground">
                  {diffStats.files} file{diffStats.files === 1 ? '' : 's'} changed
                  {' · '}
                  <span className="text-safe">+{diffStats.additions}</span>
                  {' '}
                  <span className="text-destructive">−{diffStats.deletions}</span>
                </p>
              ) : null}
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => openChat({ dmId: data.thread_id, title: `#${data.number} files` })}
              >
                Comment in XCHAT
              </Button>
            </div>
            {fileItems.length === 0 ? (
              <pre className="watch-complication max-h-[32rem] overflow-auto rounded-[18px] p-4 font-mono text-[11px] leading-relaxed">
                {diff?.diff || 'No diff.'}
              </pre>
            ) : (
              <div className="grid gap-3 lg:grid-cols-[minmax(0,280px)_1fr]">
                <ul className="watch-complication max-h-[32rem] overflow-auto rounded-[18px] divide-y divide-border/60">
                  {fileItems.map((f) => (
                    <li key={f.path}>
                      <button
                        type="button"
                        className={cn(
                          'flex w-full flex-col gap-0.5 px-3 py-2 text-left text-sm hover:bg-muted/30',
                          activeFile?.path === f.path && 'bg-muted/40',
                        )}
                        onClick={() => setSelectedFile(f.path)}
                      >
                        <span className="truncate font-mono text-xs">{f.path}</span>
                        <span className="text-xs text-muted-foreground">
                          <FileStatusLabel status={f.status} />
                          {' · '}
                          <span className="text-safe">+{f.additions}</span>
                          {' '}
                          <span className="text-destructive">−{f.deletions}</span>
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
                <pre className="watch-complication max-h-[32rem] overflow-auto rounded-[18px] p-4 font-mono text-[11px] leading-relaxed">
                  {activeFile?.patch || 'Select a file.'}
                </pre>
              </div>
            )}
          </div>
        ) : null}
      </div>

      <aside className="flex flex-col gap-4 text-sm">
        <SidebarSection title="Changes">
          {diffStats && diffStats.files > 0 ? (
            <p>
              {diffStats.files} file{diffStats.files === 1 ? '' : 's'}
              {' · '}
              <span className="text-safe">+{diffStats.additions}</span>
              {' '}
              <span className="text-destructive">−{diffStats.deletions}</span>
            </p>
          ) : (
            <p className="text-muted-foreground">Loading…</p>
          )}
        </SidebarSection>
        <SidebarSection title="Development">
          {data.linked_issues?.length ? (
            <ul className="space-y-1">
              {data.linked_issues.map((issue) => (
                <li key={issue.number}>
                  <Link to={xgitPath(`${org}/${slug}/issues/${issue.number}`)} className="text-primary hover:underline">
                    #{issue.number} {issue.title}
                  </Link>
                  <span className="text-muted-foreground"> · {issue.status}</span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">None yet — use closes #n in the description</p>
          )}
        </SidebarSection>
        <SidebarSection title="Reviewers">
          {agentReviews.length > 0 ? (
            <ul className="mb-2 space-y-1.5">
              {agentReviews.map((ar) => (
                <li key={ar.agent_label} className="flex items-center justify-between text-xs">
                  <div className="flex items-center gap-1.5 truncate">
                    <span className="rounded bg-primary/20 px-1.5 py-0.5 text-[10px] font-medium text-primary shrink-0">
                      bot
                    </span>
                    <span className="font-medium truncate">{ar.agent_label}</span>
                  </div>
                  <Badge
                    variant={ar.state === 'approve' ? 'outline' : 'secondary'}
                    className={cn(
                      'text-[10px] shrink-0',
                      ar.state === 'approve' && 'border-safe/50 text-safe',
                      ar.state === 'request_changes' && 'border-destructive/50 text-destructive',
                    )}
                  >
                    {ar.state === 'approve' ? 'approved' : ar.state === 'request_changes' ? 'changes' : 'reviewed'}
                  </Badge>
                </li>
              ))}
            </ul>
          ) : null}
          {canEditSidebar ? (
            <MemberChecklist
              members={members}
              selected={sideReviewers}
              onToggle={(name) => toggleName(sideReviewers, name, setSideReviewers)}
              empty={agentReviews.length > 0 ? '' : 'No reviewers'}
            />
          ) : data.reviewers?.length ? (
            <ul className="space-y-1">
              {data.reviewers.map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
          ) : (
            agentReviews.length === 0 ? <p className="text-muted-foreground">No reviewers</p> : null
          )}
        </SidebarSection>
        <SidebarSection title="Assignees">
          {canEditSidebar ? (
            <>
              <MemberChecklist
                members={members}
                selected={sideAssignees}
                onToggle={(name) => toggleName(sideAssignees, name, setSideAssignees)}
                empty="No one assigned"
              />
              {user?.username && !sideAssignees.includes(user.username) ? (
                <button
                  type="button"
                  className="mt-1 text-xs text-primary hover:underline"
                  onClick={() => toggleName(sideAssignees, user.username, setSideAssignees)}
                >
                  Assign yourself
                </button>
              ) : null}
            </>
          ) : data.assignees?.length ? (
            <ul className="space-y-1">
              {data.assignees.map((a) => (
                <li key={a}>{a}</li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">No one assigned</p>
          )}
        </SidebarSection>
        <SidebarSection title="Labels">
          {canEditSidebar ? (
            <>
              {sideLabels.length === 0 ? (
                <p className="mb-2 text-muted-foreground">None yet</p>
              ) : (
                <div className="mb-2 flex flex-wrap gap-1">
                  {sideLabels.map((lb) => (
                    <Badge
                      key={lb}
                      variant="outline"
                      className="cursor-pointer"
                      onClick={() => {
                        setMetaDirty(true)
                        setSideLabels((cur) => cur.filter((x) => x !== lb))
                      }}
                    >
                      {lb} ×
                    </Badge>
                  ))}
                </div>
              )}
              <Input
                className="h-8"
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
            </>
          ) : data.labels?.length ? (
            <div className="flex flex-wrap gap-1">
              {data.labels.map((lb) => (
                <Badge key={lb} variant="outline">
                  {lb}
                </Badge>
              ))}
            </div>
          ) : (
            <p className="text-muted-foreground">None yet</p>
          )}
        </SidebarSection>
        <SidebarSection title="Projects">
          {data.projects?.length ? (
            <ul className="space-y-1">
              {data.projects.map((p) => (
                <li key={p.number}>
                  <Link to={xgitPath(`${org}/${slug}/projects/${p.number}`)} className="text-primary hover:underline">
                    {p.title}
                  </Link>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">None yet</p>
          )}
        </SidebarSection>
        <SidebarSection title="Milestone">
          {canEditSidebar ? (
            <select
              className="field-glass h-9 w-full rounded-md px-2 text-sm"
              value={sideMilestone}
              onChange={(e) => {
                setMetaDirty(true)
                setSideMilestone(Number(e.target.value))
              }}
            >
              <option value={0}>No milestone</option>
              {(msData?.items ?? []).map((m) => (
                <option key={m.number} value={m.number}>
                  {m.title}
                </option>
              ))}
            </select>
          ) : data.milestone_title ? (
            <p>{data.milestone_title}</p>
          ) : (
            <p className="text-muted-foreground">No milestone</p>
          )}
        </SidebarSection>
        <SidebarSection title="Participants">
          {allParticipants.length ? (
            <ul className="space-y-1">
              {allParticipants.map((p) => {
                const isAgent = p.startsWith('Cursor ') || p.includes(' (')
                return (
                  <li key={p} className="flex items-center gap-1.5">
                    {isAgent ? (
                      <span className="rounded bg-primary/20 px-1.5 py-0.5 text-[10px] font-medium text-primary shrink-0">
                        bot
                      </span>
                    ) : null}
                    <span>{p}</span>
                  </li>
                )
              })}
            </ul>
          ) : (
            <p className="text-muted-foreground">{data.author}</p>
          )}
        </SidebarSection>
        {canEditSidebar && metaDirty ? (
          <Button type="button" size="sm" disabled={busy} onClick={() => void saveSidebar()}>
            {busy ? 'Saving…' : 'Update sidebar'}
          </Button>
        ) : null}
      </aside>
    </div>
  )
}

type DetailedCheck = {
  id: string
  name: string
  status: CiJob['status']
  runNumber: number
  logUrl: string
}

type DetailedChecksSummary = {
  worst: CiJob['status']
  label: string
  summaryText: string
  inProgress: DetailedCheck[]
  queued: DetailedCheck[]
  failed: DetailedCheck[]
  skipped: DetailedCheck[]
  successful: DetailedCheck[]
  total: number
}

function summarizeChecksDetailed(jobs: CiJob[], org: string, slug: string): DetailedChecksSummary | null {
  if (jobs.length === 0) return null

  const inProgress: DetailedCheck[] = []
  const queued: DetailedCheck[] = []
  const failed: DetailedCheck[] = []
  const skipped: DetailedCheck[] = []
  const successful: DetailedCheck[] = []

  for (const run of jobs) {
    const ghaJobs = run.graph?.jobs?.length ? run.graph.jobs : run.jobs?.length ? run.jobs : []
    const childJobs = ghaJobs.filter((j) => j.name !== run.workflow)
    if (childJobs.length === 0) {
      const item: DetailedCheck = {
        id: `run-${run.number}`,
        name: run.workflow || 'ci',
        status: run.status,
        runNumber: run.number,
        logUrl: xgitPath(`${org}/${slug}/actions/${run.number}`),
      }
      if (run.status === 'failed') failed.push(item)
      else if (run.status === 'running') inProgress.push(item)
      else if (run.status === 'pending') queued.push(item)
      else if (run.status === 'skipped') skipped.push(item)
      else successful.push(item)
    } else {
      for (const j of childJobs) {
        const item: DetailedCheck = {
          id: `${run.number}-${j.id || j.name}`,
          name: `${run.workflow || 'ci'} / ${j.name || j.id}`,
          status: j.status as CiJob['status'],
          runNumber: run.number,
          logUrl: xgitPath(`${org}/${slug}/actions/${run.number}?job=${encodeURIComponent(j.id || j.name)}`),
        }
        if (j.status === 'failed') failed.push(item)
        else if (j.status === 'running') inProgress.push(item)
        else if (j.status === 'pending') queued.push(item)
        else if (j.status === 'skipped') skipped.push(item)
        else successful.push(item)
      }
    }
  }

  const total = inProgress.length + queued.length + failed.length + skipped.length + successful.length
  const worst: CiJob['status'] =
    failed.length > 0 ? 'failed' : inProgress.length > 0 ? 'running' : queued.length > 0 ? 'pending' : 'success'

  let label = 'All checks have passed'
  if (failed.length > 0) {
    label = `${failed.length} check${failed.length > 1 ? 's' : ''} failed`
  } else if (inProgress.length > 0 || queued.length > 0) {
    label = "Some checks haven't completed yet"
  }

  const parts: string[] = []
  if (inProgress.length > 0) parts.push(`${inProgress.length} in progress`)
  if (queued.length > 0) parts.push(`${queued.length} queued`)
  if (failed.length > 0) parts.push(`${failed.length} failed`)
  if (skipped.length > 0) parts.push(`${skipped.length} skipped`)
  if (successful.length > 0) parts.push(`${successful.length} successful`)
  const summaryText = parts.length > 0 ? parts.join(', ') + ' checks' : 'No checks'

  return {
    worst,
    label,
    summaryText,
    inProgress,
    queued,
    failed,
    skipped,
    successful,
    total,
  }
}

function MergeBox({
  mergeable,
  draft,
  checksBlock,
  detailedChecks,
  sourceBranch,
  targetBranch,
  canMerge,
  mergeBlocked,
  busy,
  onMerge,
}: {
  mergeable?: string
  draft?: boolean
  checksBlock?: string
  detailedChecks: DetailedChecksSummary | null
  sourceBranch: string
  targetBranch: string
  canMerge: boolean
  mergeBlocked: boolean
  busy: boolean
  onMerge: () => void
}) {
  const [showChecks, setShowChecks] = useState(false)
  const [showCliInstructions, setShowCliInstructions] = useState(false)

  const conflict = mergeable === 'conflict'
  const clean = mergeable === 'clean'

  return (
    <div className="watch-complication my-4 flex flex-col overflow-hidden rounded-[18px] border border-border/70 bg-card/60">
      {/* 1. Checks Accordion (if checks exist, matching img 7 & 8) */}
      {detailedChecks && detailedChecks.total > 0 ? (
        <div className="border-b border-border/60">
          <button
            type="button"
            className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left hover:bg-muted/30 transition-colors"
            onClick={() => setShowChecks((v) => !v)}
          >
            <div className="flex items-center gap-2.5 min-w-0">
              <CiRunStatusIcon status={detailedChecks.worst} />
              <div className="min-w-0">
                <p className="font-medium text-sm leading-tight text-foreground">
                  {detailedChecks.label}
                </p>
                <p className="text-xs text-muted-foreground mt-0.5">
                  {detailedChecks.summaryText}
                </p>
              </div>
            </div>
            <div className="flex items-center gap-1.5 text-xs text-muted-foreground shrink-0">
              <span>{showChecks ? 'Hide details' : 'Show details'}</span>
              {showChecks ? <ChevronUp className="size-4" /> : <ChevronDown className="size-4" />}
            </div>
          </button>

          {showChecks ? (
            <div className="divide-y divide-border/40 border-t border-border/40 bg-muted/10 text-xs">
              {detailedChecks.inProgress.length > 0 ? (
                <div>
                  <div className="bg-muted/30 px-4 py-1.5 font-medium text-muted-foreground text-[11px] uppercase tracking-wide">
                    {detailedChecks.inProgress.length} in progress checks
                  </div>
                  <ul className="divide-y divide-border/30">
                    {detailedChecks.inProgress.map((c) => (
                      <li key={c.id} className="flex items-center justify-between gap-2 px-4 py-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <CiRunStatusIcon status={c.status} />
                          <span className="font-medium text-foreground truncate">{c.name}</span>
                          <span className="text-muted-foreground text-[11px]">Started now</span>
                        </div>
                        <Link to={c.logUrl} className="text-primary hover:underline shrink-0">
                          Log
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              {detailedChecks.queued.length > 0 ? (
                <div>
                  <div className="bg-muted/30 px-4 py-1.5 font-medium text-muted-foreground text-[11px] uppercase tracking-wide">
                    {detailedChecks.queued.length} queued checks
                  </div>
                  <ul className="divide-y divide-border/30">
                    {detailedChecks.queued.map((c) => (
                      <li key={c.id} className="flex items-center justify-between gap-2 px-4 py-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <CiRunStatusIcon status={c.status} />
                          <span className="font-medium text-foreground truncate">{c.name}</span>
                          <span className="text-muted-foreground text-[11px]">Waiting to run…</span>
                        </div>
                        <Link to={c.logUrl} className="text-primary hover:underline shrink-0">
                          Details
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              {detailedChecks.failed.length > 0 ? (
                <div>
                  <div className="bg-destructive/10 px-4 py-1.5 font-medium text-destructive text-[11px] uppercase tracking-wide">
                    {detailedChecks.failed.length} failed checks
                  </div>
                  <ul className="divide-y divide-border/30">
                    {detailedChecks.failed.map((c) => (
                      <li key={c.id} className="flex items-center justify-between gap-2 px-4 py-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <CiRunStatusIcon status={c.status} />
                          <span className="font-medium text-foreground truncate">{c.name}</span>
                          <span className="text-destructive text-[11px]">Failed</span>
                        </div>
                        <Link to={c.logUrl} className="text-primary hover:underline shrink-0">
                          Log
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              {detailedChecks.successful.length > 0 ? (
                <div>
                  <div className="bg-muted/30 px-4 py-1.5 font-medium text-muted-foreground text-[11px] uppercase tracking-wide">
                    {detailedChecks.successful.length} successful checks
                  </div>
                  <ul className="divide-y divide-border/30">
                    {detailedChecks.successful.map((c) => (
                      <li key={c.id} className="flex items-center justify-between gap-2 px-4 py-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <CiRunStatusIcon status={c.status} />
                          <span className="font-medium text-foreground truncate">{c.name}</span>
                          <span className="text-safe text-[11px]">Passed</span>
                        </div>
                        <Link to={c.logUrl} className="text-primary hover:underline shrink-0">
                          Details
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}

              {detailedChecks.skipped.length > 0 ? (
                <div>
                  <div className="bg-muted/30 px-4 py-1.5 font-medium text-muted-foreground text-[11px] uppercase tracking-wide">
                    {detailedChecks.skipped.length} skipped checks
                  </div>
                  <ul className="divide-y divide-border/30">
                    {detailedChecks.skipped.map((c) => (
                      <li key={c.id} className="flex items-center justify-between gap-2 px-4 py-2">
                        <div className="flex items-center gap-2 min-w-0">
                          <CiRunStatusIcon status={c.status} />
                          <span className="font-medium text-muted-foreground truncate">{c.name}</span>
                          <span className="text-muted-foreground text-[11px]">Skipped</span>
                        </div>
                        <Link to={c.logUrl} className="text-primary hover:underline shrink-0">
                          Log
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}

      {/* 2. Branch status & Mergeable state (matching img 6) */}
      <div className="flex flex-col gap-3 p-4">
        <div className="flex items-start gap-3">
          {draft ? (
            <div className="mt-0.5 text-muted-foreground">
              <AlertCircle className="size-5" />
            </div>
          ) : conflict ? (
            <div className="mt-0.5 text-destructive">
              <AlertTriangle className="size-5" />
            </div>
          ) : checksBlock ? (
            <div className="mt-0.5 text-destructive">
              <AlertCircle className="size-5" />
            </div>
          ) : clean ? (
            <div className="mt-0.5 text-safe">
              <CheckCircle2 className="size-5" />
            </div>
          ) : (
            <div className="mt-0.5 text-muted-foreground">
              <AlertCircle className="size-5" />
            </div>
          )}

          <div className="min-w-0 flex-1 text-sm">
            {draft ? (
              <>
                <p className="font-semibold text-foreground">This pull request is still a work in progress</p>
                <p className="text-xs text-muted-foreground mt-0.5">
                  Draft pull requests cannot be merged until marked as ready for review.
                </p>
              </>
            ) : conflict ? (
              <>
                <p className="font-semibold text-destructive">This branch has conflicts that must be resolved</p>
                <p className="text-xs text-muted-foreground mt-0.5">
                  Conflicting files must be resolved before this pull request can be merged.
                </p>
              </>
            ) : checksBlock ? (
              <>
                <p className="font-semibold text-destructive">Merge is blocked</p>
                <p className="text-xs text-destructive/90 mt-0.5">{checksBlock}</p>
              </>
            ) : clean ? (
              <>
                <p className="font-semibold text-foreground">No conflicts with base branch</p>
                <p className="text-xs text-muted-foreground mt-0.5">
                  Merging can be performed automatically · squash merge will combine all commits into one.
                </p>
              </>
            ) : (
              <p className="text-muted-foreground">Checking merge status…</p>
            )}
          </div>
        </div>

        {/* 3. Action Button and CLI instructions */}
        <div className="flex flex-wrap items-center justify-between gap-3 pt-2 border-t border-border/40">
          <div className="flex items-center gap-2">
            <Button
              type="button"
              disabled={busy || mergeBlocked || !canMerge || draft}
              onClick={onMerge}
              className={cn(clean && !mergeBlocked && !draft && 'bg-safe hover:bg-safe/90 text-white')}
            >
              {draft ? 'Draft' : mergeBlocked ? 'Merge blocked' : busy ? '…' : 'Squash and merge'}
            </Button>
          </div>

          <button
            type="button"
            className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground transition-colors"
            onClick={() => setShowCliInstructions((v) => !v)}
          >
            <Terminal className="size-3.5" />
            <span>{showCliInstructions ? 'Hide command line instructions' : 'View command line instructions'}</span>
          </button>
        </div>

        {showCliInstructions ? (
          <div className="mt-2 rounded-lg bg-black/40 p-3 font-mono text-xs text-muted-foreground border border-border/30">
            <p className="mb-1.5 text-[11px] font-sans font-medium text-foreground">
              To merge this pull request from the command line:
            </p>
            <pre className="overflow-x-auto text-[11px] leading-relaxed text-foreground/90">
              {`git fetch origin ${sourceBranch}
git checkout ${targetBranch}
git merge --squash origin/${sourceBranch}
git commit -m "Merge pull request #${sourceBranch} into ${targetBranch}"
git push origin ${targetBranch}`}
            </pre>
          </div>
        ) : null}
      </div>
    </div>
  )
}

function FileStatusLabel({ status }: { status: string }) {
  const label =
    status === 'added'
      ? 'Added'
      : status === 'deleted'
        ? 'Deleted'
        : status === 'renamed'
          ? 'Renamed'
          : status === 'copied'
            ? 'Copied'
            : 'Modified'
  return <span>{label}</span>
}

function MemberChecklist({
  members,
  selected,
  onToggle,
  empty,
}: {
  members: ProjectMember[]
  selected: string[]
  onToggle: (name: string) => void
  empty: string
}) {
  if (members.length === 0) {
    return <p className="text-muted-foreground">{empty}</p>
  }
  return (
    <ul className="flex flex-col gap-1">
      {members.map((m) => (
        <li key={m.user_id}>
          <label className="inline-flex items-center gap-2">
            <input type="checkbox" checked={selected.includes(m.username)} onChange={() => onToggle(m.username)} />
            {m.username}
          </label>
        </li>
      ))}
    </ul>
  )
}

function SidebarSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <p className="hud-label mb-2 text-muted-foreground/70">{title}</p>
      {children}
    </div>
  )
}

export function StatusBadge({ status }: { status: MergeRequestStatus }) {
  const variant = status === 'merged' ? 'secondary' : status === 'closed' ? 'outline' : 'default'
  return <Badge variant={variant}>{STATUS_LABEL[status]}</Badge>
}

/** Label curta para a barra colapsada de conversa resolvida. */
function reviewThreadLabel(review: MRReview): string {
  const body = (review.body || '').trim()
  const fence = /```[\w./:-]*\n?/.exec(body)
  if (fence) {
    const info = fence[0].replace(/```/, '').trim()
    if (info.includes('/') || info.includes('.')) return info.split(/\s/)[0]
  }
  const heading = /^###\s+(.+)$/m.exec(body)
  if (heading) return heading[1].trim().slice(0, 80)
  const first = body.split('\n').find((l) => l.trim()) || ''
  if (first) return first.replace(/^#+\s*/, '').slice(0, 80)
  return review.agent_label || `${review.author} conversation`
}
