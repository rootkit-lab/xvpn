import { useEffect, useId, useMemo, useState, type ReactNode } from 'react'
import Editor from '@monaco-editor/react'
import { Check, Copy, Play, Undo2 } from 'lucide-react'
import { toast } from 'sonner'
import { api, ApiError } from '@/lib/api'
import { defineIhuullTheme, languageForPath } from '@/lib/monaco'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  pathFromFenceInfo,
  useMarkdownCodeActions,
} from '@/components/markdown-code-actions'

const LANG_ALIASES: Record<string, string> = {
  go: 'go',
  golang: 'go',
  ts: 'typescript',
  typescript: 'typescript',
  tsx: 'typescript',
  js: 'javascript',
  javascript: 'javascript',
  jsx: 'javascript',
  json: 'json',
  md: 'markdown',
  markdown: 'markdown',
  yml: 'yaml',
  yaml: 'yaml',
  py: 'python',
  python: 'python',
  sh: 'shell',
  bash: 'shell',
  shell: 'shell',
  rs: 'rust',
  rust: 'rust',
  css: 'css',
  scss: 'scss',
  html: 'html',
  sql: 'sql',
  toml: 'ini',
  diff: 'plaintext',
  text: 'plaintext',
  plaintext: 'plaintext',
}

/** Info string do fence (`go`, `path/file.go`, `12:40:path`, `language-tsx`). */
export function languageForFenceInfo(info: string): { language: string; label: string } {
  let raw = info.trim()
  if (raw.startsWith('language-')) raw = raw.slice('language-'.length)
  raw = raw.replace(/^`+|`+$/g, '').trim()
  if (!raw) return { language: 'plaintext', label: '' }

  const lined = /^(\d+):(\d+):(.+)$/.exec(raw)
  if (lined) {
    const path = lined[3].trim()
    return { language: languageForPath(path), label: path }
  }

  const label = raw
  if (raw.includes('/') || (raw.includes('.') && !LANG_ALIASES[raw.toLowerCase()])) {
    return { language: languageForPath(raw), label }
  }
  const key = raw.toLowerCase()
  return { language: LANG_ALIASES[key] || key, label }
}

function codeFromChildren(children: ReactNode): string {
  if (typeof children === 'string') return children.replace(/\n$/, '')
  if (Array.isArray(children)) return children.map(codeFromChildren).join('')
  if (children && typeof children === 'object' && 'props' in children) {
    const props = (children as { props?: { children?: ReactNode } }).props
    return codeFromChildren(props?.children)
  }
  return ''
}

function fenceMeta(children: ReactNode): { code: string; info: string } {
  if (children && typeof children === 'object' && 'props' in (children as object)) {
    const el = children as { props?: { className?: string; children?: ReactNode } }
    const cls = el.props?.className || ''
    const m = /\blanguage-([^\s]+)/.exec(cls)
    return { code: codeFromChildren(el.props?.children), info: m?.[1] || '' }
  }
  return { code: codeFromChildren(children), info: '' }
}

export function MarkdownMonacoBlock({
  children,
  className,
}: {
  children?: ReactNode
  className?: string
}) {
  const fenceId = useId()
  const actions = useMarkdownCodeActions()
  const { code, info } = useMemo(() => fenceMeta(children), [children])
  const { language, label } = useMemo(() => languageForFenceInfo(info), [info])
  const filePath = useMemo(() => pathFromFenceInfo(info) || (label.includes('/') || label.includes('.') ? label : ''), [info, label])
  const lines = Math.max(1, code.split('\n').length)
  const height = Math.min(320, Math.max(72, lines * 18 + 24))
  const [copied, setCopied] = useState(false)
  const [applying, setApplying] = useState(false)
  const [applied, setApplied] = useState(false)

  useEffect(() => {
    if (filePath && code) actions?.registerFence(fenceId, filePath, code)
  }, [actions, fenceId, filePath, code])

  async function onCopy() {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
      toast.success('Código copiado')
      window.setTimeout(() => setCopied(false), 1500)
    } catch {
      toast.error('Não foi possível copiar')
    }
  }

  async function onApply() {
    if (!actions?.projectSlug || !actions.ref || !filePath) {
      toast.error('Aplicar só está disponível na Conversation da PR (branch fonte)')
      return
    }
    const oldCode = actions.previousFenceCode(fenceId, filePath)
    if (!oldCode) {
      toast.error('Não há trecho anterior no mesmo path para substituir — use Copiar')
      return
    }
    setApplying(true)
    try {
      const blob = await api.getProjectBlob(actions.projectSlug, filePath, actions.ref)
      if (blob.binary) {
        toast.error('Ficheiro binário — não dá para aplicar')
        return
      }
      const content = blob.content ?? ''
      if (!content.includes(oldCode)) {
        toast.error('Trecho actual não encontrado no ficheiro (já aplicado ou desactualizado)')
        return
      }
      const next = content.replace(oldCode, code)
      if (next === content) {
        toast.error('Nada a alterar')
        return
      }
      const res = await api.putContents(actions.projectSlug, {
        path: filePath,
        ref: actions.ref,
        content: next,
        message: `fix: apply cursor suggestion for ${filePath}`,
      })
      setApplied(true)
      toast.success(`Aplicado · commit ${res.sha.slice(0, 7)} em ${res.branch}`)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao aplicar')
    } finally {
      setApplying(false)
    }
  }

  async function onRevert() {
    if (!actions?.projectSlug || !actions.ref || !filePath) {
      toast.error('Reverter só está disponível na Conversation da PR (branch fonte)')
      return
    }
    const oldCode = actions.previousFenceCode(fenceId, filePath)
    if (!oldCode) {
      toast.error('Não há trecho original registado para reverter')
      return
    }
    setApplying(true)
    try {
      const blob = await api.getProjectBlob(actions.projectSlug, filePath, actions.ref)
      if (blob.binary) {
        toast.error('Ficheiro binário — não dá para reverter')
        return
      }
      const content = blob.content ?? ''
      if (!content.includes(code)) {
        toast.error('Trecho aplicado não encontrado no ficheiro (já revertido ou modificado)')
        return
      }
      const next = content.replace(code, oldCode)
      if (next === content) {
        toast.error('Nada a alterar')
        return
      }
      const res = await api.putContents(actions.projectSlug, {
        path: filePath,
        ref: actions.ref,
        content: next,
        message: `revert: undo cursor suggestion for ${filePath}`,
      })
      setApplied(false)
      toast.success(`Revertido · commit ${res.sha.slice(0, 7)} em ${res.branch}`)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao reverter')
    } finally {
      setApplying(false)
    }
  }

  const canApply = Boolean(actions?.projectSlug && actions.ref && filePath)

  return (
    <div
      className={cn(
        'my-4 overflow-hidden rounded-xl border border-border/40 bg-[#14161c]',
        className,
      )}
    >
      <div className="flex items-center justify-between gap-2 border-b border-border/30 px-2 py-1">
        <span className="min-w-0 truncate px-1 font-mono text-[11px] text-muted-foreground">
          {label || language}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <span className="mr-1 hidden text-[10px] uppercase tracking-wide text-muted-foreground/70 sm:inline">
            {language}
          </span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
            onClick={() => void onCopy()}
          >
            {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
            Copiar
          </Button>
          {applied ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 gap-1 px-2 text-xs text-amber-400 hover:text-amber-300 hover:bg-amber-500/10"
              disabled={!canApply || applying}
              title="Reverte a sugestão aplicada de volta para o trecho anterior"
              onClick={() => void onRevert()}
            >
              <Undo2 className="size-3.5" />
              {applying ? 'A reverter…' : 'Reverter aplicação'}
            </Button>
          ) : (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
              disabled={!canApply || applying}
              title={
                canApply
                  ? 'Substitui o trecho anterior (mesmo path) no ficheiro da branch'
                  : 'Disponível na Conversation da PR com path no fence'
              }
              onClick={() => void onApply()}
            >
              <Play className="size-3.5" />
              {applying ? 'A aplicar…' : 'Aplicar'}
            </Button>
          )}
        </div>
      </div>
      <Editor
        height={`${height}px`}
        language={language}
        value={code}
        theme={defineIhuullTheme()}
        loading={
          <pre className="overflow-x-auto p-3 font-mono text-xs leading-relaxed text-foreground/90">
            {code}
          </pre>
        }
        options={{
          readOnly: true,
          domReadOnly: true,
          automaticLayout: true,
          minimap: { enabled: false },
          fontSize: 12,
          lineHeight: 18,
          fontFamily: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace",
          scrollBeyondLastLine: false,
          wordWrap: 'on',
          lineNumbers: lines > 3 ? 'on' : 'off',
          folding: false,
          renderLineHighlight: 'none',
          overviewRulerLanes: 0,
          hideCursorInOverviewRuler: true,
          scrollbar: {
            vertical: lines > 12 ? 'auto' : 'hidden',
            horizontal: 'auto',
            handleMouseWheel: true,
          },
          contextmenu: false,
          padding: { top: 6, bottom: 6 },
        }}
      />
    </div>
  )
}
