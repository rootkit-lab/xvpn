import { NavLink } from 'react-router-dom'
import {
  LayoutDashboard,
  Users,
  Laptop,
  HardDrive,
  Settings,
  Globe,
  ScrollText,
  ListChecks,
  Store,
  Shield,
  GitBranch,
  Server,
  Boxes,
  Network,
  Container,
  Database,
  Building2,
  CreditCard,
  ClipboardList,
  Cpu,
  Monitor,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { useAuth } from '@/lib/auth-context'
import { hasAdminProduct, VIEWER_UP_ROLES, ADMIN_ROLES, type Product, type Role } from '@/lib/roles'
import { SystemChrome } from '@/components/layout/system-chrome'

type AdminNavItem = {
  to: string
  label: string
  icon: typeof LayoutDashboard
  roles: Role[]
  product?: Product
  always?: boolean
  end?: boolean
}

type AdminNavGroup = { id: string; label: string; product?: Product; items: AdminNavItem[] }

type AdminNavSection = { id: string; label: string; groups: AdminNavGroup[] }

const ADMIN_NAV: AdminNavSection[] = [
  {
    id: 'infra',
    label: 'Infra',
    groups: [
      {
        id: 'xvpn',
        label: 'XVPN',
        product: 'core',
        items: [
          { to: '/admin', label: 'Dashboard', icon: LayoutDashboard, roles: VIEWER_UP_ROLES, always: true, end: true },
          { to: '/admin/devices', label: 'Dispositivos', icon: Laptop, roles: VIEWER_UP_ROLES, product: 'core' },
          { to: '/admin/settings', label: 'Configurações', icon: Settings, roles: VIEWER_UP_ROLES, product: 'core' },
        ],
      },
      {
        id: 'xhub',
        label: 'XHUB',
        product: 'hub',
        items: [
          { to: '/admin/networks', label: 'Redes', icon: Network, roles: VIEWER_UP_ROLES, product: 'hub' },
        ],
      },
      {
        id: 'dns',
        label: 'DNS',
        product: 'dns',
        items: [
          { to: '/admin/dns/dashboard', label: 'Dashboard', icon: LayoutDashboard, roles: VIEWER_UP_ROLES, product: 'dns' },
          { to: '/admin/dns', label: 'Intranet', icon: Globe, roles: VIEWER_UP_ROLES, product: 'dns', end: true },
          { to: '/admin/dns/public', label: 'Zonas', icon: Globe, roles: VIEWER_UP_ROLES, product: 'dns' },
          { to: '/admin/dns/settings', label: 'Configurações', icon: Settings, roles: VIEWER_UP_ROLES, product: 'dns' },
        ],
      },
      {
        id: 'forge',
        label: 'XGIT',
        product: 'forge',
        items: [
          { to: '/admin/xgit', label: 'Dashboard', icon: LayoutDashboard, roles: VIEWER_UP_ROLES, product: 'forge', end: true },
          { to: '/admin/xgit/repos', label: 'Repositórios', icon: GitBranch, roles: VIEWER_UP_ROLES, product: 'forge' },
          { to: '/admin/xgit/settings', label: 'Configurações', icon: Settings, roles: VIEWER_UP_ROLES, product: 'forge' },
        ],
      },
      {
        id: 'compute',
        label: 'Compute',
        product: 'compute',
        items: [
          {
            to: '/admin/compute',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
            end: true,
          },
          { to: '/admin/servers', label: 'Servidores', icon: Server, roles: VIEWER_UP_ROLES, product: 'compute' },
          {
            to: '/admin/compute/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
          },
        ],
      },
      {
        id: 'xec2',
        label: 'XEC2',
        product: 'compute',
        items: [
          {
            to: '/admin/xec2',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
            end: true,
          },
          {
            to: '/admin/xec2/instances',
            label: 'Instâncias',
            icon: Cpu,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
          },
          {
            to: '/admin/xec2/plans',
            label: 'Planos & Quotas',
            icon: ClipboardList,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
          },
          {
            to: '/admin/xec2/security-groups',
            label: 'Security Groups',
            icon: Shield,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
          },
        ],
      },
      {
        id: 'xvdi',
        label: 'XVDI',
        product: 'compute',
        items: [
          {
            to: '/admin/xvdi/workspaces',
            label: 'Workspaces',
            icon: Monitor,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
          },
          {
            to: '/admin/xvdi/images',
            label: 'Images',
            icon: HardDrive,
            roles: VIEWER_UP_ROLES,
            product: 'compute',
          },
        ],
      },
      {
        id: 'containers',
        label: 'XCONTAINERS',
        product: 'containers',
        items: [
          {
            to: '/admin/xcontainers',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'containers',
            end: true,
          },
          {
            to: '/admin/xcontainers/instances',
            label: 'Instâncias',
            icon: Container,
            roles: VIEWER_UP_ROLES,
            product: 'containers',
          },
          {
            to: '/admin/xcontainers/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'containers',
          },
        ],
      },
      {
        id: 'xmongodb',
        label: 'XMONGODB',
        product: 'managed',
        items: [
          {
            to: '/admin/xmongodb',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
            end: true,
          },
          {
            to: '/admin/xmongodb/instances',
            label: 'Instâncias',
            icon: Database,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
          },
          {
            to: '/admin/xmongodb/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
          },
        ],
      },
      {
        id: 'xpostgres',
        label: 'XPOSTGRES',
        product: 'managed',
        items: [
          {
            to: '/admin/xpostgres',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
            end: true,
          },
          {
            to: '/admin/xpostgres/instances',
            label: 'Instâncias',
            icon: Database,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
          },
          {
            to: '/admin/xpostgres/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
          },
        ],
      },
      {
        id: 'xredis',
        label: 'XREDIS',
        product: 'managed',
        items: [
          {
            to: '/admin/xredis',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
            end: true,
          },
          { to: '/admin/xredis/instances', label: 'Instâncias', icon: Boxes, roles: VIEWER_UP_ROLES, product: 'managed' },
          {
            to: '/admin/xredis/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
          },
        ],
      },
      {
        id: 'xmq',
        label: 'XMQ',
        product: 'managed',
        items: [
          {
            to: '/admin/xmq',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
            end: true,
          },
          { to: '/admin/xmq/instances', label: 'Instâncias', icon: Boxes, roles: VIEWER_UP_ROLES, product: 'managed' },
          { to: '/admin/xmq/settings', label: 'Configurações', icon: Settings, roles: VIEWER_UP_ROLES, product: 'managed' },
        ],
      },
      {
        id: 'xlb',
        label: 'XLB',
        product: 'managed',
        items: [
          {
            to: '/admin/xlb',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'managed',
            end: true,
          },
          { to: '/admin/xlb/instances', label: 'Instâncias', icon: Network, roles: VIEWER_UP_ROLES, product: 'managed' },
          { to: '/admin/xlb/settings', label: 'Configurações', icon: Settings, roles: VIEWER_UP_ROLES, product: 'managed' },
        ],
      },
      {
        id: 'marketplace',
        label: 'Marketplace',
        product: 'marketplace',
        items: [
          {
            to: '/admin/marketplace/catalog',
            label: 'Catálogo',
            icon: Store,
            roles: VIEWER_UP_ROLES,
            product: 'marketplace',
          },
          { to: '/admin/marketplace/acl', label: 'ACL da loja', icon: Shield, roles: VIEWER_UP_ROLES, product: 'marketplace' },
        ],
      },
      {
        id: 'xdriver',
        label: 'XDRIVER',
        product: 'xdriver',
        items: [
          {
            to: '/admin/xdriver',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'xdriver',
            end: true,
          },
          { to: '/admin/shares', label: 'Shares e Drive', icon: HardDrive, roles: VIEWER_UP_ROLES, product: 'xdriver' },
          {
            to: '/admin/xdriver/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'xdriver',
          },
        ],
      },
    ],
  },
  {
    id: 'negocio',
    label: 'Negócio',
    groups: [
      {
        id: 'clients',
        label: 'CLIENTES',
        product: 'business',
        items: [
          {
            to: '/admin/clients',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'business',
            end: true,
          },
          {
            to: '/admin/clients/list',
            label: 'Clientes',
            icon: Building2,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
          {
            to: '/admin/clients/waitlist',
            label: 'Lista de espera',
            icon: ListChecks,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
          {
            to: '/admin/clients/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
        ],
      },
      {
        id: 'plans',
        label: 'PLANOS',
        product: 'business',
        items: [
          {
            to: '/admin/plans',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'business',
            end: true,
          },
          {
            to: '/admin/plans/list',
            label: 'Planos',
            icon: ClipboardList,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
          {
            to: '/admin/plans/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
        ],
      },
      {
        id: 'billing',
        label: 'BILLING',
        product: 'business',
        items: [
          {
            to: '/admin/billing',
            label: 'Dashboard',
            icon: LayoutDashboard,
            roles: VIEWER_UP_ROLES,
            product: 'business',
            end: true,
          },
          {
            to: '/admin/billing/invoices',
            label: 'Faturas',
            icon: CreditCard,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
          {
            to: '/admin/billing/settings',
            label: 'Configurações',
            icon: Settings,
            roles: VIEWER_UP_ROLES,
            product: 'business',
          },
        ],
      },
    ],
  },
  {
    id: 'plataforma',
    label: 'Plataforma',
    groups: [
      {
        id: 'iam',
        label: 'IAM',
        items: [
          { to: '/admin/iam', label: 'Dashboard', icon: LayoutDashboard, roles: VIEWER_UP_ROLES, end: true },
          { to: '/admin/users', label: 'Usuários', icon: Users, roles: VIEWER_UP_ROLES },
          { to: '/admin/iam/service-accounts', label: 'Service accounts', icon: Cpu, roles: ADMIN_ROLES },
          { to: '/admin/rbac', label: 'Papéis', icon: Shield, roles: VIEWER_UP_ROLES },
          { to: '/admin/audit', label: 'Auditoria', icon: ScrollText, roles: VIEWER_UP_ROLES },
          { to: '/admin/iam/settings', label: 'Configurações', icon: Settings, roles: VIEWER_UP_ROLES },
        ],
      },
    ],
  },
]

function filterItems(user: ReturnType<typeof useAuth>['user'], items: AdminNavItem[]) {
  if (!user) return []
  return items.filter((item) => {
    if (!item.roles.includes(user.role)) return false
    if (item.always) return true
    if (!item.product) return true
    return hasAdminProduct(user.role, user.products, item.product)
  })
}

export function AdminShell() {
  const { user } = useAuth()

  return (
    <SystemChrome
      variant="admin"
      subtitle="administração"
      nav={
        <nav className="flex flex-1 flex-col gap-5 overflow-y-auto px-3 py-4">
          {ADMIN_NAV.map((section) => {
            const visibleGroups = section.groups
              .map((group) => ({ ...group, items: filterItems(user, group.items) }))
              .filter((g) => g.items.length > 0)
            if (visibleGroups.length === 0) return null
            return (
              <div key={section.id} className="flex flex-col gap-3">
                <span className="hud-label px-3 text-[10px] tracking-[0.18em] text-muted-foreground/50">
                  {section.label}
                </span>
                {visibleGroups.map((group) => (
                  <div key={group.id} className="flex flex-col gap-1">
                    <span className="hud-label mb-1 px-3 text-muted-foreground/60">{group.label}</span>
                    {group.items.map(({ to, label, icon: Icon, end }) => (
                      <NavLink
                        key={to}
                        to={to}
                        end={end}
                        className={({ isActive }) => cn('nav-link relative', isActive && 'nav-link-active')}
                      >
                        {({ isActive }) => (
                          <>
                            <Icon className="size-4" />
                            <span>{label}</span>
                            {isActive && (
                              <span className="status-safe-dot absolute right-2 top-1/2 size-1.5 -translate-y-1/2 rounded-full" />
                            )}
                          </>
                        )}
                      </NavLink>
                    ))}
                  </div>
                ))}
              </div>
            )
          })}
        </nav>
      }
    />
  )
}
