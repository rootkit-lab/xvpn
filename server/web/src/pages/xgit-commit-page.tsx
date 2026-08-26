import { useCallback } from 'react'
import { Link, useParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { xgitPath, xgitReposPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { MarkdownPreview } from '@/components/markdown-doc'
import { autolinkForgeMarkdown } from '@/lib/forge-autolink'

export function XgitCommitPage() {
  const { org = '', slug = '', sha = '' } = useParams()
  const fetchCommit = useCallback(() => api.getCommit(`${org}/${slug}`, sha), [org, slug, sha])
  const { data, loading, error } = usePollingData(fetchCommit, 60_000)

  if (!sha) {
    return <p className="text-sm text-destructive">Commit inválido.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  const short = data.sha.slice(0, 7)
  const body = data.message.includes('\n')
    ? data.message.slice(data.message.indexOf('\n') + 1).trim()
    : ''

  return (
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
        <Link to={xgitPath(`${org}/${slug}/commits`)} className="hover:underline">
          Commits
        </Link>
        <span className="px-1.5">/</span>
        <span className="font-mono text-foreground">{short}</span>
      </p>

      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="font-display text-xl font-semibold">{data.subject}</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {data.author} · {formatRelativeTime(data.date)}
            {data.parents.length > 0 ? (
              <>
                {' · parent '}
                {data.parents.map((p, i) => (
                  <span key={p}>
                    {i > 0 ? ', ' : null}
                    <Link to={xgitPath(`${org}/${slug}/commit/${p}`)} className="font-mono text-primary hover:underline">
                      {p.slice(0, 7)}
                    </Link>
                  </span>
                ))}
              </>
            ) : null}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="font-mono"
            onClick={() => {
              void navigator.clipboard.writeText(data.sha)
              toast.success('SHA copiado')
            }}
          >
            {short}
          </Button>
          <Button type="button" variant="outline" size="sm" asChild>
            <Link to={`${xgitPath(`${org}/${slug}`)}?ref=${encodeURIComponent(data.sha)}`}>Browse files</Link>
          </Button>
        </div>
      </div>

      {body ? (
        <div className="watch-complication rounded-[18px] p-5">
          <MarkdownPreview text={autolinkForgeMarkdown(body, org, slug)} />
        </div>
      ) : null}

      {(data.files ?? []).length > 0 ? (
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <p className="border-b border-border/60 px-4 py-2 text-sm font-medium">
            {data.files.length} file{data.files.length === 1 ? '' : 's'} changed
          </p>
          <ul className="divide-y divide-border/60">
            {data.files.map((f) => (
              <li key={f} className="px-4 py-2 font-mono text-xs">
                <Link
                  to={`${xgitPath(`${org}/${slug}/blob/${f}`)}?ref=${encodeURIComponent(data.sha)}`}
                  className="text-primary hover:underline"
                >
                  {f}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <pre className="watch-complication max-h-[32rem] overflow-auto rounded-[18px] p-4 font-mono text-[11px] leading-relaxed">
        {data.diff || 'No diff.'}
      </pre>
    </div>
  )
}
