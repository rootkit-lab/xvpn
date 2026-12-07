import { memo, useEffect, useMemo, useState, type ReactNode } from 'react'
import Markdown, { type Components } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import rehypeRaw from 'rehype-raw'
import rehypeSanitize, { defaultSchema } from 'rehype-sanitize'
import rehypeSlug from 'rehype-slug'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { MarkdownMonacoBlock } from '@/components/markdown-monaco-block'
import { MarkdownCodeActionsProvider } from '@/components/markdown-code-actions'
import { getToken } from '@/lib/api'
import { cn } from '@/lib/utils'

const sanitize = {
  ...defaultSchema,
  tagNames: [...(defaultSchema.tagNames ?? []), 'img'],
  attributes: {
    ...defaultSchema.attributes,
    img: ['src', 'alt', 'title', 'width', 'height', 'align'],
    p: [...(defaultSchema.attributes?.p ?? []), ['align']],
    div: [...(defaultSchema.attributes?.div ?? []), ['align']],
    h1: [...(defaultSchema.attributes?.h1 ?? []), 'id'],
    h2: [...(defaultSchema.attributes?.h2 ?? []), 'id'],
    h3: [...(defaultSchema.attributes?.h3 ?? []), 'id'],
    h4: [...(defaultSchema.attributes?.h4 ?? []), 'id'],
  },
}

export type MarkdownResolveCtx = {
  /** org/slug do projeto (ex.: xcorp/xvpn) */
  projectSlug: string
  /** ref git (branch/sha) */
  ref: string
  /** diretório do .md (vazio = raiz) para paths relativos */
  baseDir?: string
}

function safeUrl(url: string): string {
  const u = url.trim()
  if (!u) {
    return ''
  }
  if (/^(https?:|mailto:|#|\/|\.)/i.test(u)) {
    return u
  }
  return ''
}

/** Junta baseDir + path relativo estilo GitHub (./docs/a.png, ../x.svg). */
export function joinMarkdownPath(baseDir: string, rel: string): string {
  const cleanRel = rel.replace(/^\.\//, '')
  if (cleanRel.startsWith('/')) {
    return cleanRel.replace(/^\/+/, '')
  }
  const parts = [...(baseDir || '').split('/').filter(Boolean), ...cleanRel.split('/')]
  const out: string[] = []
  for (const p of parts) {
    if (p === '.' || p === '') continue
    if (p === '..') {
      out.pop()
      continue
    }
    out.push(p)
  }
  return out.join('/')
}

export function projectRawURL(ctx: MarkdownResolveCtx, filePath: string): string {
  const q = new URLSearchParams({ path: filePath, ref: ctx.ref || 'HEAD' })
  return `/api/projects/${ctx.projectSlug}/raw?${q}`
}

export function resolveMarkdownURL(href: string, ctx?: MarkdownResolveCtx): string {
  const u = safeUrl(href)
  if (!u || !ctx) return u
  if (/^(https?:|mailto:|#)/i.test(u)) return u
  if (u.startsWith('/api/')) return u
  const path = joinMarkdownPath(ctx.baseDir || '', u)
  if (!path) return u
  return projectRawURL(ctx, path)
}

function stripNode<T extends object>(props: T & { node?: unknown }): Omit<T, 'node'> {
  const { node: _node, ...rest } = props
  return rest
}

function withClass<T extends { className?: string; node?: unknown }>(props: T, extra: string) {
  const rest = stripNode(props)
  return { ...rest, className: cn(extra, rest.className) }
}

function AuthMarkdownImage({
  src,
  alt,
  className,
}: {
  src?: string
  alt?: string
  className?: string
}) {
  const [blobSrc, setBlobSrc] = useState<string | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!src || /^(https?:|data:)/i.test(src)) {
      setBlobSrc(src || null)
      return
    }
    let revoked: string | null = null
    let cancelled = false
    const token = getToken()
    void fetch(src, {
      credentials: 'include',
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
      .then(async (res) => {
        if (!res.ok) throw new Error(String(res.status))
        const blob = await res.blob()
        if (cancelled) return
        revoked = URL.createObjectURL(blob)
        setBlobSrc(revoked)
      })
      .catch(() => {
        if (!cancelled) setFailed(true)
      })
    return () => {
      cancelled = true
      if (revoked) URL.revokeObjectURL(revoked)
    }
  }, [src])

  if (failed || !src) {
    return alt ? <span className="text-muted-foreground italic">[{alt}]</span> : null
  }
  if (!blobSrc) {
    return <span className="inline-block h-24 w-full max-w-md animate-pulse rounded-lg bg-muted/40" aria-hidden />
  }
  return <img src={blobSrc} alt={alt ?? ''} className={className} />
}

function buildComponents(ctx?: MarkdownResolveCtx): Components {
  return {
    h1: (props) => (
      <h1
        {...withClass(
          props,
          'mt-2 mb-4 scroll-mt-20 border-b border-border/50 pb-2 font-display text-3xl font-semibold tracking-tight first:mt-0',
        )}
      />
    ),
    h2: (props) => (
      <h2
        {...withClass(
          props,
          'mt-10 mb-3 scroll-mt-20 border-b border-border/40 pb-1.5 font-display text-xl font-semibold first:mt-0',
        )}
      />
    ),
    h3: (props) => (
      <h3 {...withClass(props, 'mt-6 mb-2 scroll-mt-20 font-display text-lg font-semibold')} />
    ),
    h4: (props) => <h4 {...withClass(props, 'mt-4 mb-2 scroll-mt-20 font-semibold')} />,
    p: (props) => <p {...withClass(props, 'my-3 leading-7 [&[align=center]]:text-center')} />,
    a: (props) => {
      const href = resolveMarkdownURL(props.href || '', ctx)
      const isHttp = href.startsWith('http')
      const isMd = /\.md(#|$)/i.test(href) || href.startsWith('#')
      return (
        <a
          {...withClass(props, 'text-primary underline-offset-2 hover:underline')}
          href={href || undefined}
          target={isHttp && !isMd ? '_blank' : undefined}
          rel={isHttp && !isMd ? 'noopener noreferrer' : undefined}
        />
      )
    },
    ul: (props) => <ul {...withClass(props, 'my-3 list-disc space-y-1.5 pl-6')} />,
    ol: (props) => <ol {...withClass(props, 'my-3 list-decimal space-y-1.5 pl-6')} />,
    li: (props) => <li {...withClass(props, 'leading-7')} />,
    blockquote: (props) => (
      <blockquote {...withClass(props, 'my-4 border-l-4 border-primary/40 pl-4 text-muted-foreground')} />
    ),
    hr: (props) => <hr {...withClass(props, 'my-8 border-border/70')} />,
    strong: (props) => <strong {...withClass(props, 'font-semibold text-foreground')} />,
    code: (props) => {
      const isBlock = Boolean(props.className?.includes('language-'))
      if (isBlock) {
        // `pre` wraps the fence; keep token styling minimal inside Monaco path.
        return <code {...withClass(props, 'font-mono text-[0.85em]')} />
      }
      return (
        <code
          {...withClass(props, 'rounded-md bg-muted/60 px-1.5 py-0.5 font-mono text-[0.85em]')}
        />
      )
    },
    pre: (props) => (
      <MarkdownMonacoBlock className={props.className}>{props.children}</MarkdownMonacoBlock>
    ),
    table: (props) => (
      <div className="my-4 overflow-x-auto rounded-xl border border-border/60">
        <table {...withClass(props, 'w-full border-collapse text-sm')} />
      </div>
    ),
    thead: (props) => <thead {...withClass(props, 'bg-muted/40')} />,
    th: (props) => (
      <th {...withClass(props, 'border border-border/50 px-3 py-2 text-left font-medium')} />
    ),
    td: (props) => <td {...withClass(props, 'border border-border/40 px-3 py-2 align-top')} />,
    img: (props) => {
      const src = resolveMarkdownURL(props.src || '', ctx)
      return (
        <AuthMarkdownImage
          src={src}
          alt={props.alt ?? ''}
          className={cn('mx-auto my-6 max-h-[28rem] w-auto max-w-full object-contain', props.className)}
        />
      )
    },
  }
}

type TocItem = { id: string; text: string; level: number }

function extractToc(text: string): TocItem[] {
  const out: TocItem[] = []
  const re = /^(#{1,3})\s+(.+)$/gm
  let m: RegExpExecArray | null
  while ((m = re.exec(text))) {
    const level = m[1].length
    const raw = m[2].replace(/#+$/, '').trim()
    const textOnly = raw.replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/[*_`]/g, '')
    const id = textOnly
      .toLowerCase()
      .normalize('NFD')
      .replace(/\p{M}/gu, '')
      .replace(/[^a-z0-9\s-]/g, '')
      .trim()
      .replace(/\s+/g, '-')
    if (id) out.push({ id, text: textOnly, level })
  }
  return out
}

export const MarkdownPreview = memo(function MarkdownPreview({
  text,
  resolve,
  showToc = false,
  applyRef,
}: {
  text: string
  resolve?: MarkdownResolveCtx
  showToc?: boolean
  /** Branch/ref para o botão Aplicar (ex.: source_branch da PR). */
  applyRef?: string
}) {
  const components = useMemo(() => buildComponents(resolve), [resolve])
  const toc = useMemo(() => (showToc ? extractToc(text) : []), [showToc, text])

  if (!text.trim()) {
    return <p className="text-sm text-muted-foreground">Nada para pré-visualizar.</p>
  }

  const body = (
    <div className="xgit-md max-w-none text-[15px] text-foreground/90">
      <Markdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={[rehypeRaw, rehypeSlug, [rehypeSanitize, sanitize]]}
        urlTransform={safeUrl}
        components={components}
      >
        {text}
      </Markdown>
    </div>
  )

  const wrapped = (
    <MarkdownCodeActionsProvider projectSlug={resolve?.projectSlug} gitRef={applyRef}>
      {body}
    </MarkdownCodeActionsProvider>
  )

  if (!showToc || toc.length < 3) {
    return wrapped
  }

  return (
    <div className="flex flex-col gap-8 lg:flex-row lg:items-start">
      <nav className="order-last w-full shrink-0 lg:order-first lg:sticky lg:top-4 lg:w-52">
        <p className="hud-label mb-2 text-muted-foreground/70">Neste documento</p>
        <ul className="flex flex-col gap-1 border-l border-border/50 text-sm">
          {toc.map((item) => (
            <li key={item.id} style={{ paddingLeft: `${(item.level - 1) * 0.75 + 0.75}rem` }}>
              <a href={`#${item.id}`} className="block py-0.5 text-muted-foreground hover:text-foreground">
                {item.text}
              </a>
            </li>
          ))}
        </ul>
      </nav>
      <div className="min-w-0 flex-1">{wrapped}</div>
    </div>
  )
})

export function MarkdownDoc({
  text,
  label,
  trailing,
  defaultTab = 'md',
  resolve,
  showToc,
}: {
  text: string
  label?: string
  trailing?: ReactNode
  defaultTab?: 'md' | 'txt'
  resolve?: MarkdownResolveCtx
  showToc?: boolean
}) {
  return (
    <Tabs defaultValue={defaultTab} className="gap-0">
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border/60 px-3 py-1.5">
        {label ? <p className="hud-label text-muted-foreground/70">{label}</p> : <span />}
        <div className="flex items-center gap-2">
          <TabsList variant="line">
            <TabsTrigger value="md">Markdown</TabsTrigger>
            <TabsTrigger value="txt">Texto</TabsTrigger>
          </TabsList>
          {trailing}
        </div>
      </div>
      <TabsContent value="md" className="p-6">
        <MarkdownPreview text={text} resolve={resolve} showToc={showToc} />
      </TabsContent>
      <TabsContent value="txt">
        <pre className="overflow-x-auto p-5 font-mono text-xs leading-relaxed whitespace-pre-wrap">{text}</pre>
      </TabsContent>
    </Tabs>
  )
}
