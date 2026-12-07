export type ServiceCategory = 'Compute' | 'Network' | 'Database'

export type ServiceItem = {
  id: string
  label: string
  /** Label shown in product search (Alt+S). */
  searchLabel?: string
  href: string
  product: string
  category: ServiceCategory
  description: string
  keywords?: string[]
}

export const SERVICE_CATEGORIES: readonly ServiceCategory[] = ['Compute', 'Network', 'Database']

export const SERVICE_CATALOG: ServiceItem[] = [
  {
    id: 'xec2',
    label: 'XEC2',
    href: '/xec2',
    product: 'xec2',
    category: 'Compute',
    description: 'VMs KVM',
    keywords: ['ec2', 'vm', 'kvm', 'instance'],
  },
  {
    id: 'xvdi',
    label: 'XVDI',
    href: '/xvdi',
    product: 'xvdi',
    category: 'Compute',
    description: 'Estações de trabalho (VDI)',
    keywords: ['vdi', 'desktop', 'workspace', 'estação', 'vscode', 'cursor'],
  },
  {
    id: 'xcontainers',
    label: 'XContainers',
    href: '/xcontainers',
    product: 'xcontainers',
    category: 'Compute',
    description: 'Docker containers',
    keywords: ['docker', 'container'],
  },
  {
    id: 'xvpn',
    label: 'XVPN',
    searchLabel: 'XVPN Devices',
    href: '/devices',
    product: 'xvpn',
    category: 'Network',
    description: 'Devices WireGuard',
    keywords: ['vpn', 'wireguard', 'device'],
  },
  {
    id: 'xlb',
    label: 'XLB',
    href: '/services?tab=lb',
    product: 'xlb',
    category: 'Network',
    description: 'Load balancer',
    keywords: ['lb', 'load balancer'],
  },
  {
    id: 'xmongodb',
    label: 'XMongoDB',
    href: '/services?tab=mongo',
    product: 'xmongodb',
    category: 'Database',
    description: 'Managed MongoDB',
    keywords: ['mongo', 'mongodb'],
  },
  {
    id: 'xredis',
    label: 'XRedis',
    href: '/services?tab=redis',
    product: 'xredis',
    category: 'Database',
    description: 'Managed Redis',
    keywords: ['redis', 'cache'],
  },
  {
    id: 'xpostgres',
    label: 'XPostgres',
    href: '/services?tab=postgres',
    product: 'xpostgres',
    category: 'Database',
    description: 'Managed Postgres',
    keywords: ['postgres', 'postgresql', 'sql'],
  },
  {
    id: 'xmq',
    label: 'XMQ',
    href: '/services?tab=rabbitmq',
    product: 'xmq',
    category: 'Database',
    description: 'Managed RabbitMQ',
    keywords: ['rabbitmq', 'mq', 'queue'],
  },
]

export function serviceDisplayLabel(item: ServiceItem): string {
  return item.searchLabel ?? item.label
}

export function filterServiceCatalog(query: string): ServiceItem[] {
  const q = query.trim().toLowerCase()
  if (!q) return SERVICE_CATALOG
  return SERVICE_CATALOG.filter((s) => {
    const haystack = [
      s.label,
      serviceDisplayLabel(s),
      s.description,
      s.category,
      ...(s.keywords ?? []),
    ]
      .join(' ')
      .toLowerCase()
    return haystack.includes(q)
  })
}
