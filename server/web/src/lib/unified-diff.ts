/** Parse unified diff patches and compute basic word-level highlights (GitHub-like). */

export type DiffLineKind = 'context' | 'add' | 'del' | 'meta' | 'hunk'

export interface DiffWordSpan {
  text: string
  changed: boolean
}

export interface DiffLine {
  kind: DiffLineKind
  text: string
  /** Display text without leading +/-/space for code lines. */
  content: string
  oldLine?: number
  newLine?: number
  /** Word-level spans for add/del pairs; undefined = whole line. */
  spans?: DiffWordSpan[]
}

export interface DiffHunk {
  header: string
  oldStart: number
  newStart: number
  lines: DiffLine[]
}

export interface ParsedFileDiff {
  hunks: DiffHunk[]
  /** Truncated / binary / empty patch without hunks. */
  rawFallback?: string
}

const HUNK_RE = /^@@\s+-(\d+)(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@(.*)$/

export function parseUnifiedPatch(patch: string): ParsedFileDiff {
  const src = (patch || '').replace(/\r\n/g, '\n')
  if (!src.trim()) {
    return { hunks: [] }
  }

  const lines = src.split('\n')
  const hunks: DiffHunk[] = []
  let current: DiffHunk | null = null
  let oldLine = 0
  let newLine = 0
  let sawHunk = false

  for (const raw of lines) {
    if (raw.startsWith('diff --git ') || raw.startsWith('index ') || raw.startsWith('--- ') || raw.startsWith('+++ ')) {
      continue
    }
    const hm = HUNK_RE.exec(raw)
    if (hm) {
      sawHunk = true
      current = {
        header: raw,
        oldStart: Number(hm[1]),
        newStart: Number(hm[2]),
        lines: [{ kind: 'hunk', text: raw, content: raw }],
      }
      hunks.push(current)
      oldLine = current.oldStart
      newLine = current.newStart
      continue
    }
    if (!current) {
      continue
    }
    if (raw.startsWith('\\')) {
      current.lines.push({ kind: 'meta', text: raw, content: raw })
      continue
    }
    if (raw.startsWith('+')) {
      current.lines.push({
        kind: 'add',
        text: raw,
        content: raw.slice(1),
        newLine: newLine++,
      })
      continue
    }
    if (raw.startsWith('-')) {
      current.lines.push({
        kind: 'del',
        text: raw,
        content: raw.slice(1),
        oldLine: oldLine++,
      })
      continue
    }
    // context (leading space or empty)
    const content = raw.startsWith(' ') ? raw.slice(1) : raw
    current.lines.push({
      kind: 'context',
      text: raw.startsWith(' ') ? raw : ` ${raw}`,
      content,
      oldLine: oldLine++,
      newLine: newLine++,
    })
  }

  if (!sawHunk) {
    return { hunks: [], rawFallback: src }
  }

  for (const h of hunks) {
    annotateWordHighlights(h.lines)
  }
  return { hunks }
}

/** Pair adjacent del/add runs and mark changed word spans (simple LCS tokens). */
export function annotateWordHighlights(lines: DiffLine[]): void {
  let i = 0
  while (i < lines.length) {
    if (lines[i].kind !== 'del') {
      i += 1
      continue
    }
    const delStart = i
    while (i < lines.length && lines[i].kind === 'del') i += 1
    const delEnd = i
    const addStart = i
    while (i < lines.length && lines[i].kind === 'add') i += 1
    const addEnd = i
    const dels = lines.slice(delStart, delEnd)
    const adds = lines.slice(addStart, addEnd)
    const n = Math.min(dels.length, adds.length)
    for (let k = 0; k < n; k += 1) {
      const [ds, as] = wordDiffSpans(dels[k].content, adds[k].content)
      dels[k].spans = ds
      adds[k].spans = as
    }
  }
}

export function wordDiffSpans(a: string, b: string): [DiffWordSpan[], DiffWordSpan[]] {
  if (a === b) {
    return [[{ text: a, changed: false }], [{ text: b, changed: false }]]
  }
  const ta = tokenize(a)
  const tb = tokenize(b)
  if (ta.length === 0 && tb.length === 0) {
    return [[{ text: a, changed: false }], [{ text: b, changed: false }]]
  }
  const lcs = lcsTable(ta, tb)
  const spansA: DiffWordSpan[] = []
  const spansB: DiffWordSpan[] = []
  let i = ta.length
  let j = tb.length
  const revA: DiffWordSpan[] = []
  const revB: DiffWordSpan[] = []
  while (i > 0 || j > 0) {
    if (i > 0 && j > 0 && ta[i - 1] === tb[j - 1]) {
      revA.push({ text: ta[i - 1], changed: false })
      revB.push({ text: tb[j - 1], changed: false })
      i -= 1
      j -= 1
    } else if (j > 0 && (i === 0 || lcs[i][j - 1] >= lcs[i - 1][j])) {
      revB.push({ text: tb[j - 1], changed: true })
      j -= 1
    } else if (i > 0) {
      revA.push({ text: ta[i - 1], changed: true })
      i -= 1
    }
  }
  spansA.push(...revA.reverse())
  spansB.push(...revB.reverse())
  return [mergeSpans(spansA), mergeSpans(spansB)]
}

function tokenize(s: string): string[] {
  // Keep whitespace as tokens so layout stays stable.
  return s.split(/(\s+)/).filter((t) => t.length > 0)
}

function lcsTable(a: string[], b: string[]): number[][] {
  const m = a.length
  const n = b.length
  const dp: number[][] = Array.from({ length: m + 1 }, () => Array(n + 1).fill(0))
  for (let i = 1; i <= m; i += 1) {
    for (let j = 1; j <= n; j += 1) {
      if (a[i - 1] === b[j - 1]) dp[i][j] = dp[i - 1][j - 1] + 1
      else dp[i][j] = Math.max(dp[i - 1][j], dp[i][j - 1])
    }
  }
  return dp
}

function mergeSpans(spans: DiffWordSpan[]): DiffWordSpan[] {
  const out: DiffWordSpan[] = []
  for (const s of spans) {
    const last = out[out.length - 1]
    if (last && last.changed === s.changed) last.text += s.text
    else out.push({ ...s })
  }
  return out
}

export function countPatchStats(patch: string): { additions: number; deletions: number } {
  let additions = 0
  let deletions = 0
  for (const line of (patch || '').split('\n')) {
    if (line.startsWith('+') && !line.startsWith('+++')) additions += 1
    else if (line.startsWith('-') && !line.startsWith('---')) deletions += 1
  }
  return { additions, deletions }
}
