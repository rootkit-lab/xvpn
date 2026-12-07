import { xgitPath } from '@/lib/xgit'

const ISSUE_REF = /(^|[^A-Za-z0-9_/])#(\d+)\b/g
const SHA_REF = /\b([0-9a-f]{7,40})\b/gi

/** Escape HTML special chars for safe injection into markdown source. */
function escapeMdUrl(s: string): string {
  return s.replace(/[)\\]/g, '')
}

/**
 * Preprocess markdown so bare #n and short SHAs become links.
 * #n → …/issues/n ; hex → …/commit/sha (plan P0).
 */
export function autolinkForgeMarkdown(text: string, org: string, slug: string): string {
  if (!text) return text
  const base = xgitPath(`${org}/${slug}`)
  let out = text.replace(ISSUE_REF, (_, pre: string, n: string) => {
    const href = escapeMdUrl(`${base}/issues/${n}`)
    return `${pre}[#${n}](${href})`
  })
  out = out.replace(SHA_REF, (match, sha: string, offset: number, full: string) => {
    // Skip if already inside a markdown link URL or label we just wrote
    const before = full.slice(Math.max(0, offset - 2), offset)
    const after = full.slice(offset + match.length, offset + match.length + 1)
    if (before.includes('](') || before.endsWith('[') || after === ')') {
      return match
    }
    // Skip if part of a longer path segment (e.g. already linked)
    if (before.endsWith('/') || before.endsWith('(')) {
      return match
    }
    const href = escapeMdUrl(`${base}/commit/${sha.toLowerCase()}`)
    return `[${sha}](${href})`
  })
  return out
}
