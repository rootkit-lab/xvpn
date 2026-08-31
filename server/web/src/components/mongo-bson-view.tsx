import type { ReactNode } from 'react'

type BsonKind = 'oid' | 'date' | 'number' | 'bool' | 'null' | 'key' | 'string' | 'plain'

const KIND_CLASS: Record<BsonKind, string> = {
  oid: 'text-amber-400',
  date: 'text-sky-400',
  number: 'text-emerald-400',
  bool: 'text-violet-400',
  null: 'text-muted-foreground/70 italic',
  key: 'text-rose-300',
  string: 'text-foreground/90',
  plain: 'text-muted-foreground',
}

function classifyValue(v: unknown): { kind: BsonKind; label: string; text: string } {
  if (v === null) return { kind: 'null', label: 'null', text: 'null' }
  if (typeof v === 'boolean') return { kind: 'bool', label: 'Bool', text: String(v) }
  if (typeof v === 'number') return { kind: 'number', label: 'Number', text: String(v) }
  if (typeof v === 'string') return { kind: 'string', label: 'String', text: JSON.stringify(v) }
  if (v && typeof v === 'object' && !Array.isArray(v)) {
    const o = v as Record<string, unknown>
    if (typeof o.$oid === 'string') return { kind: 'oid', label: 'ObjectId', text: `ObjectId("${o.$oid}")` }
    if (typeof o.$date === 'string') return { kind: 'date', label: 'Date', text: `ISODate("${o.$date}")` }
    if (typeof o.$numberLong === 'string') return { kind: 'number', label: 'Long', text: `NumberLong("${o.$numberLong}")` }
    if (typeof o.$numberInt === 'string') return { kind: 'number', label: 'Int', text: `NumberInt("${o.$numberInt}")` }
    if (typeof o.$numberDouble === 'string' || typeof o.$numberDouble === 'number') {
      return { kind: 'number', label: 'Double', text: `NumberDouble(${JSON.stringify(o.$numberDouble)})` }
    }
  }
  return { kind: 'plain', label: '', text: JSON.stringify(v) }
}

function renderNode(v: unknown, indent: number, path: string): ReactNode {
  const pad = '  '.repeat(indent)
  if (Array.isArray(v)) {
    if (v.length === 0) return <span className={KIND_CLASS.plain}>[]</span>
    return (
      <>
        {'[\n'}
        {v.map((item, i) => (
          <span key={`${path}.${i}`}>
            {pad}{'  '}
            {renderNode(item, indent + 1, `${path}.${i}`)}
            {i < v.length - 1 ? ',' : ''}
            {'\n'}
          </span>
        ))}
        {pad}]
      </>
    )
  }
  if (v && typeof v === 'object') {
    const o = v as Record<string, unknown>
    const ejson =
      typeof o.$oid === 'string' ||
      typeof o.$date === 'string' ||
      typeof o.$numberLong === 'string' ||
      typeof o.$numberInt === 'string' ||
      o.$numberDouble !== undefined
    if (ejson) {
      const c = classifyValue(v)
      return (
        <span className={KIND_CLASS[c.kind]} title={c.label || undefined}>
          {c.text}
        </span>
      )
    }
    const keys = Object.keys(o)
    if (keys.length === 0) return <span className={KIND_CLASS.plain}>{'{}'}</span>
    return (
      <>
        {'{\n'}
        {keys.map((k, i) => (
          <span key={`${path}.${k}`}>
            {pad}{'  '}
            <span className={KIND_CLASS.key}>{JSON.stringify(k)}</span>
            {': '}
            {renderNode(o[k], indent + 1, `${path}.${k}`)}
            {i < keys.length - 1 ? ',' : ''}
            {'\n'}
          </span>
        ))}
        {pad}{'}'}
      </>
    )
  }
  const c = classifyValue(v)
  return (
    <span className={KIND_CLASS[c.kind]} title={c.label || undefined}>
      {c.text}
    </span>
  )
}

export function MongoBsonView({ value }: { value: unknown }) {
  return (
    <pre className="max-h-80 overflow-auto rounded-md bg-muted/40 p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">
      {renderNode(value, 0, '$')}
    </pre>
  )
}
