import { cn } from '@/lib/utils'

export type XgitLabelLike = { name: string; color: string }

function labelTextColor(hex: string) {
  const raw = hex.replace('#', '')
  if (raw.length !== 6) return '#fff'
  const r = parseInt(raw.slice(0, 2), 16)
  const g = parseInt(raw.slice(2, 4), 16)
  const b = parseInt(raw.slice(4, 6), 16)
  const lum = (0.299 * r + 0.587 * g + 0.114 * b) / 255
  return lum > 0.62 ? '#24292f' : '#fff'
}

export function XgitLabelPill({
  label,
  className,
}: {
  label: XgitLabelLike | string
  className?: string
}) {
  const name = typeof label === 'string' ? label : label.name
  const color = typeof label === 'string' ? '#cfd3d7' : label.color
  const bg = color.startsWith('#') ? color : `#${color}`
  return (
    <span
      className={cn(
        'inline-flex max-w-full items-center truncate rounded-full px-2 py-0.5 text-[11px] font-medium leading-none',
        className,
      )}
      style={{ backgroundColor: bg, color: labelTextColor(bg) }}
      title={name}
    >
      {name}
    </span>
  )
}

export function XgitLabelRow({
  labels,
  className,
}: {
  labels?: XgitLabelLike[] | string[]
  className?: string
}) {
  if (!labels?.length) return null
  return (
    <div className={cn('flex flex-wrap gap-1', className)}>
      {labels.map((lb) => (
        <XgitLabelPill key={typeof lb === 'string' ? lb : lb.name} label={lb} />
      ))}
    </div>
  )
}
