import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, NavLink, useLocation } from 'react-router-dom'
import { Box, Cpu, CreditCard, Home, Laptop, Lock, Search, Server, UserRound } from 'lucide-react'
import { ProductMark } from '@xvpn/ui/react/product-mark'
import { AccountMenu, ProductSwitcher } from '@/components/layout/account-menu'
import { AppSettingsButton } from '@/components/layout/app-settings-button'
import { MaintenanceBanner } from '@/components/layout/maintenance-banner'
import { PanelStatusBar } from '@/components/layout/panel-status-bar'
import { PageHeading } from '@/components/layout/page-heading'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'
import { api } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { headerProduct } from '@/lib/product-host'
import { AnimatePresence, motion } from 'framer-motion'
import { Outlet } from 'react-router-dom'

type ServiceItem = {
  id: string
  label: string
  href: string
  product: string
  category: 'Compute' | 'Network' | 'Database'
  description: string
}

const SERVICE_CATALOG: ServiceItem[] = [
  {
    id: 'xec2',
    label: 'XEC2',
    href: '/xec2',
    product: 'xec2',
    category: 'Compute',
    description: 'VMs KVM',
  },
  {
    id: 'xcontainers',
    label: 'XContainers',
    href: '/xcontainers',
    product: 'xcontainers',
    category: 'Compute',
    description: 'Docker containers',
  },
  {
    id: 'xvpn',
    label: 'XVPN',
    href: '/devices',
    product: 'xvpn',
    category: 'Network',
    description: 'Devices WireGuard',
  },
  {
    id: 'xlb',
    label: 'XLB',
    href: '/services?tab=lb',
    product: 'xlb',
    category: 'Network',
    description: 'Load balancer',
  },
  {
    id: 'xmongodb',
    label: 'XMongoDB',
    href: '/services?tab=mongo',
    product: 'xmongodb',
    category: 'Database',
    description: 'Managed MongoDB',
  },
  {
    id: 'xredis',
    label: 'XRedis',
    href: '/services?tab=redis',
    product: 'xredis',
    category: 'Database',
    description: 'Managed Redis',
  },
  {
    id: 'xpostgres',
    label: 'XPostgres',
    href: '/services?tab=postgres',
    product: 'xpostgres',
    category: 'Database',
    description: 'Managed Postgres',
  },
  {
    id: 'xmq',
    label: 'XMQ',
    href: '/services?tab=rabbitmq',
    product: 'xmq',
    category: 'Database',
    description: 'Managed RabbitMQ',
  },
]

const CATEGORIES = ['Compute', 'Network', 'Database'] as const

function usePortalEntitlements() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data } = usePollingData(fetchPortal, 60_000)
  const entitled = useCallback(
    (product: string) => {
      const row = data?.usage.find((u) => u.product === product)
      if (row === undefined) {
        // Match xportal-shell: xec2/xvpn default allow until usage says otherwise; xcontainers requires true
        if (product === 'xcontainers') return false
        if (product === 'xec2' || product === 'xvpn') return true
        return false
      }
      return row.entitled
    },
    [data],
  )
  return { data, entitled }
}

/** Global header AWS-like: logo, Services, search Alt+S, account. */
export function XPortalConsoleHeader({
  searchOpen,
  onSearchOpenChange,
  searchQuery,
  onSearchQueryChange,
  searchInputRef,
}: {
  searchOpen: boolean
  onSearchOpenChange: (open: boolean) => void
  searchQuery: string
  onSearchQueryChange: (q: string) => void
  searchInputRef: React.RefObject<HTMLInputElement | null>
}) {
  const { entitled } = usePortalEntitlements()
  const [servicesOpen, setServicesOpen] = useState(false)
  const [menuFilter, setMenuFilter] = useState('')

  const filtered = useMemo(() => {
    const q = menuFilter.trim().toLowerCase()
    if (!q) return SERVICE_CATALOG
    return SERVICE_CATALOG.filter(
      (s) =>
        s.label.toLowerCase().includes(q) ||
        s.description.toLowerCase().includes(q) ||
        s.category.toLowerCase().includes(q),
    )
  }, [menuFilter])

  return (
    <header
      data-product={headerProduct()}
      className="relative z-30 flex shrink-0 items-center gap-3 border-b border-white/10 bg-[#0f1115] px-3 py-2 md:px-4"
    >
      <Link to="/" className="flex shrink-0 items-center gap-2" aria-label="XPORTAL">
        <span className="icon-well flex size-8 items-center justify-center rounded-[10px]">
          <ProductMark product="xportal" className="size-4" />
        </span>
        <span className="hidden font-display text-[15px] font-semibold tracking-tight sm:block">
          XPORTAL
        </span>
      </Link>

      <DropdownMenu open={servicesOpen} onOpenChange={setServicesOpen}>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="font-display text-sm text-foreground/90 hover:bg-white/8"
          >
            Services
            <span className="ml-1 text-muted-foreground">▾</span>
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          className="w-[min(92vw,640px)] border-white/10 bg-[#16191f] p-3 text-foreground"
        >
          <Input
            value={menuFilter}
            onChange={(e) => setMenuFilter(e.target.value)}
            placeholder="Search services…"
            className="mb-3 h-9 border-white/10 bg-black/30"
            autoFocus
          />
          <div className="grid gap-3 sm:grid-cols-3">
            {CATEGORIES.map((cat) => {
              const items = filtered.filter((s) => s.category === cat)
              if (items.length === 0) return null
              return (
                <div key={cat}>
                  <p className="hud-label mb-2 text-muted-foreground/70">{cat}</p>
                  <ul className="space-y-1">
                    {items.map((s) => {
                      const ok = entitled(s.product)
                      return (
                        <li key={s.id}>
                          {ok ? (
                            <Link
                              to={s.href}
                              onClick={() => setServicesOpen(false)}
                              className="block rounded-md px-2 py-1.5 hover:bg-white/8"
                            >
                              <span className="font-display text-sm font-medium">{s.label}</span>
                              <span className="block text-xs text-muted-foreground">
                                {s.description}
                              </span>
                            </Link>
                          ) : (
                            <div className="flex items-start justify-between gap-2 rounded-md px-2 py-1.5 opacity-60">
                              <div>
                                <span className="flex items-center gap-1 font-display text-sm font-medium">
                                  <Lock className="size-3" />
                                  {s.label}
                                </span>
                                <span className="block text-xs text-muted-foreground">
                                  {s.description}
                                </span>
                              </div>
                              <Link
                                to="/billing"
                                onClick={() => setServicesOpen(false)}
                                className="shrink-0 text-xs text-primary underline-offset-2 hover:underline"
                              >
                                Upgrade
                              </Link>
                            </div>
                          )}
                        </li>
                      )
                    })}
                  </ul>
                </div>
              )
            })}
          </div>
        </DropdownMenuContent>
      </DropdownMenu>

      <div className="relative ml-1 min-w-0 flex-1 max-w-md">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input
          ref={searchInputRef}
          value={searchQuery}
          onChange={(e) => onSearchQueryChange(e.target.value)}
          onFocus={() => onSearchOpenChange(true)}
          placeholder="Search (Alt+S)"
          className="h-8 border-white/10 bg-black/40 pl-8 text-sm"
          aria-label="Search services"
        />
        {searchOpen && (
          <div className="absolute left-0 right-0 top-full z-40 mt-1 max-h-64 overflow-auto rounded-md border border-white/10 bg-[#16191f] p-2 shadow-lg">
            {SERVICE_CATALOG.filter((s) => {
              const q = searchQuery.trim().toLowerCase()
              if (!q) return true
              return (
                s.label.toLowerCase().includes(q) || s.description.toLowerCase().includes(q)
              )
            }).map((s) => {
              const ok = entitled(s.product)
              return ok ? (
                <Link
                  key={s.id}
                  to={s.href}
                  onClick={() => onSearchOpenChange(false)}
                  className="block rounded px-2 py-1.5 text-sm hover:bg-white/8"
                >
                  {s.label}
                  <span className="ml-2 text-xs text-muted-foreground">{s.category}</span>
                </Link>
              ) : (
                <div
                  key={s.id}
                  className="flex items-center justify-between rounded px-2 py-1.5 text-sm opacity-60"
                >
                  <span>
                    <Lock className="mr-1 inline size-3" />
                    {s.label}
                  </span>
                  <Link to="/billing" className="text-xs text-primary">
                    Upgrade
                  </Link>
                </div>
              )
            })}
          </div>
        )}
      </div>

      <div className="ml-auto flex shrink-0 items-center gap-2">
        <AppSettingsButton kind="user" />
        <ProductSwitcher variant="user" />
        <AccountMenu variant="user" />
      </div>
    </header>
  )
}

type ServiceDef = {
  id: string
  label: string
  basePath: string
  nav: { to: string; label: string; end?: boolean }[]
}

const SERVICES: ServiceDef[] = [
  {
    id: 'xec2',
    label: 'XEC2',
    basePath: '/xec2',
    nav: [
      { to: '/xec2', label: 'Instances', end: true },
      { to: '/xec2/images', label: 'Images' },
      { to: '/xec2/key-pairs', label: 'Key pairs' },
      { to: '/xec2/security-groups', label: 'Security groups' },
    ],
  },
  {
    id: 'xcontainers',
    label: 'XContainers',
    basePath: '/xcontainers',
    nav: [
      { to: '/xcontainers', label: 'Containers', end: true },
      { to: '/xcontainers/images', label: 'Images' },
    ],
  },
]

function matchService(pathname: string): ServiceDef | undefined {
  return SERVICES.find(
    (s) => pathname === s.basePath || pathname.startsWith(`${s.basePath}/`),
  )
}

function breadcrumbs(pathname: string, service: ServiceDef): { label: string; to?: string }[] {
  const crumbs: { label: string; to?: string }[] = [
    { label: service.label, to: service.basePath },
  ]
  const navHit = service.nav.find((n) =>
    n.end ? pathname === n.to : pathname === n.to || pathname.startsWith(`${n.to}/`),
  )
  if (navHit && navHit.to !== service.basePath) {
    crumbs.push({ label: navHit.label })
  } else if (pathname === service.basePath) {
    crumbs.push({ label: service.nav[0]?.label ?? 'Overview' })
  }
  return crumbs
}

/** Service bar + left nav + main outlet (AWS EC2-style). */
export function XPortalServiceShell({ service }: { service: ServiceDef }) {
  const location = useLocation()
  const crumbs = breadcrumbs(location.pathname, service)

  return (
    <div className="relative z-10 flex min-h-0 flex-1 flex-col">
      <div className="flex h-10 shrink-0 items-center gap-3 border-b border-white/8 bg-[#12151a] px-3 text-sm">
        <span className="font-display text-muted-foreground" aria-hidden>
          ☰
        </span>
        <nav aria-label="Breadcrumb" className="flex min-w-0 items-center gap-1.5 truncate">
          {crumbs.map((c, i) => (
            <span key={`${c.label}-${i}`} className="flex items-center gap-1.5">
              {i > 0 && <span className="text-muted-foreground/50">›</span>}
              {c.to && i < crumbs.length - 1 ? (
                <Link to={c.to} className="text-muted-foreground hover:text-foreground">
                  {c.label}
                </Link>
              ) : (
                <span className="font-medium text-foreground">{c.label}</span>
              )}
            </span>
          ))}
        </nav>
      </div>
      <div className="flex min-h-0 flex-1">
        <aside className="flex w-52 shrink-0 flex-col border-r border-white/8 bg-[#0f1115] py-2">
          <nav className="flex flex-col gap-0.5 px-2" aria-label={`${service.label} navigation`}>
            {service.nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  cn(
                    'rounded-md px-2.5 py-1.5 font-display text-sm',
                    isActive
                      ? 'bg-white/10 font-medium text-foreground'
                      : 'text-muted-foreground hover:bg-white/5 hover:text-foreground',
                  )
                }
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
        </aside>
        <div className="relative z-10 flex min-w-0 flex-1 flex-col">
          <main className="min-h-0 min-w-0 flex-1 overflow-y-auto p-6 md:p-8">
            <AnimatePresence mode="wait">
              <motion.div
                key={location.pathname}
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: 'easeOut' }}
              >
                <Outlet />
              </motion.div>
            </AnimatePresence>
          </main>
          <PanelStatusBar variant="user" />
        </div>
      </div>
    </div>
  )
}

/**
 * XPORTAL shell — console chrome (Services + Alt+S) + portal sidebar
 * or service shell for /xec2 and /xcontainers.
 */
export function XPortalShell() {
  const location = useLocation()
  const service = matchService(location.pathname)
  const { entitled } = usePortalEntitlements()
  const [searchOpen, setSearchOpen] = useState(false)
  const [searchQuery, setSearchQuery] = useState('')
  const searchInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey && (e.key === 's' || e.key === 'S')) {
        e.preventDefault()
        setSearchOpen(true)
        searchInputRef.current?.focus()
      }
      if (e.key === 'Escape') {
        setSearchOpen(false)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    setSearchOpen(false)
  }, [location.pathname])

  const product = headerProduct()

  if (service) {
    return (
      <div
        data-product={product}
        className="watch-face relative flex h-svh w-full flex-col overflow-hidden"
      >
        <div className="watch-vignette pointer-events-none absolute inset-0" aria-hidden="true" />
        <MaintenanceBanner />
        <XPortalConsoleHeader
          searchOpen={searchOpen}
          onSearchOpenChange={setSearchOpen}
          searchQuery={searchQuery}
          onSearchQueryChange={setSearchQuery}
          searchInputRef={searchInputRef}
        />
        <XPortalServiceShell service={service} />
      </div>
    )
  }

  return (
    <div
      data-product={product}
      className="watch-face relative flex h-svh w-full flex-col overflow-hidden"
    >
      <div className="watch-vignette pointer-events-none absolute inset-0" aria-hidden="true" />
      <MaintenanceBanner />
      <XPortalConsoleHeader
        searchOpen={searchOpen}
        onSearchOpenChange={setSearchOpen}
        searchQuery={searchQuery}
        onSearchQueryChange={setSearchQuery}
        searchInputRef={searchInputRef}
      />
      <div className="relative z-10 flex min-h-0 flex-1">
        <aside className="relative z-20 flex h-full w-52 shrink-0 flex-col border-r border-white/8 bg-[#0f1115]">
          <div className="px-4 pt-4">
            <span className="hud-label text-muted-foreground/70">portal</span>
          </div>
          <nav className="flex flex-1 flex-col gap-1 overflow-y-auto px-3 py-2">
            <NavLink
              to="/"
              end
              className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
            >
              <Home className="size-4" />
              Dashboard
            </NavLink>
            {entitled('xvpn') && (
              <NavLink
                to="/devices"
                className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
              >
                <Laptop className="size-4" />
                VPN
              </NavLink>
            )}
            {(entitled('xmongodb') ||
              entitled('xredis') ||
              entitled('xmq') ||
              entitled('xlb') ||
              entitled('xpostgres')) && (
              <NavLink
                to="/services"
                className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
              >
                <Server className="size-4" />
                Serviços
              </NavLink>
            )}
            <NavLink
              to="/account"
              className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
            >
              <UserRound className="size-4" />
              Conta
            </NavLink>
            <NavLink
              to="/billing"
              className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
            >
              <CreditCard className="size-4" />
              Faturas
            </NavLink>
          </nav>
        </aside>
        <div className="relative z-10 flex min-w-0 flex-1 flex-col">
          <main className="min-h-0 min-w-0 flex-1 overflow-y-auto p-6 md:p-8">
            <PageHeading variant="user" />
            <AnimatePresence mode="wait">
              <motion.div
                key={location.pathname}
                initial={{ opacity: 0, y: 8 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.22, ease: 'easeOut' }}
              >
                <Outlet />
              </motion.div>
            </AnimatePresence>
          </main>
          <PanelStatusBar variant="user" />
        </div>
      </div>
    </div>
  )
}

/** Placeholder for service sub-pages until later phases. */
export function XPortalServicePlaceholder({ title }: { title: string }) {
  return (
    <div className="rounded-lg border border-white/10 bg-black/20 p-8">
      <div className="mb-2 flex items-center gap-2 text-muted-foreground">
        <Cpu className="size-4" />
        <span className="hud-label">console</span>
      </div>
      <h2 className="font-display text-xl font-semibold">{title}</h2>
      <p className="mt-2 max-w-lg text-sm text-muted-foreground">
        Secção do service shell (P0). Conteúdo completo chega nas fases seguintes do redesign
        console AWS.
      </p>
      <div className="mt-4 flex gap-2">
        <Button variant="outline" size="sm" asChild>
          <Link to="/xec2">XEC2 Instances</Link>
        </Button>
        <Button variant="outline" size="sm" asChild>
          <Link to="/xcontainers">
            <Box className="size-4" />
            XContainers
          </Link>
        </Button>
      </div>
    </div>
  )
}
