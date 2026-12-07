import type { MouseEvent } from 'react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { CircleDot, GitFork, GitPullRequest, Pin, Star } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError, type Project } from '@/lib/api'
import { formatRelativeTime } from '@/lib/format'
import { languageColor, repoRef, xgitRepoPath } from '@/lib/xgit'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { cn } from '@/lib/utils'

export function RepoSpark({ values }: { values?: number[] }) {
  const pts = values ?? []
  if (pts.length === 0) return null
  const max = Math.max(1, ...pts)
  const w = 88
  const h = 28
  const step = w / Math.max(1, pts.length - 1)
  const d = pts
    .map((n, i) => `${i === 0 ? 'M' : 'L'}${(i * step).toFixed(1)},${(h - (n / max) * (h - 2) - 1).toFixed(1)}`)
    .join(' ')
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} className="text-[var(--safe)]" aria-hidden>
      <path d={d} fill="none" stroke="currentColor" strokeWidth="1.5" />
    </svg>
  )
}

export function LanguageDot({ name }: { name?: string }) {
  if (!name) return null
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
      <span className="size-2.5 rounded-full" style={{ background: languageColor(name) }} />
      {name}
    </span>
  )
}

export function TrackerCounts({ project }: { project: Project }) {
  const issues = project.open_issues ?? 0
  const prs = project.open_pull_requests ?? 0
  return (
    <span className="inline-flex items-center gap-3 text-xs text-muted-foreground">
      <span className="inline-flex items-center gap-1" title="Issues abertas">
        <CircleDot className="size-3.5" aria-hidden />
        {issues}
      </span>
      <span className="inline-flex items-center gap-1" title="Pull requests abertos">
        <GitPullRequest className="size-3.5" aria-hidden />
        {prs}
      </span>
    </span>
  )
}

export function StarButton({
  project,
  onChanged,
}: {
  project: Project
  onChanged?: (next: Project) => void
}) {
  async function toggle(e: MouseEvent) {
    e.preventDefault()
    e.stopPropagation()
    try {
      const next = await api.toggleProjectStar(repoRef(project.org, project.slug))
      onChanged?.(next)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao marcar estrela')
    }
  }
  return (
    <Button type="button" variant="outline" size="sm" className="h-8 gap-1.5 px-2" onClick={toggle}>
      <Star className={cn('size-3.5', project.starred && 'fill-current text-[var(--product)]')} />
      {project.star_count ?? 0}
    </Button>
  )
}

export function PinButton({
  project,
  onChanged,
}: {
  project: Project
  onChanged?: (next: Project) => void
}) {
  async function toggle(e: MouseEvent) {
    e.preventDefault()
    e.stopPropagation()
    try {
      const next = await api.toggleProjectPin(repoRef(project.org, project.slug))
      onChanged?.(next)
      toast.success(next.pinned ? 'Fixado no Overview' : 'Removido dos fixados')
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao fixar')
    }
  }
  return (
    <Button type="button" variant="outline" size="sm" className="h-8 gap-1.5 px-2" onClick={toggle}>
      <Pin className={cn('size-3.5', project.pinned && 'fill-current text-primary')} />
      {project.pinned ? 'Fixado' : 'Fixar'}
    </Button>
  )
}

export function ForkButton({
  project,
  onForked,
}: {
  project: Project
  onForked?: (next: Project) => void
}) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [orgs, setOrgs] = useState<{ slug: string; name: string }[]>([])
  const [org, setOrg] = useState('')
  const [slug, setSlug] = useState(project.slug)
  const [busy, setBusy] = useState(false)

  async function openDialog(e: MouseEvent) {
    e.preventDefault()
    e.stopPropagation()
    setSlug(project.slug)
    try {
      const res = await api.listForgeOrgs()
      const items = res.items ?? []
      setOrgs(items)
      setOrg(items[0]?.slug ?? '')
      setOpen(true)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao listar organizações')
    }
  }

  async function submit() {
    if (!org.trim()) {
      toast.error('Escolha a organização de destino')
      return
    }
    setBusy(true)
    try {
      const next = await api.forkProject(repoRef(project.org, project.slug), {
        org: org.trim(),
        slug: slug.trim() || undefined,
      })
      setOpen(false)
      toast.success(`Fork criado: ${next.full_name || `${next.org}/${next.slug}`}`)
      onForked?.(next)
      navigate(xgitRepoPath(next.org, next.slug))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar fork')
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <Button type="button" variant="outline" size="sm" className="h-8 gap-1.5 px-2" onClick={openDialog}>
        <GitFork className="size-3.5" />
        Fork
        <span className="text-muted-foreground">{project.fork_count ?? 0}</span>
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Criar fork</DialogTitle>
          </DialogHeader>
          <p className="text-sm text-muted-foreground">
            Cópia bare de{' '}
            <span className="font-medium text-foreground">
              {project.full_name || `${project.org}/${project.slug}`}
            </span>
          </p>
          <div className="flex flex-col gap-3">
            <label className="flex flex-col gap-1.5 text-sm">
              Organização
              <Select value={org} onValueChange={setOrg}>
                <SelectTrigger>
                  <SelectValue placeholder="Org destino" />
                </SelectTrigger>
                <SelectContent>
                  {orgs.map((o) => (
                    <SelectItem key={o.slug} value={o.slug}>
                      {o.slug}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </label>
            <label className="flex flex-col gap-1.5 text-sm">
              Slug
              <Input value={slug} onChange={(e) => setSlug(e.target.value)} placeholder={project.slug} />
            </label>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={busy}>
              Cancelar
            </Button>
            <Button type="button" onClick={() => void submit()} disabled={busy || !org}>
              {busy ? 'A criar…' : 'Criar fork'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

export function PopularRepoCard({ project }: { project: Project }) {
  return (
    <Link
      to={xgitRepoPath(project.org, project.slug)}
      className="watch-complication flex flex-col gap-2 rounded-[18px] p-4 hover:bg-white/6"
    >
      <div className="flex items-center justify-between gap-2">
        <span className="truncate font-medium text-primary">{project.full_name || `${project.org}/${project.slug}`}</span>
        <span className="flex shrink-0 items-center gap-1.5">
          {project.pinned ? <Pin className="size-3.5 fill-current text-primary" aria-label="Fixado" /> : null}
          <Badge variant="outline">{project.visibility}</Badge>
        </span>
      </div>
      <p className="line-clamp-2 min-h-10 text-xs text-muted-foreground">{project.description || project.name}</p>
      <div className="mt-auto flex flex-wrap items-center gap-3">
        <LanguageDot name={project.language} />
        <TrackerCounts project={project} />
        {(project.fork_count ?? 0) > 0 ? (
          <span className="inline-flex items-center gap-1 text-xs text-muted-foreground" title="Forks">
            <GitFork className="size-3.5" aria-hidden />
            {project.fork_count}
          </span>
        ) : null}
      </div>
    </Link>
  )
}

export function RepoListRow({
  project,
  onStarred,
}: {
  project: Project
  onStarred?: (next: Project) => void
}) {
  const updated = project.last_commit_at || project.updated_at
  return (
    <div className="flex flex-wrap items-start justify-between gap-4 border-b border-border/60 py-5">
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <Link to={xgitRepoPath(project.org, project.slug)} className="font-medium text-primary hover:underline">
            {project.full_name || `${project.org}/${project.slug}`}
          </Link>
          <Badge variant="outline">{project.visibility}</Badge>
        </div>
        <p className="mt-1 max-w-2xl text-sm text-muted-foreground">{project.description || project.name}</p>
        <div className="mt-2 flex flex-wrap items-center gap-3">
          <LanguageDot name={project.language} />
          <TrackerCounts project={project} />
          <span className="text-xs text-muted-foreground">Atualizado {formatRelativeTime(updated)}</span>
        </div>
      </div>
      <div className="flex items-center gap-3">
        <StarButton project={project} onChanged={onStarred} />
        <RepoSpark values={project.spark} />
      </div>
    </div>
  )
}
