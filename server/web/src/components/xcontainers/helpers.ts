import type { XContainer, XContainerStatus } from '@/lib/api'

export function formatContainerId(id: number): string {
  return `c-${String(id).padStart(8, '0')}`
}

export function statusDotClass(status: string): string {
  switch (status) {
    case 'running':
      return 'bg-emerald-500'
    case 'starting':
      return 'bg-amber-400'
    case 'stopped':
      return 'bg-muted-foreground/50'
    case 'error':
      return 'bg-destructive'
    default:
      return 'bg-muted-foreground/40'
  }
}

export function canTerminate(status: string): boolean {
  return status !== 'starting'
}

export function filterContainers(
  items: XContainer[],
  query: string,
  stateFilter: string,
): XContainer[] {
  const q = query.trim().toLowerCase()
  return items.filter((c) => {
    if (stateFilter !== 'all' && c.status !== stateFilter) return false
    if (!q) return true
    const hay = [c.name, c.image, c.fqdn, c.url, c.network, formatContainerId(c.id)]
      .join(' ')
      .toLowerCase()
    return hay.includes(q)
  })
}

export const CONTAINER_STATUS_OPTS: Array<'all' | XContainerStatus> = [
  'all',
  'running',
  'starting',
  'stopped',
  'error',
]
