import {
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from 'react'
import {
  Bold,
  Code,
  Heading,
  Italic,
  Link as LinkIcon,
  List,
  ListChecks,
  ListOrdered,
  Paperclip,
  Quote,
} from 'lucide-react'
import { api, type ProjectMember } from '@/lib/api'
import { autolinkForgeMarkdown } from '@/lib/forge-autolink'
import {
  detectTrigger,
  filterMembers,
  filterRefs,
  filterSlashCommands,
  FORGE_AGENTS,
  handleTriggerKey,
  insertTriggerSelection,
  type ActiveTrigger,
} from '@/lib/forge-markdown-trigger'
import { MarkdownPreview } from '@/components/markdown-doc'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'

export type ForgeComposerFeatures = {
  at?: boolean
  slash?: boolean
  hash?: boolean
}

export type ForgeMarkdownComposerProps = {
  value: string
  onChange: (value: string) => void
  org: string
  slug: string
  placeholder?: string
  rows?: number
  minHeight?: string
  editorId?: string
  members?: ProjectMember[]
  features?: ForgeComposerFeatures
  previewAutolink?: boolean
  showToolbar?: boolean
  showFooter?: boolean
  className?: string
}

type Suggestion = { id: string; primary: string; secondary?: string; insert: string }

function insertAround(el: HTMLTextAreaElement, before: string, after = '', placeholder = 'texto') {
  const start = el.selectionStart
  const end = el.selectionEnd
  const selected = el.value.slice(start, end) || placeholder
  const next = el.value.slice(0, start) + before + selected + after + el.value.slice(end)
  const cursor = start + before.length + selected.length + after.length
  return { next, cursor }
}

export function ForgeMarkdownComposer({
  value,
  onChange,
  org,
  slug,
  placeholder = 'Write markdown…',
  rows = 6,
  minHeight = 'min-h-36',
  editorId,
  members = [],
  features = { at: true, slash: true, hash: true },
  previewAutolink = true,
  showToolbar = true,
  showFooter = false,
  className,
}: ForgeMarkdownComposerProps) {
  const autoId = useId().replace(/:/g, '')
  const textareaId = editorId ?? `forge-md-${autoId}`
  const [tab, setTab] = useState<'write' | 'preview'>('write')
  const [trigger, setTrigger] = useState<ActiveTrigger | null>(null)
  const [suggestions, setSuggestions] = useState<Suggestion[]>([])
  const [highlight, setHighlight] = useState(0)
  const [issueCache, setIssueCache] = useState<{ number: number; title: string }[]>([])
  const [mrCache, setMrCache] = useState<{ number: number; title: string }[]>([])
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const hashTimer = useRef<number | null>(null)
  const repo = `${org}/${slug}`

  const enabled = useMemo(
    () => ({
      at: features.at !== false,
      slash: features.slash !== false,
      hash: features.hash !== false,
    }),
    [features],
  )

  const refreshSuggestions = useCallback(
    (active: ActiveTrigger | null) => {
      if (!active) {
        setSuggestions([])
        return
      }
      if (active.kind === '@' && enabled.at) {
        setSuggestions(filterMembers(members, FORGE_AGENTS, active.query))
        return
      }
      if (active.kind === '/' && enabled.slash) {
        setSuggestions(filterSlashCommands(active.query))
        return
      }
      if (active.kind === '#' && enabled.hash) {
        setSuggestions(filterRefs(issueCache, mrCache, active.query))
      }
    },
    [enabled, issueCache, members, mrCache],
  )

  useEffect(() => {
    refreshSuggestions(trigger)
  }, [trigger, refreshSuggestions])

  useEffect(() => {
    if (!trigger || trigger.kind !== '#' || !enabled.hash) return
    if (hashTimer.current) window.clearTimeout(hashTimer.current)
    hashTimer.current = window.setTimeout(() => {
      void (async () => {
        try {
          const q = trigger.query.trim()
          const [issues, mrs] = await Promise.all([
            api.listIssues(repo, { q: q || undefined, sort: 'updated' }),
            api.listMergeRequests(repo, { q: q || undefined, sort: 'updated' }),
          ])
          setIssueCache(issues.items ?? [])
          setMrCache(mrs.items ?? [])
        } catch {
          /* keep cache */
        }
      })()
    }, 250)
    return () => {
      if (hashTimer.current) window.clearTimeout(hashTimer.current)
    }
  }, [enabled.hash, repo, trigger])

  function syncTrigger() {
    const el = textareaRef.current
    if (!el) return
    const active = detectTrigger(value, el.selectionStart)
    if (!active) {
      setTrigger(null)
      setHighlight(0)
      return
    }
    if (
      (active.kind === '@' && !enabled.at) ||
      (active.kind === '/' && !enabled.slash) ||
      (active.kind === '#' && !enabled.hash)
    ) {
      setTrigger(null)
      return
    }
    setTrigger(active)
    setHighlight(0)
  }

  function applyWrap(before: string, after = '', ph?: string) {
    const el = textareaRef.current
    if (!el) {
      onChange(value + before + (ph ?? '') + after)
      return
    }
    const { next, cursor } = insertAround(el, before, after, ph)
    onChange(next)
    requestAnimationFrame(() => {
      el.focus()
      el.setSelectionRange(cursor, cursor)
    })
  }

  function pickSuggestion(item: Suggestion) {
    const el = textareaRef.current
    if (!el || !trigger) return
    const { text, caret } = insertTriggerSelection(value, trigger, el.selectionStart, item.insert)
    onChange(text)
    setTrigger(null)
    setSuggestions([])
    requestAnimationFrame(() => {
      el.focus()
      el.setSelectionRange(caret, caret)
    })
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (!trigger || suggestions.length === 0) return
    const result = handleTriggerKey(e.key, true, highlight, suggestions.length)
    if (result.action === 'move') {
      e.preventDefault()
      setHighlight(result.highlight)
      return
    }
    if (result.action === 'close') {
      e.preventDefault()
      setTrigger(null)
      setSuggestions([])
      return
    }
    if (result.action === 'select') {
      e.preventDefault()
      pickSuggestion(suggestions[highlight])
    }
  }

  const previewText =
    previewAutolink && org && slug ? autolinkForgeMarkdown(value, org, slug) : value

  return (
    <div className={cn('watch-complication overflow-hidden rounded-[18px]', className)}>
      <div className="flex flex-wrap items-center gap-1 border-b border-border/60 px-2 py-1">
        <Button type="button" size="sm" variant={tab === 'write' ? 'default' : 'ghost'} onClick={() => setTab('write')}>
          Write
        </Button>
        <Button type="button" size="sm" variant={tab === 'preview' ? 'default' : 'ghost'} onClick={() => setTab('preview')}>
          Preview
        </Button>
        {showToolbar ? (
          <div className="ml-auto flex flex-wrap gap-0.5">
            <IconBtn label="Heading" onClick={() => applyWrap('## ', '', 'Heading')}>
              <Heading className="size-3.5" />
            </IconBtn>
            <IconBtn label="Bold" onClick={() => applyWrap('**', '**')}>
              <Bold className="size-3.5" />
            </IconBtn>
            <IconBtn label="Italic" onClick={() => applyWrap('*', '*')}>
              <Italic className="size-3.5" />
            </IconBtn>
            <IconBtn label="Quote" onClick={() => applyWrap('> ', '')}>
              <Quote className="size-3.5" />
            </IconBtn>
            <IconBtn label="Code" onClick={() => applyWrap('`', '`')}>
              <Code className="size-3.5" />
            </IconBtn>
            <IconBtn label="Link" onClick={() => applyWrap('[', '](url)', 'link')}>
              <LinkIcon className="size-3.5" />
            </IconBtn>
            <IconBtn label="List" onClick={() => applyWrap('- ', '')}>
              <List className="size-3.5" />
            </IconBtn>
            <IconBtn label="Numbered" onClick={() => applyWrap('1. ', '')}>
              <ListOrdered className="size-3.5" />
            </IconBtn>
            <IconBtn label="Checklist" onClick={() => applyWrap('- [ ] ', '')}>
              <ListChecks className="size-3.5" />
            </IconBtn>
          </div>
        ) : null}
      </div>
      {tab === 'write' ? (
        <div className="relative">
          <Textarea
            id={textareaId}
            ref={textareaRef}
            className={cn('rounded-none border-0', minHeight)}
            value={value}
            onChange={(e) => {
              onChange(e.target.value)
              requestAnimationFrame(syncTrigger)
            }}
            onClick={syncTrigger}
            onKeyUp={syncTrigger}
            onKeyDown={onKeyDown}
            placeholder={placeholder}
            rows={rows}
          />
          {trigger && suggestions.length > 0 ? (
            <ul
              className="absolute bottom-2 left-2 z-10 max-h-40 w-[min(100%,18rem)] overflow-y-auto rounded-md border border-border bg-popover py-1 text-xs shadow-md"
              role="listbox"
            >
              {suggestions.map((item, i) => (
                <li key={item.id}>
                  <button
                    type="button"
                    role="option"
                    aria-selected={i === highlight}
                    className={cn(
                      'flex w-full flex-col px-3 py-1.5 text-left hover:bg-muted/60',
                      i === highlight && 'bg-muted/80',
                    )}
                    onMouseDown={(e) => {
                      e.preventDefault()
                      pickSuggestion(item)
                    }}
                    onMouseEnter={() => setHighlight(i)}
                  >
                    <span className="font-medium">{item.primary}</span>
                    {item.secondary ? <span className="truncate text-muted-foreground">{item.secondary}</span> : null}
                  </button>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
      ) : (
        <div className={cn('p-4', minHeight)}>
          {value.trim() ? (
            <MarkdownPreview text={previewText} />
          ) : (
            <p className="text-sm text-muted-foreground">Nothing to preview</p>
          )}
        </div>
      )}
      {showFooter ? (
        <p className="flex items-center gap-2 border-t border-border/60 px-3 py-2 text-xs text-muted-foreground">
          <Paperclip className="size-3.5" />
          Markdown · triggers <code className="text-[10px]">@</code> <code className="text-[10px]">/</code>{' '}
          <code className="text-[10px]">#</code>
        </p>
      ) : null}
    </div>
  )
}

function IconBtn({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      onClick={onClick}
      className={cn('rounded-md p-1.5 text-muted-foreground hover:bg-muted/40 hover:text-foreground')}
    >
      {children}
    </button>
  )
}

/** Prevent form submit when picking from dropdown via Enter. */
export function forgeComposerFormGuard(e: FormEvent) {
  const target = e.target as HTMLElement | null
  if (target?.closest('[role="listbox"]')) {
    e.preventDefault()
  }
}
