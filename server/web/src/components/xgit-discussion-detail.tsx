import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ChevronUp, Lock, Pin } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type Discussion, type DiscussionComment, type DiscussionStatus } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { ForgeMarkdownComposer } from '@/components/forge-markdown-composer'
import { MarkdownPreview } from '@/components/markdown-doc'
import { cn } from '@/lib/utils'

const CATEGORY_LABEL: Record<string, string> = {
  general: 'Discussão',
  ideas: 'Ideias',
  'q-and-a': 'Perguntas e Respostas',
  'show-and-tell': 'Mostre seu trabalho',
  poll: 'Poll',
}

export function DiscussionDetailPanel({ org, slug, discussionNumber }: { org: string; slug: string; discussionNumber: number }) {
  const fetchDiscussion = useCallback(() => api.getDiscussion(`${org}/${slug}`, discussionNumber), [org, slug, discussionNumber])
  const { data, loading, error, reload } = usePollingData(fetchDiscussion, 15_000)
  const [busy, setBusy] = useState(false)

  if (!Number.isFinite(discussionNumber) || discussionNumber < 1) {
    return <p className="text-sm text-destructive">Discussion inválida.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  async function setStatus(status: DiscussionStatus) {
    setBusy(true)
    try {
      await api.patchDiscussion(`${org}/${slug}`, discussionNumber, { status })
      toast.success(status === 'closed' ? 'Discussion fechada' : 'Discussion reaberta')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na ação')
    } finally {
      setBusy(false)
    }
  }

  async function toggleVote() {
    setBusy(true)
    try {
      await api.toggleDiscussionVote(`${org}/${slug}`, discussionNumber)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao votar')
    } finally {
      setBusy(false)
    }
  }

  async function togglePin() {
    if (!data) return
    setBusy(true)
    try {
      await api.patchDiscussion(`${org}/${slug}`, discussionNumber, { pinned: !data.pinned })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao fixar')
    } finally {
      setBusy(false)
    }
  }

  async function toggleLock() {
    if (!data) return
    setBusy(true)
    try {
      await api.patchDiscussion(`${org}/${slug}`, discussionNumber, { locked: !data.locked })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao bloquear')
    } finally {
      setBusy(false)
    }
  }

  async function votePoll(optionId: number) {
    setBusy(true)
    try {
      await api.voteDiscussionPoll(`${org}/${slug}`, discussionNumber, optionId)
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao votar na poll')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_240px]">
      <div className="flex min-w-0 flex-col gap-4">
        <p className="text-sm text-muted-foreground">
          <Link to={xgitPath(`${org}/${slug}/discussions`)} className="hover:underline">
            Discussions
          </Link>
          <span className="px-1.5">/</span>
          <span className="text-foreground">#{data.number}</span>
        </p>
        <div className="flex flex-wrap items-start gap-3">
          <Button type="button" variant="outline" size="sm" className="h-auto flex-col gap-0.5 px-2 py-1" disabled={busy} onClick={() => void toggleVote()}>
            <ChevronUp className={cn('size-4', data.user_voted && 'text-primary')} />
            <span className="text-xs">{data.vote_count}</span>
          </Button>
          <div className="min-w-0 flex-1">
            <div className="mb-1 flex flex-wrap items-center gap-2">
              <Badge variant={data.status === 'open' ? 'default' : 'outline'}>{data.status === 'open' ? 'Open' : 'Closed'}</Badge>
              <Badge variant="secondary">{CATEGORY_LABEL[data.category] ?? data.category}</Badge>
              {data.pinned ? <Badge variant="outline"><Pin className="mr-1 size-3" />Pinned</Badge> : null}
              {data.locked ? <Badge variant="outline"><Lock className="mr-1 size-3" />Locked</Badge> : null}
              {data.category === 'q-and-a' ? (
                <Badge variant={data.answered ? 'default' : 'outline'}>{data.answered ? 'Answered' : 'Unanswered'}</Badge>
              ) : null}
            </div>
            <h2 className="font-display text-xl font-semibold">{data.title}</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {data.author} · {formatRelativeTime(data.created_at)} · {data.comment_count ?? 0} comments
            </p>
          </div>
        </div>
        <div className="watch-complication rounded-[18px] p-5">
          {data.body ? <MarkdownPreview text={data.body} /> : <p className="text-sm text-muted-foreground">Sem descrição.</p>}
        </div>
        {data.category === 'poll' && data.poll_options?.length ? (
          <div className="watch-complication space-y-2 rounded-[18px] p-4">
            <p className="hud-label text-muted-foreground/70">Poll</p>
            {data.poll_options.map((opt) => (
              <button
                key={opt.id}
                type="button"
                disabled={busy || data.locked}
                className={cn(
                  'relative w-full overflow-hidden rounded-lg border border-border/60 px-3 py-2 text-left text-sm transition hover:bg-muted/20',
                  data.user_poll_option_id === opt.id && 'border-primary/60',
                )}
                onClick={() => void votePoll(opt.id)}
              >
                <div className="absolute inset-y-0 left-0 bg-primary/15" style={{ width: `${opt.vote_percent ?? 0}%` }} />
                <div className="relative flex items-center justify-between gap-2">
                  <span>{opt.label}</span>
                  <span className="text-xs text-muted-foreground">{opt.vote_count} · {opt.vote_percent ?? 0}%</span>
                </div>
              </button>
            ))}
          </div>
        ) : null}
        <DiscussionCommentSection org={org} slug={slug} discussion={data} onAnswerMarked={reload} />
        <div className="flex flex-wrap gap-2">
          {data.can_close ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => void setStatus('closed')}>Fechar</Button>
          ) : null}
          {data.can_reopen ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => void setStatus('open')}>Reabrir</Button>
          ) : null}
          {data.can_pin ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => void togglePin()}>{data.pinned ? 'Unpin' : 'Pin'}</Button>
          ) : null}
          {data.can_lock ? (
            <Button type="button" variant="outline" disabled={busy} onClick={() => void toggleLock()}>{data.locked ? 'Unlock' : 'Lock'}</Button>
          ) : null}
        </div>
      </div>
      <aside className="flex flex-col gap-4 text-sm">
        {data.related_issue_number ? (
          <div>
            <p className="hud-label mb-2 text-muted-foreground/70">Related issue</p>
            <Link to={xgitPath(`${org}/${slug}/issues/${data.related_issue_number}`)} className="text-primary hover:underline">
              #{data.related_issue_number} {data.related_issue_title}
            </Link>
          </div>
        ) : null}
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Category</p>
          <p>{CATEGORY_LABEL[data.category] ?? data.category}</p>
        </div>
      </aside>
    </div>
  )
}

function DiscussionCommentSection({
  org,
  slug,
  discussion,
  onAnswerMarked,
}: {
  org: string
  slug: string
  discussion: Discussion
  onAnswerMarked: () => void
}) {
  const [items, setItems] = useState<DiscussionComment[] | null>(null)
  const [loadError, setLoadError] = useState('')
  const [body, setBody] = useState('')
  const [busy, setBusy] = useState(false)
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const { data: project } = usePollingData(fetchProject, 30_000)

  const loadComments = useCallback(async () => {
    try {
      const page = await api.listDiscussionComments(`${org}/${slug}`, discussion.number, { page: 1, per_page: 100 })
      setItems(page.items)
      setLoadError('')
    } catch (err) {
      setLoadError(err instanceof ApiError ? err.message : 'Falha ao carregar comentários')
    }
  }, [org, slug, discussion.number])

  useEffect(() => {
    void loadComments()
  }, [loadComments])

  async function submitComment(e: React.FormEvent) {
    e.preventDefault()
    const text = body.trim()
    if (!text) return
    setBusy(true)
    try {
      await api.createDiscussionComment(`${org}/${slug}`, discussion.number, text)
      setBody('')
      await loadComments()
      onAnswerMarked()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao comentar')
    } finally {
      setBusy(false)
    }
  }

  async function markAnswer(messageId: number) {
    setBusy(true)
    try {
      await api.markDiscussionAnswer(`${org}/${slug}`, discussion.number, messageId)
      toast.success('Resposta marcada')
      await loadComments()
      onAnswerMarked()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao marcar resposta')
    } finally {
      setBusy(false)
    }
  }

  async function toggleCommentVote(cid: number) {
    setBusy(true)
    try {
      await api.toggleDiscussionCommentVote(`${org}/${slug}`, discussion.number, cid)
      await loadComments()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao votar')
    } finally {
      setBusy(false)
    }
  }

  const label = discussion.category === 'q-and-a' ? 'Suggest an answer' : 'Add a comment'

  return (
    <div className="space-y-4">
      <p className="text-sm font-medium">{items?.length ?? 0} comments</p>
      {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}
      <ul className="space-y-3">
        {(items ?? []).map((c) => (
          <li key={c.id} className={cn('watch-complication rounded-[14px] p-4', c.is_answer && 'ring-1 ring-primary/40')}>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-sm">
                {c.agent_label ? (
                  <>
                    <span className="font-medium text-primary">{c.agent_label}</span>
                    <span className="text-xs text-muted-foreground">via {c.author}</span>
                  </>
                ) : (
                  <span className="font-medium">{c.author}</span>
                )}
                <span className="text-muted-foreground">{formatRelativeTime(c.created_at)}</span>
                {c.is_answer ? <Badge>Answer</Badge> : null}
              </div>
              <div className="flex items-center gap-2">
                <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={() => void toggleCommentVote(c.id)}>
                  <ChevronUp className={cn('mr-1 size-3', c.user_voted && 'text-primary')} />
                  {c.vote_count}
                </Button>
                {discussion.can_mark_answer && !c.is_answer ? (
                  <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void markAnswer(c.id)}>
                    Mark as answer
                  </Button>
                ) : null}
              </div>
            </div>
            <MarkdownPreview text={c.body} />
          </li>
        ))}
      </ul>
      {!discussion.locked ? (
        <form onSubmit={(e) => void submitComment(e)} className="watch-complication space-y-3 rounded-[18px] p-4">
          <p className="text-sm font-medium">{label}</p>
          <ForgeMarkdownComposer
            org={org}
            slug={slug}
            value={body}
            onChange={setBody}
            placeholder={discussion.category === 'q-and-a' ? 'Add your answer here…' : 'Leave a comment…'}
            rows={4}
            members={project?.members ?? []}
          />
          <Button type="submit" disabled={busy || !body.trim()}>Comment</Button>
        </form>
      ) : (
        <p className="text-sm text-muted-foreground">Discussion bloqueada — novos comentários desativados.</p>
      )}
    </div>
  )
}
