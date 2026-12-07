/** Client-side CSV export for Mongo explorer page (loaded docs only). */

function cellValue(v: unknown): string {
  if (v === null || v === undefined) return ''
  if (typeof v === 'string') return v
  if (typeof v === 'number' || typeof v === 'boolean') return String(v)
  if (typeof v === 'object') {
    const o = v as Record<string, unknown>
    if (typeof o.$oid === 'string') return o.$oid
    if (typeof o.$date === 'string') return o.$date
    if (typeof o.$numberLong === 'string') return o.$numberLong
    if (typeof o.$numberInt === 'string') return o.$numberInt
    return JSON.stringify(v)
  }
  return String(v)
}

function escapeCsv(s: string): string {
  if (/[",\n\r]/.test(s) || s.startsWith('=') || s.startsWith('+') || s.startsWith('-') || s.startsWith('@')) {
    return `"${s.replace(/"/g, '""')}"`
  }
  return s
}

export function docsToCsv(docs: unknown[]): string {
  const rows = docs.filter((d): d is Record<string, unknown> => !!d && typeof d === 'object' && !Array.isArray(d))
  const keys = new Set<string>()
  for (const r of rows) {
    for (const k of Object.keys(r)) keys.add(k)
  }
  const cols = Array.from(keys)
  if (cols.length === 0) return ''
  const lines = [cols.map(escapeCsv).join(',')]
  for (const r of rows) {
    lines.push(cols.map((c) => escapeCsv(cellValue(r[c]))).join(','))
  }
  return lines.join('\n') + '\n'
}

export function downloadCsv(filename: string, csv: string) {
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}
