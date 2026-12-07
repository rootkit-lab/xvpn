import type { XContainer, XContainerStatus } from '@/lib/api'
import type { LaunchSummaryLine } from './launch-types'

export const CONTAINER_SLUG_RE = /^[a-z][a-z0-9-]{1,30}[a-z0-9]$/

export const CONTAINER_IMAGES = [
  {
    id: 'ubuntu:24.04',
    label: 'Ubuntu 24.04 LTS',
    kind: 'OS',
    description: 'Base Ubuntu para apps custom — shell via console VPN.',
  },
  {
    id: 'ubuntu:22.04',
    label: 'Ubuntu 22.04 LTS',
    kind: 'OS',
    description: 'Compatibilidade LTS anterior.',
  },
  {
    id: 'nginx:alpine',
    label: 'NGINX Alpine',
    kind: 'Web',
    description: 'Servidor estático — ideal para deploy forge static.',
  },
] as const

export function isValidContainerSlug(name: string): boolean {
  return CONTAINER_SLUG_RE.test(name.trim().toLowerCase())
}

export function containerFqdn(name: string): string {
  return `${name.trim().toLowerCase()}.container.ihuull.com`
}

export function parseEnvText(text: string): { keys: Record<string, string>; error?: string } {
  const keys: Record<string, string> = {}
  for (const line of text.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const i = trimmed.indexOf('=')
    if (i <= 0) {
      return { keys: {}, error: `Linha inválida: ${trimmed}` }
    }
    keys[trimmed.slice(0, i).trim()] = trimmed.slice(i + 1)
    if (Object.keys(keys).length > 32) {
      return { keys: {}, error: 'Máximo 32 variáveis de ambiente' }
    }
  }
  return { keys }
}

export function buildLaunchSummaryLines(opts: {
  name?: string
  fqdn?: string
  image?: string
  network?: string
  cpu?: string
  mem?: string
  ports?: string
  envCount?: number
}): LaunchSummaryLine[] {
  const lines: LaunchSummaryLine[] = [
    { label: 'Container name', value: opts.name },
    { label: 'FQDN', value: opts.fqdn, muted: !opts.fqdn },
    { label: 'Image', value: opts.image },
    { label: 'Network', value: opts.network },
    { label: 'Compute', value: opts.cpu && opts.mem ? `${opts.cpu} vCPU · ${opts.mem}` : undefined },
    { label: 'Ports', value: opts.ports },
  ]
  if (opts.envCount != null && opts.envCount > 0) {
    lines.push({ label: 'Environment', value: `${opts.envCount} variable(s)` })
  }
  return lines
}

export function formatExtraPorts(row: XContainer): string {
  const extras = row.extra_ports ?? []
  if (extras.length === 0) return ':80'
  return [':80', ...extras.map((p) => `:${p.container_port}`)].join(', ')
}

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
