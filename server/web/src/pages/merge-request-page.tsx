import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { openChat } from '@chat/messenger/open-chat'
import { api, ApiError, type CiJob, type GitCommit, type MergeRequestStatus, type MRReview, type MRReviewState, type ProjectMember } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { xgitPath, xgitReposPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Textarea } from '@/components/ui/textarea'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
import { CiRunStatusIcon } from '@/pages/ci-job-page'
import { MarkdownPreview } from '@/components/markdown-doc'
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
  const [reviewTab, setReviewTab] = useState<'write' | 'preview'>('write')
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
  const checksSummary = summarizeChecks(jobItems)
  const hasConflicts = data?.mergeable === 'conflict'
  const mergeBlocked = Boolean(data?.checks_block) || hasConflicts
  const diffStats = diff ? { additions: diff.additions, deletions: diff.deletions, files: diff.files?.length ?? 0 } : null
  const fileItems = diff?.files ?? []
  const activeFile = fileItems.find((f) => f.path === selectedFile) ?? fileItems[0]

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
    for (const r of reviews?.items ?? []) items.push({ kind: 'review', at: r.created_at, review: r })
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
                <Textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={3} />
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

        {checksSummary ? (
          <div className="watch-complication flex flex-wrap items-center gap-3 rounded-[18px] px-4 py-3 text-sm">
            <CiRunStatusIcon status={checksSummary.worst} />
            <span>{checksSummary.label}</span>
            {data.checks_block ? <span className="text-destructive">{data.checks_block}</span> : null}
          </div>
        ) : null}

        {data.status === 'open' ? (
          <MergeBox
            mergeable={data.mergeable}
            draft={Boolean(data.draft)}
            checksBlock={data.checks_block}
            checksSummary={checksSummary}
            canMerge={Boolean(data.can_merge)}
            mergeBlocked={mergeBlocked}
            busy={busy}
            onMerge={() => void act('merge')}
          />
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
                  ) : (
                    <li key={`r-${item.review.id}`} className="watch-complication rounded-[18px] px-4 py-3 text-sm">
                      <p className="font-medium">
                        {item.review.author}{' '}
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
                          <MarkdownPreview text={item.review.body} />
                        </div>
                      ) : null}
                    </li>
                  ),
                )}
              </ul>
            ) : null}
            {data.status === 'open' ? (
              <div className="watch-complication flex flex-col gap-3 rounded-[18px] p-4">
                <div className="flex flex-wrap items-center gap-1 border-b border-border/60 pb-2">
                  <Button
                    type="button"
                    size="sm"
                    variant={reviewTab === 'write' ? 'default' : 'ghost'}
                    onClick={() => setReviewTab('write')}
                  >
                    Write
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant={reviewTab === 'preview' ? 'default' : 'ghost'}
                    onClick={() => setReviewTab('preview')}
                  >
                    Preview
                  </Button>
                </div>
                {reviewTab === 'write' ? (
                  <Textarea
                    value={reviewBody}
                    onChange={(e) => setReviewBody(e.target.value)}
                    rows={3}
                    placeholder="Leave a comment"
                  />
                ) : (
                  <div className="min-h-24 rounded-md border border-border/40 p-3">
                    {reviewBody.trim() ? (
                      <MarkdownPreview text={reviewBody} />
                    ) : (
                      <p className="text-sm text-muted-foreground">Nothing to preview</p>
                    )}
                  </div>
                )}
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
          {canEditSidebar ? (
            <MemberChecklist
              members={members}
              selected={sideReviewers}
              onToggle={(name) => toggleName(sideReviewers, name, setSideReviewers)}
              empty="No reviewers"
            />
          ) : data.reviewers?.length ? (
            <ul className="space-y-1">
              {data.reviewers.map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground">No reviewers</p>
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
          {data.participants?.length ? (
            <ul className="space-y-1">
              {data.participants.map((p) => (
                <li key={p}>{p}</li>
              ))}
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

function MergeBox({
  mergeable,
  draft,
  checksBlock,
  checksSummary,
  canMerge,
  mergeBlocked,
  busy,
  onMerge,
}: {
  mergeable?: string
  draft?: boolean
  checksBlock?: string
  checksSummary: { worst: CiJob['status']; label: string } | null
  canMerge: boolean
  mergeBlocked: boolean
  busy: boolean
  onMerge: () => void
}) {
  const conflict = mergeable === 'conflict'
  const clean = mergeable === 'clean'
  const tone =
    draft || conflict || checksBlock ? 'border-destructive/40 bg-destructive/5' : clean ? 'border-safe/40 bg-safe/5' : 'border-border/60'

  return (
    <div className={cn('watch-complication flex flex-col gap-3 rounded-[18px] border px-4 py-4', tone)}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 text-sm">
          {draft ? (
            <p className="font-medium text-muted-foreground">This pull request is still a work in progress</p>
          ) : conflict ? (
            <p className="font-medium text-destructive">This branch has conflicts that must be resolved</p>
          ) : checksBlock ? (
            <p className="font-medium text-destructive">{checksBlock}</p>
          ) : checksSummary ? (
            <div className="flex items-center gap-2">
              <CiRunStatusIcon status={checksSummary.worst} />
              <span>{checksSummary.label}</span>
            </div>
          ) : clean ? (
            <p className="font-medium text-safe">Able to merge — squash merge only</p>
          ) : (
            <p className="text-muted-foreground">Checking merge status…</p>
          )}
          {!conflict && !checksBlock && clean ? (
            <p className="mt-1 text-muted-foreground">Merging will squash all commits into one on the target branch.</p>
          ) : null}
        </div>
        <Button type="button" disabled={busy || mergeBlocked || !canMerge || draft} onClick={onMerge}>
          {draft ? 'Draft' : mergeBlocked ? 'Merge blocked' : busy ? '…' : 'Squash and merge'}
        </Button>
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

function summarizeChecks(jobs: CiJob[]): { worst: CiJob['status']; label: string } | null {
  if (jobs.length === 0) return null
  const latest = jobs[0]
  const failed = jobs.some((j) => j.status === 'failed')
  const running = jobs.some((j) => j.status === 'running' || j.status === 'pending')
  if (failed) return { worst: 'failed', label: 'Some checks were not successful' }
  if (running) return { worst: 'running', label: 'Checks in progress' }
  if (latest.status === 'success') return { worst: 'success', label: 'All checks have passed' }
  return { worst: latest.status, label: `Checks: ${latest.status}` }
}

export function StatusBadge({ status }: { status: MergeRequestStatus }) {
  const variant = status === 'merged' ? 'secondary' : status === 'closed' ? 'outline' : 'default'
  return <Badge variant={variant}>{STATUS_LABEL[status]}</Badge>
}
