import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { X } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type Issue, type IssueComment, type IssueStatus } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { ForgeMarkdownComposer } from '@/components/forge-markdown-composer'
import { MarkdownPreview } from '@/components/markdown-doc'
import { cn } from '@/lib/utils'

export function IssueMetadataSidebar({ org, slug, data }: { org: string; slug: string; data: Issue }) {
  return (
    <aside className="flex flex-col gap-4 text-sm">
      {data.agent_runs?.length ? (
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Agent runs</p>
          <ul className="flex flex-col gap-2">
            {data.agent_runs.map((run) => (
              <li key={run.id} className="rounded border border-border/50 p-2 text-xs">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant="outline">{run.status}</Badge>
                  <span className="text-muted-foreground">@{run.bot_username}</span>
                </div>
                <p className="mt-1 font-mono text-[10px] text-muted-foreground">{run.id}</p>
                {run.pr_number ? (
                  <Link to={xgitPath(`${org}/${slug}/pulls/${run.pr_number}`)} className="text-primary hover:underline">
                    PR #{run.pr_number}
                  </Link>
                ) : null}
                {run.error ? <p className="mt-1 text-destructive">{run.error}</p> : null}
              </li>
            ))}
          </ul>
          <Link
            to={xgitPath(`${org}/${slug}/agents`)}
            className="mt-2 inline-block text-xs text-primary hover:underline"
          >
            Ver todos na Agents page
          </Link>
        </div>
      ) : null}
      <div>
        <p className="hud-label mb-2 text-muted-foreground/70">Development</p>
        {data.linked_merge_requests?.length ? (
          <ul className="flex flex-col gap-2">
            {data.linked_merge_requests.map((mr) => (
              <li key={mr.number}>
                <Link to={xgitPath(`${org}/${slug}/pulls/${mr.number}`)} className="text-primary hover:underline">
                  PR #{mr.number} {mr.title}
                </Link>
                <p className="text-xs text-muted-foreground">
                  <Link to={xgitPath(`${org}/${slug}/tree/${mr.source_branch}`)} className="hover:underline">
                    {mr.source_branch}
                  </Link>
                  {' → '}
                  {mr.target_branch}
                  {' · '}
                  {mr.status}
                  {mr.draft ? ' · draft' : ''}
                </p>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-muted-foreground">
            Nenhum — use <code className="text-xs">Closes #{data.number}</code> no PR
          </p>
        )}
      </div>
      <div>
        <p className="hud-label mb-2 text-muted-foreground/70">Sub-issues</p>
        {data.parent_id ? (
          <p className="mb-2 text-muted-foreground">
            Pai:{' '}
            <Link to={xgitPath(`${org}/${slug}/issues/${data.parent_id}`)} className="text-primary hover:underline">
              #{data.parent_id} {data.parent_title}
            </Link>
          </p>
        ) : null}
        {data.sub_issues?.length ? (
          <ul className="mb-2 flex flex-col gap-1">
            {data.sub_issues.map((sub) => (
              <li key={sub.number}>
                <Link to={xgitPath(`${org}/${slug}/issues/${sub.number}`)} className="text-primary hover:underline">
                  #{sub.number} {sub.title}
                </Link>
                <span className="text-muted-foreground"> · {sub.status}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="mb-2 text-muted-foreground">Nenhuma</p>
        )}
        <Link
          to={xgitPath(`${org}/${slug}/issues/new?parent=${data.number}`)}
          className="text-xs text-primary hover:underline"
        >
          Create sub-issue
        </Link>
      </div>
      <div>
        <p className="hud-label mb-2 text-muted-foreground/70">Labels</p>
        {data.labels.length === 0 ? (
          <p className="text-muted-foreground">Nenhuma</p>
        ) : (
          <div className="flex flex-wrap gap-1">
            {data.labels.map((lb) => (
              <Badge key={lb} variant="outline">
                {lb}
              </Badge>
            ))}
          </div>
        )}
      </div>
      <div>
        <p className="hud-label mb-2 text-muted-foreground/70">Assignees</p>
        {data.assignees.length === 0 ? (
          <p className="text-muted-foreground">Ninguém</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {data.assignees.map((name) => (
              <li key={name}>{name}</li>
            ))}
          </ul>
        )}
      </div>
      <div>
        <p className="hud-label mb-2 text-muted-foreground/70">Milestone</p>
        {data.milestone_title ? <p>{data.milestone_title}</p> : <p className="text-muted-foreground">Nenhum</p>}
      </div>
    </aside>
  )
}

type IssueDetailPanelProps = {
  org: string
  slug: string
  issueNumber: number
  variant?: 'page' | 'pane'
  onClose?: () => void
}

export function IssueDetailPanel({ org, slug, issueNumber, variant = 'page', onClose }: IssueDetailPanelProps) {
  const fetchIssue = useCallback(() => api.getIssue(`${org}/${slug}`, issueNumber), [org, slug, issueNumber])
  const { data, loading, error, reload } = usePollingData(fetchIssue, 15_000)
  const [busy, setBusy] = useState(false)

  if (!Number.isFinite(issueNumber) || issueNumber < 1) {
    return <p className="text-sm text-destructive">Issue inválida.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  async function setStatus(status: IssueStatus) {
    setBusy(true)
    try {
      await api.patchIssue(`${org}/${slug}`, issueNumber, { status })
      toast.success(status === 'closed' ? 'Issue fechada' : 'Issue reaberta')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha na ação')
    } finally {
      setBusy(false)
    }
  }

  const isPane = variant === 'pane'

  return (
    <div
      className={cn(
        isPane ? 'grid h-full min-h-0 gap-4 overflow-y-auto p-4 lg:grid-cols-[minmax(0,1fr)_200px]' : 'grid gap-6 xl:grid-cols-[minmax(0,1fr)_240px]',
      )}
    >
      <div className="flex min-w-0 flex-col gap-4">
        {isPane ? (
          <div className="flex items-start justify-between gap-2 border-b border-border/60 pb-3">
            <div className="min-w-0">
              <div className="mb-1 flex flex-wrap items-center gap-2">
                <Badge variant={data.status === 'open' ? 'default' : 'outline'}>
                  {data.status === 'open' ? 'Open' : 'Closed'}
                </Badge>
                <span className="text-xs text-muted-foreground">#{data.number}</span>
              </div>
              <h2 className="font-display text-lg font-semibold leading-snug">{data.title}</h2>
            </div>
            <div className="flex shrink-0 items-center gap-1">
              <Button type="button" variant="ghost" size="sm" asChild>
                <Link to={xgitPath(`${org}/${slug}/issues/${data.number}`)} title="Abrir issue completa">
                  ↗
                </Link>
              </Button>
              {onClose ? (
                <Button type="button" variant="ghost" size="icon" className="size-8" onClick={onClose} aria-label="Fechar painel">
                  <X className="size-4" />
                </Button>
              ) : null}
            </div>
          </div>
        ) : (
          <>
            <p className="text-sm text-muted-foreground">
              <Link to={xgitPath(`${org}/${slug}/issues`)} className="hover:underline">
                Issues
              </Link>
              <span className="px-1.5">/</span>
              <span className="text-foreground">#{data.number}</span>
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="font-display text-xl font-semibold">{data.title}</h2>
              <Badge variant={data.status === 'open' ? 'default' : 'outline'}>
                {data.status === 'open' ? 'Open' : 'Closed'}
              </Badge>
            </div>
          </>
        )}
        <p className="text-sm text-muted-foreground">
          {data.author} abriu {formatRelativeTime(data.created_at)}
          {data.closed_by ? ` · fechada por ${data.closed_by}` : ''}
        </p>
        <div className={cn('watch-complication rounded-[18px] p-5', isPane && 'p-4')}>
          {data.body ? <MarkdownPreview text={data.body} /> : <p className="text-sm text-muted-foreground">Sem descrição.</p>}
        </div>
        <IssueCommentSection org={org} slug={slug} issueNumber={data.number} />
        <div className="flex flex-wrap gap-2">
          {data.can_close ? (
            <Button type="button" variant="outline" size={isPane ? 'sm' : 'default'} disabled={busy} onClick={() => void setStatus('closed')}>
              Fechar
            </Button>
          ) : null}
          {data.can_reopen ? (
            <Button type="button" variant="outline" size={isPane ? 'sm' : 'default'} disabled={busy} onClick={() => void setStatus('open')}>
              Reabrir
            </Button>
          ) : null}
        </div>
      </div>
      <IssueMetadataSidebar org={org} slug={slug} data={data} />
    </div>
  )
}

function IssueCommentSection({ org, slug, issueNumber }: { org: string; slug: string; issueNumber: number }) {
  const [items, setItems] = useState<IssueComment[] | null>(null)
  const [loadError, setLoadError] = useState('')
  const [body, setBody] = useState('')
  const [busy, setBusy] = useState(false)
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const { data: project } = usePollingData(fetchProject, 30_000)

  const loadComments = useCallback(async () => {
    try {
      const page = await api.listIssueComments(`${org}/${slug}`, issueNumber, { page: 1, per_page: 100 })
      setItems(page.items)
      setLoadError('')
    } catch (err) {
      setLoadError(err instanceof ApiError ? err.message : 'Falha ao carregar comentários')
    }
  }, [org, slug, issueNumber])

  useEffect(() => {
    void loadComments()
  }, [loadComments])

  async function submitComment() {
    const text = body.trim()
    if (!text) {
      return
    }
    setBusy(true)
    try {
      await api.createIssueComment(`${org}/${slug}`, issueNumber, text)
      setBody('')
      toast.success('Comentário publicado')
      await loadComments()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao comentar')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="flex flex-col gap-4">
      <h3 className="text-sm font-medium text-muted-foreground">Conversation</h3>
      {loadError ? <p className="text-sm text-destructive">{loadError}</p> : null}
      {items === null ? (
        <Skeleton className="h-24 w-full" />
      ) : items.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nenhum comentário ainda.</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {items.map((item) => (
            <li key={item.id} className="watch-complication rounded-[18px] px-4 py-3 text-sm">
              <p className="font-medium">
                {item.agent_label ? (
                  <>
                    <span className="text-primary">{item.agent_label}</span>
                    <span className="font-normal text-muted-foreground"> via {item.author}</span>
                  </>
                ) : (
                  item.author
                )}{' '}
                <span className="font-normal text-muted-foreground">· {formatRelativeTime(item.created_at)}</span>
              </p>
              <div className="mt-2">
                <MarkdownPreview text={item.body} />
              </div>
            </li>
          ))}
        </ul>
      )}
      <div className="watch-complication flex flex-col gap-3 rounded-[18px] p-4">
        <ForgeMarkdownComposer
          org={org}
          slug={slug}
          value={body}
          onChange={setBody}
          placeholder="Leave a comment"
          rows={3}
          minHeight="min-h-24"
          members={project?.members ?? []}
        />
        <div>
          <Button type="button" size="sm" disabled={busy || !body.trim()} onClick={() => void submitComment()}>
            Comment
          </Button>
        </div>
      </div>
    </section>
  )
}
