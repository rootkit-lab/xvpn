import { useMemo, useState } from 'react'
import { ChevronDown, ChevronRight, FileDiff } from 'lucide-react'
import { cn } from '@/lib/utils'
import { parseUnifiedPatch, type DiffLine, type DiffWordSpan } from '@/lib/unified-diff'
import type { MRDiffFile } from '@/lib/api'

function FileStatusLabel({ status }: { status: string }) {
  const s = (status || '').toLowerCase()
  if (s === 'added' || s === 'a') return <span className="text-safe">Added</span>
  if (s === 'deleted' || s === 'd' || s === 'removed') return <span className="text-destructive">Deleted</span>
  if (s === 'renamed' || s === 'r') return <span className="text-muted-foreground">Renamed</span>
  return <span className="text-muted-foreground">Modified</span>
}

function WordSpans({ spans, content }: { spans?: DiffWordSpan[]; content: string }) {
  if (!spans || spans.length === 0) return <>{content}</>
  return (
    <>
      {spans.map((s, i) =>
        s.changed ? (
          <span key={i} className="rounded-[2px] bg-black/15 dark:bg-white/15">
            {s.text}
          </span>
        ) : (
          <span key={i}>{s.text}</span>
        ),
      )}
    </>
  )
}

function DiffCodeLine({ line }: { line: DiffLine }) {
  if (line.kind === 'hunk') {
    return (
      <div className="flex bg-primary/10 font-mono text-[11px] leading-5 text-primary">
        <span className="w-12 shrink-0 select-none border-r border-border/40 px-1 text-right text-primary/70" />
        <span className="w-12 shrink-0 select-none border-r border-border/40 px-1 text-right text-primary/70" />
        <span className="w-5 shrink-0 select-none text-center text-primary/70"> </span>
        <span className="min-w-0 flex-1 whitespace-pre-wrap break-all px-2 py-0.5">{line.content}</span>
      </div>
    )
  }
  if (line.kind === 'meta') {
    return (
      <div className="flex font-mono text-[11px] leading-5 text-muted-foreground italic">
        <span className="w-12 shrink-0 border-r border-border/40" />
        <span className="w-12 shrink-0 border-r border-border/40" />
        <span className="w-5 shrink-0" />
        <span className="min-w-0 flex-1 px-2 py-0.5">{line.content}</span>
      </div>
    )
  }

  const rowClass =
    line.kind === 'add'
      ? 'bg-safe/15 text-foreground'
      : line.kind === 'del'
        ? 'bg-destructive/15 text-foreground'
        : 'bg-transparent'

  const marker = line.kind === 'add' ? '+' : line.kind === 'del' ? '−' : ' '
  const markerClass =
    line.kind === 'add' ? 'text-safe' : line.kind === 'del' ? 'text-destructive' : 'text-muted-foreground'

  return (
    <div className={cn('flex font-mono text-[11px] leading-5', rowClass)}>
      <span className="w-12 shrink-0 select-none border-r border-border/40 px-1 text-right text-muted-foreground tabular-nums">
        {line.oldLine ?? ''}
      </span>
      <span className="w-12 shrink-0 select-none border-r border-border/40 px-1 text-right text-muted-foreground tabular-nums">
        {line.newLine ?? ''}
      </span>
      <span className={cn('w-5 shrink-0 select-none text-center font-semibold', markerClass)}>{marker}</span>
      <span className="min-w-0 flex-1 whitespace-pre-wrap break-all px-2 py-0.5">
        <WordSpans spans={line.spans} content={line.content} />
      </span>
    </div>
  )
}

function FileDiffPanel({
  file,
  defaultOpen = true,
}: {
  file: MRDiffFile
  defaultOpen?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  const parsed = useMemo(() => parseUnifiedPatch(file.patch || ''), [file.patch])

  return (
    <section className="watch-complication overflow-hidden rounded-[18px]">
      <button
        type="button"
        className="flex w-full items-center gap-2 border-b border-border/60 bg-muted/20 px-3 py-2 text-left hover:bg-muted/35"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
      >
        {open ? <ChevronDown className="size-4 shrink-0 text-muted-foreground" /> : <ChevronRight className="size-4 shrink-0 text-muted-foreground" />}
        <FileDiff className="size-3.5 shrink-0 text-muted-foreground" />
        <span className="min-w-0 flex-1 truncate font-mono text-xs">{file.path}</span>
        <span className="shrink-0 text-[11px] text-muted-foreground">
          <FileStatusLabel status={file.status} />
          {' · '}
          <span className="text-safe">+{file.additions}</span>
          {' '}
          <span className="text-destructive">−{file.deletions}</span>
        </span>
      </button>
      {open ? (
        <div className="max-h-[32rem] overflow-auto">
          {parsed.rawFallback ? (
            <pre className="p-4 font-mono text-[11px] leading-relaxed whitespace-pre-wrap">{parsed.rawFallback}</pre>
          ) : parsed.hunks.length === 0 ? (
            <p className="px-4 py-6 text-sm text-muted-foreground">No textual diff for this file.</p>
          ) : (
            parsed.hunks.map((hunk, hi) => (
              <div key={`${file.path}-h${hi}`} className="border-b border-border/40 last:border-b-0">
                {hunk.lines.map((line, li) => (
                  <DiffCodeLine key={`${hi}-${li}-${line.kind}-${line.oldLine ?? ''}-${line.newLine ?? ''}`} line={line} />
                ))}
              </div>
            ))
          )}
        </div>
      ) : null}
    </section>
  )
}

export function MrFilesChangedView({
  files,
  selectedPath,
  onSelectPath,
}: {
  files: MRDiffFile[]
  selectedPath: string | null
  onSelectPath: (path: string) => void
}) {
  const active = files.find((f) => f.path === selectedPath) ?? files[0]

  if (files.length === 0) {
    return <p className="text-sm text-muted-foreground">No files changed.</p>
  }

  return (
    <div className="grid gap-3 lg:grid-cols-[minmax(0,280px)_1fr]">
      <ul className="watch-complication max-h-[40rem] overflow-auto rounded-[18px] divide-y divide-border/60">
        {files.map((f) => (
          <li key={f.path}>
            <button
              type="button"
              className={cn(
                'flex w-full flex-col gap-0.5 px-3 py-2 text-left text-sm hover:bg-muted/30',
                active?.path === f.path && 'bg-muted/40',
              )}
              onClick={() => onSelectPath(f.path)}
            >
              <span className="truncate font-mono text-xs">{f.path}</span>
              <span className="text-xs text-muted-foreground">
                <FileStatusLabel status={f.status} />
                {' · '}
                <span className="text-safe">+{f.additions}</span>
                {' '}
                <span className="text-destructive">−{f.deletions}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
      <div className="flex flex-col gap-3">
        {active ? <FileDiffPanel file={active} defaultOpen /> : null}
        {/* Stack all files below selection for GitHub-like scroll review when few files */}
        {files.length > 1 && files.length <= 12 ? (
          <div className="flex flex-col gap-3 lg:hidden">
            {files
              .filter((f) => f.path !== active?.path)
              .map((f) => (
                <FileDiffPanel key={`stack-${f.path}`} file={f} defaultOpen={false} />
              ))}
          </div>
        ) : null}
      </div>
    </div>
  )
}
