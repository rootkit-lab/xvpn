import { type FormEvent, useCallback, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { FolderKanban, LayoutGrid, List, Table2 } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type WorkProjectTemplate } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { usePollingData } from '@/hooks/use-polling-data'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

const TEMPLATES: { id: WorkProjectTemplate; title: string; icon: typeof Table2 }[] = [
  { id: 'kanban', title: 'Kanban', icon: LayoutGrid },
  { id: 'table', title: 'Table', icon: Table2 },
  { id: 'list', title: 'List', icon: List },
]

export function XgitUserProjectsPage() {
  const navigate = useNavigate()
  const [status, setStatus] = useState<'open' | 'closed'>('open')
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState('')
  const [template, setTemplate] = useState<WorkProjectTemplate>('kanban')
  const [busy, setBusy] = useState(false)
  const fetchBoards = useCallback(
    () => api.listUserWorkProjects({ status, q: q.trim() || undefined }),
    [status, q],
  )
  const { data, loading, error, reload } = usePollingData(fetchBoards, 15_000)

  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    try {
      const wp = await api.createUserWorkProject({ title: title.trim(), template })
      toast.success(`Project #${wp.number} criado`)
      setOpen(false)
      setTitle('')
      reload()
      navigate(`/projects/${wp.number}`)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar project')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-display text-xl font-semibold">Projects</h2>
        <Button type="button" className="btn-glow" onClick={() => setOpen(true)}>
          New project
        </Button>
      </div>
      <Input
        className="field-glass h-9"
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
          <Button
            type="button"
            size="sm"
            variant={status === 'closed' ? 'default' : 'ghost'}
            onClick={() => setStatus('closed')}
          >
            Closed
          </Button>
        </div>
        {loading || !data ? (
          error ? (
            <p className="p-5 text-sm text-destructive">{error}</p>
          ) : (
            <Skeleton className="m-5 h-24" />
          )
        ) : (data.items ?? []).length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-4 py-16 text-center">
            <FolderKanban className="size-10 text-muted-foreground/50" />
            <p className="text-sm font-medium">No projects yet</p>
            <p className="text-xs text-muted-foreground">Crie um project de perfil ou um board num repositório.</p>
            <Button type="button" className="btn-glow" onClick={() => setOpen(true)}>
              New project
            </Button>
          </div>
        ) : (
          <ul className="divide-y divide-border/60">
            {data.items.map((wp) => {
              const to = wp.repo
                ? xgitPath(`${wp.repo}/projects/${wp.number}`)
                : `/projects/${wp.number}`
              return (
                <li key={`${wp.repo ?? 'user'}-${wp.number}`}>
                  <Link to={to} className="flex flex-wrap items-start justify-between gap-3 px-4 py-3 hover:bg-muted/20">
                    <div>
                      <p className="text-sm font-medium">{wp.title}</p>
                      <p className="text-xs text-muted-foreground">
                        #{wp.number}
                        {wp.repo ? ` · ${wp.repo}` : ' · perfil'}
                        {' · '}
                        {(wp.views?.length ?? 0) > 0 ? `${wp.views!.length} views` : wp.layout}
                        {' · '}
                        {wp.item_count} items · {formatRelativeTime(wp.updated_at)}
                      </p>
                    </div>
                    <Badge variant={wp.status === 'open' ? 'default' : 'outline'}>{wp.status}</Badge>
                  </Link>
                </li>
              )
            })}
          </ul>
        )}
      </div>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Create project</DialogTitle>
            <DialogDescription>
              Project de perfil com várias views (Board, Table, List) sobre os mesmos items.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <Input
              className="field-glass"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Project name"
              required
            />
            <div className="grid gap-2 sm:grid-cols-3">
              {TEMPLATES.map((tpl) => (
                <button
                  key={tpl.id}
                  type="button"
                  onClick={() => setTemplate(tpl.id)}
                  className={`flex flex-col items-center gap-2 rounded-xl border px-3 py-4 text-sm ${
                    template === tpl.id ? 'border-primary bg-primary/10' : 'border-border/60 hover:bg-muted/20'
                  }`}
                >
                  <tpl.icon className="size-5" />
                  {tpl.title}
                </button>
              ))}
            </div>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>
                Cancel
              </Button>
              <Button type="submit" disabled={busy || !title.trim()}>
                {busy ? 'Creating…' : 'Create'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
