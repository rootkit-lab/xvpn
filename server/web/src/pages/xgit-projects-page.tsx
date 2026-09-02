import { type DragEvent, type FormEvent, type KeyboardEvent, useCallback, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { FolderKanban, LayoutGrid, Table2, Bug, Map, Plus, MoreHorizontal } from 'lucide-react'
import { api, ApiError, type ProjectRole, type WorkItem, type WorkProjectTemplate, type WorkProjectView } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { XgitTrackerNav } from '@/pages/xgit-tracker-nav'
import { IssueDetailPanel } from '@/components/xgit-issue-detail'
import { XgitLabelRow } from '@/components/xgit-label-pill'
import { filterWorkItems } from '@/lib/work-project-filter'
import { cn } from '@/lib/utils'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

const TEMPLATES: { id: WorkProjectTemplate; title: string; blurb: string; icon: typeof Table2 }[] = [
  { id: 'table', title: 'Table', blurb: 'Planilha com colunas Todo / In Progress / Done.', icon: Table2 },
  { id: 'kanban', title: 'Kanban', blurb: 'Board para visualizar status e limitar WIP.', icon: LayoutGrid },
  { id: 'bug', title: 'Bug tracker', blurb: 'Triage → In Progress → Done.', icon: Bug },
  { id: 'roadmap', title: 'Roadmap', blurb: 'Preset Up Next / Exploring / Shipped / Paused — colunas editáveis.', icon: Map },
]

function canWriteForge(user: ReturnType<typeof useAuth>['user'], role?: ProjectRole) {
  return (
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (role != null && ROLE_RANK[role] >= ROLE_RANK.reporter)
  )
}

export function XgitProjectsPage() {
  const { org = '', slug = '' } = useParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const [status, setStatus] = useState<'open' | 'closed'>('open')
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [template, setTemplate] = useState<WorkProjectTemplate>('kanban')
  const [busy, setBusy] = useState(false)
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [slug])
  const fetchBoards = useCallback(() => api.listWorkProjects(`${org}/${slug}`, { status, q: q.trim() || undefined }), [slug, status, q])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data, loading, error } = usePollingData(fetchBoards, 15_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate = canWriteForge(user, myRole)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      const wp = await api.createWorkProject(`${org}/${slug}`, { title: title.trim(), template })
      toast.success(`Project #${wp.number} criado`)
      setOpen(false)
      setTitle('')
      navigate(xgitPath(`${org}/${slug}/projects/${wp.number}`))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar project')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-6 lg:flex-row">
      <XgitTrackerNav org={org} slug={slug} active="projects" />
      <div className="min-w-0 flex-1">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <h2 className="font-display text-xl font-semibold">Projects</h2>
          {canCreate ? (
            <Button type="button" className="btn-glow" onClick={() => setOpen(true)}>
              New project
            </Button>
          ) : null}
        </div>
        <Input
          className="field-glass mb-3 h-9"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder="Search by name..."
          aria-label="Buscar projects"
        />
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <div className="flex items-center gap-2 border-b border-border/60 px-3 py-2">
            <Button type="button" size="sm" variant={status === 'open' ? 'default' : 'ghost'} onClick={() => setStatus('open')}>
              Open
            </Button>
            <Button type="button" size="sm" variant={status === 'closed' ? 'default' : 'ghost'} onClick={() => setStatus('closed')}>
              Closed
            </Button>
          </div>
          {loading || !data ? (
            error ? <p className="p-5 text-sm text-destructive">{error}</p> : <p className="p-5 text-sm text-muted-foreground">Carregando…</p>
          ) : (data.items ?? []).length === 0 ? (
            <div className="flex flex-col items-center gap-3 px-4 py-16 text-center">
              <FolderKanban className="size-10 text-muted-foreground/50" />
              <p className="text-sm font-medium">No projects found</p>
              <p className="text-xs text-muted-foreground">There are no projects linked to this repository yet.</p>
              {canCreate ? (
                <Button type="button" className="btn-glow" onClick={() => setOpen(true)}>
                  New project
                </Button>
              ) : null}
            </div>
          ) : (
            <ul className="divide-y divide-border/60">
              {data.items.map((wp) => (
                <li key={wp.number}>
                  <Link
                    to={xgitPath(`${org}/${slug}/projects/${wp.number}`)}
                    className="flex flex-wrap items-start justify-between gap-3 px-4 py-3 hover:bg-muted/20"
                  >
                    <div>
                      <p className="text-sm font-medium">{wp.title}</p>
                      <p className="text-xs text-muted-foreground">
                        {wp.layout} · {wp.item_count} items · {wp.author} · {formatRelativeTime(wp.created_at)}
                      </p>
                    </div>
                    <Badge variant={wp.status === 'open' ? 'default' : 'outline'}>{wp.status}</Badge>
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>Create project</DialogTitle>
            <DialogDescription>Escolha um template. O board fica ligado a este repositório.</DialogDescription>
          </DialogHeader>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <div className="space-y-1.5">
              <Label htmlFor="wp-title">Title</Label>
              <Input id="wp-title" value={title} onChange={(e) => setTitle(e.target.value)} required maxLength={120} />
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              {TEMPLATES.map((tpl) => {
                const Icon = tpl.icon
                const on = template === tpl.id
                return (
                  <button
                    key={tpl.id}
                    type="button"
                    onClick={() => setTemplate(tpl.id)}
                    className={cn(
                      'flex gap-3 rounded-[14px] border px-3 py-3 text-left',
                      on ? 'border-primary bg-muted/40' : 'border-border/60 hover:bg-muted/20',
                    )}
                  >
                    <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                    <span>
                      <span className="block text-sm font-medium">{tpl.title}</span>
                      <span className="block text-xs text-muted-foreground">{tpl.blurb}</span>
                    </span>
                  </button>
                )
              })}
            </div>
            <DialogFooter>
              <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" className="btn-glow" disabled={busy || !title.trim()}>
                {busy ? 'Creating…' : 'Create'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}

export function XgitProjectBoardPage() {
  const { org = '', slug = '', n = '' } = useParams()
  const number = Number(n)
  const [searchParams, setSearchParams] = useSearchParams()
  const { user } = useAuth()
  const [draft, setDraft] = useState('')
  const [issueN, setIssueN] = useState('')
  const [busy, setBusy] = useState(false)
  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [slug])
  const fetchBoard = useCallback(() => api.getWorkProject(`${org}/${slug}`, number), [slug, number])
  const fetchIssues = useCallback(() => api.listIssues(`${org}/${slug}`, { status: 'open' }), [slug])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data, loading, error, reload } = usePollingData(fetchBoard, 10_000)
  const { data: issues } = usePollingData(fetchIssues, 20_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate = canWriteForge(user, myRole)

  if (!Number.isFinite(number) || number < 1) {
    return <p className="text-sm text-destructive">Project inválido.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }
  const items = data.items ?? []
  const views: WorkProjectView[] =
    data.views && data.views.length > 0
      ? data.views
      : [
          { id: data.layout || 'board', name: data.layout || 'Board', layout: data.layout || 'board' },
        ]
  const viewParam = searchParams.get('view')
  const activeView = views.find((v) => v.id === viewParam) ?? views[0]
  const activeLayout = activeView?.layout || data.layout || 'board'
  const visibleItems = filterWorkItems(items, activeView?.filter)

  function setView(id: string) {
    const next = new URLSearchParams(searchParams)
    next.set('view', id)
    setSearchParams(next, { replace: true })
  }

  async function seedRoadmapViews() {
    try {
      await api.patchWorkProject(`${org}/${slug}`, number, { seed_roadmap_views: true })
      reload()
      setView('all')
      toast.success('Views roadmap aplicadas')
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao aplicar views roadmap')
    }
  }

  async function addView() {
    try {
      const updated = await api.patchWorkProject(`${org}/${slug}`, number, {
        add_view: { name: 'List', layout: 'list' },
      })
      reload()
      const last = updated.views?.[updated.views.length - 1]
      if (last) setView(last.id)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar view')
    }
  }

  const pane = searchParams.get('pane')
  const paneItemId = Number(searchParams.get('item'))
  const paneIssue = Number(searchParams.get('issue'))
  const paneOpen = pane === 'issue' && paneIssue > 0

  function openIssuePane(item: WorkItem) {
    if (!item.issue) return
    const next = new URLSearchParams(searchParams)
    next.set('pane', 'issue')
    next.set('item', String(item.id))
    next.set('issue', String(item.issue))
    setSearchParams(next, { replace: false })
  }

  function closePane() {
    const next = new URLSearchParams(searchParams)
    next.delete('pane')
    next.delete('item')
    next.delete('issue')
    setSearchParams(next, { replace: true })
  }

  function onBoardKeyDown(ev: KeyboardEvent) {
    if (ev.key === 'Escape' && paneOpen) closePane()
  }

  const issuePane = paneOpen ? (
    <div className="flex min-w-[280px] max-w-[42%] flex-1 flex-col border-l border-border/60 bg-background/80">
      <IssueDetailPanel org={org} slug={slug} issueNumber={paneIssue} variant="pane" onClose={closePane} />
    </div>
  ) : null

  async function addDraft(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createWorkItem(`${org}/${slug}`, number, { title: draft.trim() })
      setDraft('')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao adicionar')
    } finally {
      setBusy(false)
    }
  }

  async function addIssue(e: FormEvent) {
    e.preventDefault()
    const nIssue = Number(issueN)
    if (!nIssue) return
    setBusy(true)
    try {
      await api.createWorkItem(`${org}/${slug}`, number, { issue: nIssue })
      setIssueN('')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao vincular issue')
    } finally {
      setBusy(false)
    }
  }

  async function move(item: WorkItem, column: string) {
    try {
      await api.patchWorkItem(`${org}/${slug}`, number, item.id, { column })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao mover')
    }
  }

  async function addColumn() {
    const name = window.prompt('Nome da nova coluna')
    if (!name?.trim()) return
    try {
      await api.patchWorkProject(`${org}/${slug}`, number, { add_column: name.trim() })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao adicionar coluna')
    }
  }

  async function renameColumn(from: string) {
    const to = window.prompt('Renomear coluna', from)
    if (!to?.trim() || to.trim() === from) return
    try {
      await api.patchWorkProject(`${org}/${slug}`, number, { rename_column: { from, to: to.trim() } })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao renomear coluna')
    }
  }

  async function removeColumn(col: string) {
    const count = items.filter((it) => it.column === col).length
    let move_items_to: string | undefined
    if (count > 0) {
      const dest = window.prompt(`Coluna "${col}" tem ${count} item(s). Mover para:`)
      if (!dest?.trim()) return
      move_items_to = dest.trim()
    } else if (!window.confirm(`Remover coluna "${col}"?`)) {
      return
    }
    try {
      await api.patchWorkProject(`${org}/${slug}`, number, {
        remove_column: { column: col, move_items_to },
      })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao remover coluna')
    }
  }

  async function onDrop(column: string, ev: DragEvent) {
    ev.preventDefault()
    const id = Number(ev.dataTransfer.getData('text/plain'))
    const item = items.find((it) => it.id === id)
    if (!item || item.column === column) return
    await move(item, column)
  }

  return (
    <div className="flex flex-col gap-4" onKeyDown={onBoardKeyDown}>
      <p className="text-sm text-muted-foreground">
        <Link to={xgitPath(`${org}/${slug}/projects`)} className="hover:underline">
          Projects
        </Link>
        <span className="px-1.5">/</span>
        <span className="text-foreground">{data.title}</span>
      </p>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="font-display text-xl font-semibold">{data.title}</h2>
          <Badge variant={data.status === 'open' ? 'default' : 'outline'}>{data.status}</Badge>
        </div>
        {data.can_update ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              void api
                .patchWorkProject(`${org}/${slug}`, number, { status: data.status === 'open' ? 'closed' : 'open' })
                .then(() => reload())
                .catch((err) => toast.error(err instanceof ApiError ? err.message : 'Falha'))
            }}
          >
            {data.status === 'open' ? 'Close project' : 'Reopen'}
          </Button>
        ) : null}
      </div>
      {data.description ? <p className="text-sm text-muted-foreground">{data.description}</p> : null}

      <div className="flex flex-wrap items-center gap-1 border-b border-border/60 pb-2">
        {views.map((v) => (
          <Button
            key={v.id}
            type="button"
            size="sm"
            variant={activeView?.id === v.id ? 'default' : 'ghost'}
            onClick={() => setView(v.id)}
          >
            {v.name}
          </Button>
        ))}
        {data.can_update ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => void addView()}>
            <Plus className="size-3.5" />
            New view
          </Button>
        ) : null}
        {data.can_update && data.template === 'roadmap' && !views.some((v) => v.id === 'in-progress') ? (
          <Button type="button" size="sm" variant="outline" onClick={() => void seedRoadmapViews()}>
            Roadmap views
          </Button>
        ) : null}
      </div>

      {activeView?.filter ? (
        <p className="font-mono text-xs text-muted-foreground">
          Filter: <span className="text-foreground">{activeView.filter}</span>
          {visibleItems.length !== items.length ? (
            <span className="ml-2 text-muted-foreground/80">
              ({visibleItems.length}/{items.length} items)
            </span>
          ) : null}
        </p>
      ) : null}

      {canCreate && data.status === 'open' ? (
        <div className="flex flex-wrap gap-3">
          <form onSubmit={addDraft} className="flex min-w-[220px] flex-1 gap-2">
            <Input className="field-glass h-9" value={draft} onChange={(e) => setDraft(e.target.value)} placeholder="Draft item" />
            <Button type="submit" size="sm" disabled={busy || !draft.trim()}>
              Add
            </Button>
          </form>
          <form onSubmit={addIssue} className="flex min-w-[220px] flex-1 gap-2">
            <select
              className="field-glass h-9 flex-1 rounded-md px-2 text-sm"
              value={issueN}
              onChange={(e) => setIssueN(e.target.value)}
            >
              <option value="">Link issue…</option>
              {(issues?.items ?? []).map((it) => (
                <option key={it.number} value={it.number}>
                  #{it.number} {it.title}
                </option>
              ))}
            </select>
            <Button type="submit" size="sm" variant="outline" disabled={busy || !issueN}>
              Link
            </Button>
          </form>
        </div>
      ) : null}

      <div className={cn('flex min-h-[28rem] gap-0 overflow-hidden rounded-[18px] border border-border/40', paneOpen && 'watch-complication')}>
        <div className={cn('min-w-0 flex-1 overflow-x-auto', paneOpen && 'max-w-[58%]')}>
      {activeLayout === 'table' ? (
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border/60 text-left text-xs text-muted-foreground">
                <th className="px-4 py-2">Title</th>
                <th className="px-4 py-2">Status</th>
              </tr>
            </thead>
            <tbody>
              {visibleItems.map((it) => (
                <tr key={it.id} className="border-b border-border/40">
                  <td className="px-4 py-2">
                    <ItemTitle org={org} slug={slug} item={it} onOpenIssue={openIssuePane} active={paneItemId === it.id} />
                  </td>
                  <td className="px-4 py-2">
                    {canCreate ? (
                      <select
                        className="field-glass h-8 rounded-md px-2 text-xs"
                        value={it.column}
                        onChange={(e) => void move(it, e.target.value)}
                      >
                        {data.columns.map((col) => (
                          <option key={col} value={col}>
                            {col}
                          </option>
                        ))}
                      </select>
                    ) : (
                      it.column
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : activeLayout === 'list' ? (
        <ul className="divide-y divide-border/60">
          {items.map((it) => (
            <li key={it.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
              <ItemTitle org={org} slug={slug} item={it} onOpenIssue={openIssuePane} active={paneItemId === it.id} />
              <Badge variant="outline">{it.column}</Badge>
            </li>
          ))}
        </ul>
      ) : (
        <div
          className="grid h-full min-h-[24rem] auto-cols-fr gap-3 p-3"
          style={{ gridTemplateColumns: `repeat(${Math.max(data.columns.length, 1)}, minmax(220px, 1fr))` }}
        >
          {data.columns.map((col) => {
            const cards = visibleItems.filter((it) => it.column === col)
            return (
              <div
                key={col}
                className="watch-complication flex min-h-64 flex-col rounded-[14px] p-3"
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => void onDrop(col, e)}
              >
                <div className="mb-2 flex items-center justify-between gap-2">
                  <p className="hud-label text-muted-foreground/70">
                    {col} · {cards.length}
                  </p>
                  {data.can_update ? (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button type="button" variant="ghost" size="icon" className="size-7 shrink-0">
                          <MoreHorizontal className="size-3.5" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onClick={() => void renameColumn(col)}>Rename</DropdownMenuItem>
                        <DropdownMenuItem onClick={() => void removeColumn(col)}>Remove</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  ) : null}
                </div>
                <ul className="flex flex-col gap-2">
                  {cards.map((it) => (
                    <li
                      key={it.id}
                      draggable={canCreate}
                      onDragStart={(e) => e.dataTransfer.setData('text/plain', String(it.id))}
                      className={cn(
                        'rounded-xl border px-3 py-2 transition-colors',
                        paneItemId === it.id
                          ? 'border-primary bg-primary/10'
                          : 'border-border/60 bg-background/40 hover:border-border',
                      )}
                    >
                      <ItemTitle org={org} slug={slug} item={it} onOpenIssue={openIssuePane} active={paneItemId === it.id} />
                      {it.labels?.length ? <XgitLabelRow labels={it.labels} className="mt-2" /> : null}
                      {canCreate ? (
                        <div className="mt-2 flex flex-wrap gap-1">
                          {data.columns
                            .filter((c) => c !== it.column)
                            .map((c) => (
                              <button
                                key={c}
                                type="button"
                                className="text-[10px] text-muted-foreground hover:text-foreground"
                                onClick={() => void move(it, c)}
                              >
                                → {c}
                              </button>
                            ))}
                        </div>
                      ) : null}
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
          {data.can_update ? (
            <div className="flex min-h-64 items-start p-3">
              <Button type="button" variant="outline" size="sm" className="w-full" onClick={() => void addColumn()}>
                <Plus className="mr-1 size-3.5" />
                Add column
              </Button>
            </div>
          ) : null}
        </div>
      )}
        </div>
        {issuePane}
      </div>
    </div>
  )
}

export function XgitUserProjectBoardPage() {
  const { n = '' } = useParams()
  const number = Number(n)
  const [searchParams, setSearchParams] = useSearchParams()
  const [draft, setDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const fetchBoard = useCallback(() => api.getUserWorkProject(number), [number])
  const { data, loading, error, reload } = usePollingData(fetchBoard, 10_000)

  if (!Number.isFinite(number) || number < 1) {
    return <p className="text-sm text-destructive">Project inválido.</p>
  }
  if (loading || !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  const items = data.items ?? []
  const views: WorkProjectView[] =
    data.views && data.views.length > 0
      ? data.views
      : [{ id: 'board', name: 'Board', layout: data.layout || 'board' }]
  const viewParam = searchParams.get('view')
  const activeView = views.find((v) => v.id === viewParam) ?? views[0]
  const activeLayout = activeView?.layout || 'board'
  const visibleItems = filterWorkItems(items, activeView?.filter)

  function setView(id: string) {
    const next = new URLSearchParams(searchParams)
    next.set('view', id)
    setSearchParams(next, { replace: true })
  }

  async function addDraft(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      await api.createUserWorkItem(number, { title: draft.trim() })
      setDraft('')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao adicionar')
    } finally {
      setBusy(false)
    }
  }

  async function move(item: WorkItem, column: string) {
    try {
      await api.patchUserWorkItem(number, item.id, { column })
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao mover')
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-sm text-muted-foreground">
        <Link to="/projects" className="hover:underline">
          Projects
        </Link>
        <span className="px-1.5">/</span>
        <span className="text-foreground">{data.title}</span>
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="font-display text-xl font-semibold">{data.title}</h2>
        <Badge variant={data.status === 'open' ? 'default' : 'outline'}>{data.status}</Badge>
      </div>
      <div className="flex flex-wrap items-center gap-1 border-b border-border/60 pb-2">
        {views.map((v) => (
          <Button
            key={v.id}
            type="button"
            size="sm"
            variant={activeView?.id === v.id ? 'default' : 'ghost'}
            onClick={() => setView(v.id)}
          >
            {v.name}
          </Button>
        ))}
      </div>
      {activeView?.filter ? (
        <p className="font-mono text-xs text-muted-foreground">
          Filter: <span className="text-foreground">{activeView.filter}</span>
        </p>
      ) : null}
      {data.can_update && data.status === 'open' ? (
        <form onSubmit={addDraft} className="flex max-w-md gap-2">
          <Input className="field-glass h-9" value={draft} onChange={(e) => setDraft(e.target.value)} placeholder="Draft item" />
          <Button type="submit" size="sm" disabled={busy || !draft.trim()}>
            Add
          </Button>
        </form>
      ) : null}
      {activeLayout === 'table' ? (
        <div className="watch-complication overflow-hidden rounded-[18px]">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border/60 text-left text-xs text-muted-foreground">
                <th className="px-4 py-2">Title</th>
                <th className="px-4 py-2">Status</th>
              </tr>
            </thead>
            <tbody>
              {visibleItems.map((it) => (
                <tr key={it.id} className="border-b border-border/40">
                  <td className="px-4 py-2 text-sm">{it.title}</td>
                  <td className="px-4 py-2">
                    {data.can_update ? (
                      <select
                        className="field-glass h-8 rounded-md px-2 text-xs"
                        value={it.column}
                        onChange={(e) => void move(it, e.target.value)}
                      >
                        {data.columns.map((col) => (
                          <option key={col} value={col}>
                            {col}
                          </option>
                        ))}
                      </select>
                    ) : (
                      it.column
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : activeLayout === 'list' ? (
        <ul className="watch-complication divide-y divide-border/60 overflow-hidden rounded-[18px]">
          {items.map((it) => (
            <li key={it.id} className="flex items-center justify-between gap-2 px-4 py-3 text-sm">
              <span>{it.title}</span>
              <Badge variant="outline">{it.column}</Badge>
            </li>
          ))}
        </ul>
      ) : (
        <div className="grid gap-3 md:grid-cols-3">
          {data.columns.map((col) => {
            const cards = visibleItems.filter((it) => it.column === col)
            return (
              <div key={col} className="watch-complication flex min-h-64 flex-col rounded-[14px] p-3">
                <p className="hud-label mb-2 text-muted-foreground/70">
                  {col} · {cards.length}
                </p>
                <ul className="flex flex-col gap-2">
                  {cards.map((it) => (
                    <li key={it.id} className="rounded-xl border border-border/60 bg-background/40 px-3 py-2 text-sm">
                      {it.title}
                    </li>
                  ))}
                </ul>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}

function ItemTitle({
  org,
  slug,
  item,
  onOpenIssue,
  active,
}: {
  org: string
  slug: string
  item: WorkItem
  onOpenIssue?: (item: WorkItem) => void
  active?: boolean
}) {
  if (item.issue) {
    if (onOpenIssue) {
      return (
        <button
          type="button"
          className={cn('w-full text-left text-sm hover:underline', active && 'font-medium text-primary')}
          onClick={() => onOpenIssue(item)}
        >
          #{item.issue} {item.title}
        </button>
      )
    }
    return (
      <Link to={xgitPath(`${org}/${slug}/issues/${item.issue}`)} className="text-sm hover:underline">
        #{item.issue} {item.title}
      </Link>
    )
  }
  if (item.mr) {
    return (
      <Link to={xgitPath(`${org}/${slug}/pulls/${item.mr}`)} className="text-sm hover:underline">
        PR #{item.mr} {item.title}
      </Link>
    )
  }
  return <p className="text-sm">{item.title}</p>
}
