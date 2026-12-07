import { type FormEvent, useCallback, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type ProjectRole } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { XgitLabelPill } from '@/components/xgit-label-pill'
import { ForgeMarkdownComposer } from '@/components/forge-markdown-composer'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

export function XgitIssueNewPage() {
  const { org = '', slug = '' } = useParams()
  const [searchParams] = useSearchParams()
  const parentID = Number(searchParams.get('parent') || 0)
  const navigate = useNavigate()
  const { user } = useAuth()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [assignees, setAssignees] = useState<string[]>([])
  const [labels, setLabels] = useState<string[]>([])
  const [labelDraft, setLabelDraft] = useState('')
  const [milestone, setMilestone] = useState<number | 0>(0)
  const [busy, setBusy] = useState(false)
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [slug])
  const fetchLabels = useCallback(() => api.listIssueLabels(`${org}/${slug}`), [slug])
  const fetchMilestones = useCallback(() => api.listMilestones(`${org}/${slug}`, 'open'), [slug])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: labelData } = usePollingData(fetchLabels, 30_000)
  const { data: msData } = usePollingData(fetchMilestones, 30_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.reporter)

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
    if (!canCreate) return
    setBusy(true)
    try {
      const issue = await api.createIssue(`${org}/${slug}`, {
        title: title.trim(),
        body: body.trim() || undefined,
        labels: labels.length ? labels : undefined,
        assignees: assignees.length ? assignees : undefined,
        milestone: milestone || undefined,
        parent_id: Number.isFinite(parentID) && parentID > 0 ? parentID : undefined,
      })
      toast.success(`Issue #${issue.number} aberta`)
      navigate(xgitPath(`${org}/${slug}/issues/${issue.number}`))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao abrir issue')
    } finally {
      setBusy(false)
    }
  }

  if (!canCreate) {
    return (
      <p className="text-sm text-muted-foreground">
        Sem permissão para criar issue.{' '}
        <Link to={xgitPath(`${org}/${slug}/issues`)} className="text-primary hover:underline">
          Voltar
        </Link>
      </p>
    )
  }

  return (
    <form onSubmit={submit} className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_240px]">
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-2">
          <h2 className="font-display text-xl font-semibold">Create new issue</h2>
          {Number.isFinite(parentID) && parentID > 0 ? (
            <Badge variant="outline">Sub-issue of #{parentID}</Badge>
          ) : null}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="new-issue-title">Add a title *</Label>
          <Input
            id="new-issue-title"
            className="field-glass"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="Title"
            required
            maxLength={120}
          />
        </div>
        <div className="space-y-2">
          <Label>Add a description</Label>
          <ForgeMarkdownComposer
            org={org}
            slug={slug}
            value={body}
            onChange={setBody}
            editorId="issue-body-editor"
            placeholder="Type your description here..."
            rows={10}
            minHeight="min-h-48"
            members={project?.members ?? []}
            showFooter
          />
        </div>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <Button type="button" variant="ghost" onClick={() => navigate(xgitPath(`${org}/${slug}/issues`))}>
            Cancel
          </Button>
          <Button type="submit" className="btn-glow" disabled={busy || !title.trim()}>
            {busy ? 'Creating…' : 'Create'}
          </Button>
        </div>
      </div>
      <aside className="flex flex-col gap-5 text-sm">
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Assignees</p>
          {(project?.members ?? []).length === 0 ? (
            <p className="text-muted-foreground">No one</p>
          ) : (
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
          )}
          {user?.username && !assignees.includes(user.username) ? (
            <button type="button" className="mt-1 text-xs text-primary hover:underline" onClick={() => toggleAssignee(user.username)}>
              Assign yourself
            </button>
          ) : null}
        </div>
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Labels</p>
          {labels.length === 0 ? <p className="mb-2 text-muted-foreground">No labels</p> : (
            <div className="mb-2 flex flex-wrap gap-1">
              {labels.map((lb) => (
                <Badge key={lb} variant="outline" className="cursor-pointer" onClick={() => setLabels((cur) => cur.filter((x) => x !== lb))}>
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
                  className="hover:opacity-90"
                  onClick={() => addLabel(lb.name)}
                >
                  <XgitLabelPill label={lb} />
                </button>
              ))}
            </div>
          ) : null}
        </div>
        <div>
          <p className="hud-label mb-2 text-muted-foreground/70">Milestone</p>
          <select
            className="field-glass h-9 w-full rounded-md px-2 text-sm"
            value={milestone}
            onChange={(e) => setMilestone(Number(e.target.value))}
          >
            <option value={0}>No milestone</option>
            {(msData?.items ?? []).map((m) => (
              <option key={m.number} value={m.number}>
                {m.title}
              </option>
            ))}
          </select>
        </div>
      </aside>
    </form>
  )
}
