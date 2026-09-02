import { type FormEvent, useCallback, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type DiscussionCategory, type ProjectRole } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { xgitPath } from '@/lib/xgit'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ForgeMarkdownComposer } from '@/components/forge-markdown-composer'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'

const ROLE_RANK: Record<ProjectRole, number> = {
  guest: 0,
  reporter: 1,
  developer: 2,
  maintainer: 3,
  owner: 4,
}

export function XgitDiscussionNewPage() {
  const { org = '', slug = '' } = useParams()
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { user } = useAuth()
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [category, setCategory] = useState(searchParams.get('category') || 'general')
  const [relatedIssue, setRelatedIssue] = useState('')
  const [pollOptions, setPollOptions] = useState(['', ''])
  const [busy, setBusy] = useState(false)

  const fetchProject = useCallback(() => api.getProject(`${org}/${slug}`), [org, slug])
  const fetchCategories = useCallback(() => api.listDiscussionCategories(`${org}/${slug}`), [slug])
  const { data: project } = usePollingData(fetchProject, 30_000)
  const { data: catData } = usePollingData(fetchCategories, 60_000)
  const myRole = project?.members?.find((m) => m.user_id === user?.id)?.role
  const canCreate =
    (isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'forge')) ||
    (myRole != null && ROLE_RANK[myRole] >= ROLE_RANK.reporter)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (!title.trim()) return
    setBusy(true)
    try {
      const payload: Parameters<typeof api.createDiscussion>[1] = {
        title: title.trim(),
        body: body.trim(),
        category,
      }
      const ri = Number(relatedIssue)
      if (ri > 0) payload.related_issue_number = ri
      if (category === 'poll') {
        const opts = pollOptions.map((o) => o.trim()).filter(Boolean)
        if (opts.length < 2) {
          toast.error('Poll precisa de pelo menos 2 opções')
          setBusy(false)
          return
        }
        payload.poll_options = opts
      }
      const disc = await api.createDiscussion(`${org}/${slug}`, payload)
      toast.success('Discussion criada')
      navigate(xgitPath(`${org}/${slug}/discussions/${disc.number}`))
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar discussion')
    } finally {
      setBusy(false)
    }
  }

  if (!canCreate) {
    return <p className="text-sm text-muted-foreground">Sem permissão para criar discussions.</p>
  }

  return (
    <div className="mx-auto max-w-3xl space-y-4">
      <p className="text-sm text-muted-foreground">
        <Link to={xgitPath(`${org}/${slug}/discussions`)} className="hover:underline">Discussions</Link>
        <span className="px-1.5">/</span>
        <span className="text-foreground">New discussion</span>
      </p>
      <h2 className="font-display text-xl font-semibold">New discussion</h2>
      <form onSubmit={(e) => void onSubmit(e)} className="watch-complication space-y-4 rounded-[18px] p-5">
        <div className="space-y-2">
          <Label htmlFor="disc-title">Title</Label>
          <Input id="disc-title" value={title} onChange={(e) => setTitle(e.target.value)} required />
        </div>
        <div className="space-y-2">
          <Label>Category</Label>
          <Select value={category} onValueChange={setCategory}>
            <SelectTrigger><SelectValue /></SelectTrigger>
            <SelectContent>
              {(catData?.items ?? []).map((c: DiscussionCategory) => (
                <SelectItem key={c.slug} value={c.slug}>{c.emoji} {c.label}</SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-2">
          <Label htmlFor="disc-body">Body</Label>
          <ForgeMarkdownComposer
            org={org}
            slug={slug}
            value={body}
            onChange={setBody}
            editorId="disc-body"
            placeholder="Descreva o tópico…"
            rows={8}
            members={project?.members ?? []}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="disc-related">Related issue (opcional)</Label>
          <Input id="disc-related" type="number" min={1} value={relatedIssue} onChange={(e) => setRelatedIssue(e.target.value)} placeholder="#" />
        </div>
        {category === 'poll' ? (
          <div className="space-y-2">
            <Label>Poll options</Label>
            {pollOptions.map((opt, i) => (
              <Input
                key={i}
                value={opt}
                onChange={(e) => {
                  const next = [...pollOptions]
                  next[i] = e.target.value
                  setPollOptions(next)
                }}
                placeholder={`Opção ${i + 1}`}
              />
            ))}
            {pollOptions.length < 10 ? (
              <Button type="button" variant="outline" size="sm" onClick={() => setPollOptions([...pollOptions, ''])}>
                Add option
              </Button>
            ) : null}
          </div>
        ) : null}
        <div className="flex gap-2">
          <Button type="submit" disabled={busy}>Create discussion</Button>
          <Button type="button" variant="ghost" asChild><Link to={xgitPath(`${org}/${slug}/discussions`)}>Cancel</Link></Button>
        </div>
      </form>
    </div>
  )
}
