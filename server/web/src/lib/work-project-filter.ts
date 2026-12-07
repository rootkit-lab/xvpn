import type { WorkItem } from '@/lib/api'

function labelMatches(want: string, labels: string[]): boolean {
  const needle = want.trim().toLowerCase()
  if (!needle) return false
  for (const lb of labels) {
    const name = lb.trim().toLowerCase()
    if (name === needle) return true
    if (!needle.includes('/') && name.startsWith(`${needle}/`)) return true
  }
  return false
}

function clauseMatches(labels: string[], clause: string): boolean {
  let part = clause.trim()
  if (!part) return false
  let neg = false
  if (part.startsWith('-')) {
    neg = true
    part = part.slice(1).trim()
  }
  if (!part.toLowerCase().startsWith('label:')) return false
  const want = part.slice(6).trim()
  const matched = labelMatches(want, labels)
  return neg ? !matched : matched
}

export function workItemMatchesFilter(item: WorkItem, filter?: string): boolean {
  const raw = filter?.trim() ?? ''
  if (!raw) return true
  const labelNames = (item.labels ?? []).map((lb) => lb.name)
  return raw.split(' OR ').some((part) => clauseMatches(labelNames, part))
}

export function filterWorkItems(items: WorkItem[], filter?: string): WorkItem[] {
  const raw = filter?.trim() ?? ''
  if (!raw) return items
  return items.filter((it) => workItemMatchesFilter(it, raw))
}
