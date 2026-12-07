import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom'
import {
  Box,
  Cpu,
  CreditCard,
  Home,
  Info,
  LayoutGrid,
  Lock,
  Menu,
  Search,
  UserRound,
} from 'lucide-react'
import { ProductMark } from '@xvpn/ui/react/product-mark'
import { AccountMenu, ProductSwitcher } from '@/components/layout/account-menu'
import { AppSettingsButton } from '@/components/layout/app-settings-button'
import { MaintenanceBanner } from '@/components/layout/maintenance-banner'
import { PanelStatusBar } from '@/components/layout/panel-status-bar'
import { PageHeading } from '@/components/layout/page-heading'
import { XPortalSearchOverlay } from '@/components/layout/xportal-search-overlay'
import {
  filterServiceCatalog,
  SERVICE_CATEGORIES,
} from '@/components/layout/xportal-service-catalog'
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

/** Dark ihuull tokens — same set as desktop-app-ui / shared/ui `$dark`. */
const CONSOLE_HEADER = 'chrome-bar border-border text-foreground'
const SERVICE_BAR = 'bg-card text-foreground border-border'
const SERVICE_NAV = 'bg-card text-foreground border-border'

function usePortalEntitlements() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data, loading } = usePollingData(fetchPortal, 60_000)
  const entitled = useCallback(
    (product: string) => {
      if (loading) return false
      const row = data?.usage.find((u) => u.product === product)
      if (row === undefined) {
        if (product === 'xcontainers' || product === 'xvdi') return false
        if (product === 'xec2' || product === 'xvpn') return true
        return false
      }
      return row.entitled
    },
    [data, loading],
  )
  return { data, entitled, loading }
}

function ServicesMenuSkeleton() {
  return (
    <div className="grid gap-3 sm:grid-cols-3" data-testid="services-menu-skeleton">
      {SERVICE_CATEGORIES.map((cat) => (
        <div key={cat}>
          <div className="mb-2 h-3 w-16 animate-pulse rounded bg-white/10" />
          <div className="space-y-2">
            <div className="h-10 animate-pulse rounded-md bg-white/8" />
            <div className="h-10 animate-pulse rounded-md bg-white/8" />
          </div>
        </div>
      ))}
    </div>
  )
}

/** Mega-menu grid — exported for unit tests (Radix dropdown is awkward in jsdom). */
export function ServicesMegaMenuGrid({
  entitled,
  loading,
  menuFilter,
  onItemNavigate,
}: {
  entitled: (product: string) => boolean
  loading: boolean
  menuFilter: string
  onItemNavigate?: () => void
}) {
  const filtered = useMemo(() => filterServiceCatalog(menuFilter), [menuFilter])
  if (loading) return <ServicesMenuSkeleton />
  return (
    <div className="grid gap-3 sm:grid-cols-3" data-testid="services-mega-menu">
      {SERVICE_CATEGORIES.map((cat) => {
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
                        onClick={onItemNavigate}
                        className="block rounded-md px-2 py-1.5 hover:bg-white/8"
                      >
                        <span className="font-display text-sm font-medium text-primary">
                          {s.label}
                        </span>
                        <span className="block text-xs text-muted-foreground">{s.description}</span>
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
                          onClick={onItemNavigate}
                          className="shrink-0 text-xs text-orange-400 underline-offset-2 hover:underline"
                          title="Upgrade plan"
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
  )
}

/** Global header AWS-like: logo, Services, search Alt+S, account. */
export function XPortalConsoleHeader({
  searchQuery,
  onSearchOpenChange,
}: {
  searchOpen: boolean
  onSearchOpenChange: (open: boolean) => void
  searchQuery: string
  onSearchQueryChange: (q: string) => void
  searchInputRef: React.RefObject<HTMLInputElement | null>
}) {
  const { entitled, loading: entitlementsLoading } = usePortalEntitlements()
  const [servicesOpen, setServicesOpen] = useState(false)
  const [menuFilter, setMenuFilter] = useState('')

  useEffect(() => {
    if (!servicesOpen) setMenuFilter('')
  }, [servicesOpen])

  return (
    <header
      data-product={headerProduct()}
      className={cn(
        'relative z-30 flex shrink-0 items-center gap-3 border-b px-3 py-2 md:px-4',
        CONSOLE_HEADER,
      )}
    >
      <Link to="/" className="flex shrink-0 items-center gap-2" aria-label="XPORTAL">
        <span className="flex size-8 items-center justify-center rounded-[10px] bg-white/10">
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
            className="gap-1.5 font-display text-sm text-foreground/90 hover:bg-white/10 hover:text-foreground"
          >
            <LayoutGrid className="size-3.5" aria-hidden />
            Services
            <span className="text-muted-foreground">▾</span>
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          className="w-[min(92vw,640px)] border-border bg-popover p-3 text-popover-foreground"
          onEscapeKeyDown={() => setServicesOpen(false)}
        >
          <Input
            value={menuFilter}
            onChange={(e) => setMenuFilter(e.target.value)}
            placeholder="Search services…"
            className="mb-3 h-9 border-border bg-background/60"
            autoFocus
          />
          <ServicesMegaMenuGrid
            entitled={entitled}
            loading={entitlementsLoading}
            menuFilter={menuFilter}
            onItemNavigate={() => setServicesOpen(false)}
          />
        </DropdownMenuContent>
      </DropdownMenu>

      <div className="relative ml-1 min-w-0 max-w-md flex-1">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={searchQuery}
          onFocus={() => onSearchOpenChange(true)}
          onClick={() => onSearchOpenChange(true)}
          placeholder="Search (Alt+S)"
          className="field-glass h-8 cursor-pointer border-border bg-background/50 pl-8 text-sm text-foreground placeholder:text-muted-foreground"
          aria-label="Search services"
          readOnly
        />
      </div>

      <div className="ml-auto flex shrink-0 items-center gap-1.5">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-8 text-muted-foreground hover:bg-white/10 hover:text-foreground"
          aria-label="Help"
          asChild
        >
          <a href="https://docs.ihuull.com" target="_blank" rel="noreferrer">
            <Info className="size-4" />
          </a>
        </Button>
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
      { to: '/xec2/dashboard', label: 'EC2 Dashboard' },
      { to: '/xec2', label: 'Instances', end: true },
      { to: '/xec2/images', label: 'Images' },
      { to: '/xec2/key-pairs', label: 'Key pairs' },
      { to: '/xec2/security-groups', label: 'Security groups' },
    ],
  },
  {
    id: 'xvdi',
    label: 'XVDI',
    basePath: '/xvdi',
    nav: [
      { to: '/xvdi', label: 'Estações', end: true },
      { to: '/xvdi/launch', label: 'Lançar' },
      { to: '/xvdi/stack', label: 'Stack' },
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
  if (service.id === 'xec2' && pathname === '/xec2/launch') {
    return [
      { label: service.label, to: service.basePath },
      { label: 'Instances', to: '/xec2' },
      { label: 'Launch an instance' },
    ]
  }
  if (service.id === 'xvdi' && pathname === '/xvdi/launch') {
    return [
      { label: service.label, to: service.basePath },
      { label: 'Estações', to: '/xvdi' },
      { label: 'Lançar estação' },
    ]
  }
  if (service.id === 'xvdi' && pathname === '/xvdi/stack') {
    return [
      { label: service.label, to: service.basePath },
      { label: 'Stack' },
    ]
  }
  if (service.id === 'xcontainers' && pathname === '/xcontainers/launch') {
    return [
      { label: service.label, to: service.basePath },
      { label: 'Containers', to: '/xcontainers' },
      { label: 'Launch a container' },
    ]
  }
  const crumbs: { label: string; to?: string }[] = [
    { label: service.label, to: service.basePath },
  ]
  const navHit = service.nav.find((n) =>
    n.end ? pathname === n.to : pathname === n.to || pathname.startsWith(`${n.to}/`),
  )
  if (navHit && !(navHit.end && pathname === service.basePath && navHit.to === service.basePath)) {
    if (navHit.to === service.basePath && pathname === service.basePath) {
      crumbs.push({ label: navHit.label })
    } else if (navHit.to !== service.basePath || pathname !== service.basePath) {
      crumbs.push({ label: navHit.label })
    }
  } else if (pathname === service.basePath) {
    crumbs.push({ label: service.nav.find((n) => n.end)?.label ?? 'Overview' })
  }
  return crumbs
}

/** Service bar + left nav + main outlet (AWS EC2-style). */
export function XPortalServiceShell({ service }: { service: ServiceDef }) {
  const location = useLocation()
  const crumbs = breadcrumbs(location.pathname, service)
  const [navOpen, setNavOpen] = useState(true)

  return (
    <div className="relative z-10 flex min-h-0 flex-1 flex-col bg-background">
      <div
        className={cn(
          'flex h-10 shrink-0 items-center gap-2 border-b px-2 text-sm',
          SERVICE_BAR,
        )}
      >
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-8 shrink-0 text-foreground hover:bg-white/8"
          aria-label={navOpen ? 'Collapse service navigation' : 'Expand service navigation'}
          aria-expanded={navOpen}
          onClick={() => setNavOpen((v) => !v)}
        >
          <Menu className="size-4" />
        </Button>
        <nav aria-label="Breadcrumb" className="flex min-w-0 flex-1 items-center gap-1.5 truncate">
          {crumbs.map((c, i) => (
            <span key={`${c.label}-${i}`} className="flex items-center gap-1.5">
              {i > 0 && <span className="text-muted-foreground">›</span>}
              {c.to && i < crumbs.length - 1 ? (
                <Link to={c.to} className="text-primary hover:underline">
                  {c.label}
                </Link>
              ) : (
                <span className="font-medium text-foreground">{c.label}</span>
              )}
            </span>
          ))}
        </nav>
        <span className="hidden items-center gap-1 px-2 text-xs text-muted-foreground sm:inline-flex">
          <Info className="size-3.5" aria-hidden />
          Info
        </span>
      </div>
      <div className="flex min-h-0 flex-1">
        {navOpen && (
          <aside
            className={cn(
              'flex w-52 shrink-0 flex-col border-r py-2',
              SERVICE_NAV,
            )}
          >
            <nav
              className="flex flex-col gap-0.5 px-1.5"
              aria-label={`${service.label} navigation`}
            >
              {service.nav.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) =>
                    cn(
                      'rounded-sm border-l-[3px] px-2.5 py-1.5 font-display text-sm',
                      isActive
                        ? 'border-l-primary bg-primary/10 font-medium text-primary'
                        : 'border-l-transparent text-muted-foreground hover:bg-white/5 hover:text-foreground',
                    )
                  }
                >
                  {item.label}
                </NavLink>
              ))}
            </nav>
          </aside>
        )}
        <div className="relative z-10 flex min-w-0 flex-1 flex-col bg-background text-foreground">
          <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden p-4 md:p-6">
            <AnimatePresence mode="wait">
              <motion.div
                key={location.pathname}
                className="flex min-h-0 flex-1 flex-col overflow-y-auto"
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
 * or service shell for /xec2, /xvdi and /xcontainers.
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
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    setSearchOpen(false)
    setSearchQuery('')
  }, [location.pathname])

  const product = headerProduct()
  const searchOverlay = (
    <XPortalSearchOverlay
      open={searchOpen}
      onOpenChange={setSearchOpen}
      query={searchQuery}
      onQueryChange={setSearchQuery}
      inputRef={searchInputRef}
      entitled={entitled}
    />
  )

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
        {searchOverlay}
        <XPortalServiceShell service={service} />
      </div>
    )
  }

  // Portal slim: Dashboard / Conta / Faturas — compute only via Services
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
      {searchOverlay}
      <div className="relative z-10 flex min-h-0 flex-1">
        <aside className="relative z-20 flex h-full w-52 shrink-0 flex-col border-r border-border bg-card">
          <div className="px-4 pt-4">
            <span className="hud-label text-muted-foreground/70">portal</span>
          </div>
          <nav className="flex flex-1 flex-col gap-1 overflow-y-auto px-3 py-2" aria-label="Portal">
            <NavLink
              to="/"
              end
              className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
            >
              <Home className="size-4" />
              Dashboard
            </NavLink>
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
