export type TriggerKind = '@' | '/' | '#'

export interface ActiveTrigger {
  kind: TriggerKind
  start: number
  query: string
}

export interface SlashCommand {
  cmd: string
  desc: string
}

export interface ForgeAgent {
  username: string
  label: string
}

export const FORGE_AGENTS: ForgeAgent[] = [{ username: 'cursoragent', label: 'Cursor Agent' }]

export const SLASH_COMMANDS: SlashCommand[] = [
  { cmd: '/close', desc: 'Close issue (inserts text; server action = follow-up)' },
  { cmd: '/reopen', desc: 'Reopen issue' },
  { cmd: '/label', desc: 'Add label — /label name' },
  { cmd: '/assign', desc: 'Assign — /assign @user' },
  { cmd: '/cc', desc: 'CC — /cc @user' },
]

function isTriggerBoundary(ch: string | undefined): boolean {
  return ch === undefined || ch === ' ' || ch === '\n' || ch === '\t' || ch === '('
}

/** Detect @ / # / at caret when preceded by whitespace or start of line. */
export function detectTrigger(text: string, caret: number): ActiveTrigger | null {
  if (caret <= 0) return null
  const slice = text.slice(0, caret)
  for (let i = caret - 1; i >= 0; i--) {
    const ch = slice[i]
    if (ch === '@' || ch === '/' || ch === '#') {
      if (!isTriggerBoundary(i > 0 ? slice[i - 1] : undefined)) {
        continue
      }
      const query = slice.slice(i + 1)
      if (query.includes('\n')) return null
      if (ch !== '/' && /\s/.test(query)) return null
      return { kind: ch as TriggerKind, start: i, query }
    }
    if (ch === '\n') break
  }
  return null
}

export function insertTriggerSelection(
  text: string,
  trigger: ActiveTrigger,
  caret: number,
  insert: string,
): { text: string; caret: number } {
  const before = text.slice(0, trigger.start)
  const after = text.slice(caret)
  let token = insert
  if (trigger.kind === '@') token = `@${insert}`
  else if (trigger.kind === '#') token = `#${insert}`
  else if (!token.startsWith('/')) token = `/${token}`
  const next = `${before}${token} ${after}`
  const pos = before.length + token.length + 1
  return { text: next, caret: pos }
}

export function moveHighlightIndex(current: number, delta: number, count: number): number {
  if (count <= 0) return 0
  return (current + delta + count) % count
}

export function filterMembers(
  members: { username: string }[],
  agents: ForgeAgent[],
  query: string,
): { id: string; primary: string; secondary?: string; insert: string }[] {
  const q = query.toLowerCase()
  const out: { id: string; primary: string; secondary?: string; insert: string }[] = []
  for (const m of members) {
    if (!q || m.username.toLowerCase().includes(q)) {
      out.push({ id: `m:${m.username}`, primary: m.username, insert: m.username })
    }
  }
  for (const a of agents) {
    if (!q || a.username.toLowerCase().includes(q) || a.label.toLowerCase().includes(q)) {
      out.push({ id: `a:${a.username}`, primary: a.username, secondary: a.label, insert: a.username })
    }
  }
  return out.slice(0, 12)
}

export function filterSlashCommands(query: string): { id: string; primary: string; secondary?: string; insert: string }[] {
  const q = query.toLowerCase().replace(/^\//, '')
  return SLASH_COMMANDS.filter((c) => {
    const name = c.cmd.slice(1)
    return !q || name.startsWith(q) || c.cmd.includes(q)
  })
    .slice(0, 12)
    .map((c) => ({ id: c.cmd, primary: c.cmd, secondary: c.desc, insert: c.cmd }))
}

export function filterRefs(
  issues: { number: number; title: string }[],
  mrs: { number: number; title: string }[],
  query: string,
): { id: string; primary: string; secondary?: string; insert: string }[] {
  const q = query.trim().toLowerCase()
  const out: { id: string; primary: string; secondary?: string; insert: string }[] = []
  for (const it of issues) {
    const num = String(it.number)
    if (!q || num.startsWith(q) || it.title.toLowerCase().includes(q)) {
      out.push({
        id: `i:${it.number}`,
        primary: `#${it.number}`,
        secondary: it.title,
        insert: String(it.number),
      })
    }
  }
  for (const mr of mrs) {
    const num = String(mr.number)
    if (!q || num.startsWith(q) || mr.title.toLowerCase().includes(q)) {
      out.push({
        id: `mr:${mr.number}`,
        primary: `PR #${mr.number}`,
        secondary: mr.title,
        insert: String(mr.number),
      })
    }
  }
  return out.slice(0, 12)
}

export function handleTriggerKey(
  key: string,
  open: boolean,
  highlight: number,
  count: number,
): { action: 'none' | 'move' | 'select' | 'close'; highlight: number } {
  if (!open) return { action: 'none', highlight }
  if (key === 'Escape') return { action: 'close', highlight: 0 }
  if (key === 'ArrowDown') return { action: 'move', highlight: moveHighlightIndex(highlight, 1, count) }
  if (key === 'ArrowUp') return { action: 'move', highlight: moveHighlightIndex(highlight, -1, count) }
  if ((key === 'Enter' || key === 'Tab') && count > 0) return { action: 'select', highlight }
  return { action: 'none', highlight }
}
