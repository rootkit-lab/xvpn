import { useCallback } from 'react'
import { NavLink } from 'react-router-dom'
import { Box, Cpu, CreditCard, Home, Laptop, Server, UserRound } from 'lucide-react'
import { SystemChrome } from '@/components/layout/system-chrome'
import { cn } from '@/lib/utils'
import { api } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'

/**
 * Sidebar XPORTAL — labels de produto; rotas estáveis:
 * /devices (VPN), /xec2, /xcontainers, /services.
 */
export function XPortalShell() {
  const fetchPortal = useCallback(() => api.getMyPortal(), [])
  const { data } = usePollingData(fetchPortal, 60_000)
  const entitled = (product: string) => data?.usage.find((u) => u.product === product)?.entitled

  return (
    <SystemChrome
      variant="user"
      subtitle="portal"
      nav={
        <nav className="flex flex-1 flex-col gap-1 overflow-y-auto px-3 py-2">
          <NavLink to="/" end className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
            <Home className="size-4" />
            Dashboard
          </NavLink>
          {entitled('xvpn') !== false && (
            <NavLink to="/devices" className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
              <Laptop className="size-4" />
              VPN
            </NavLink>
          )}
          {entitled('xec2') !== false && (
            <NavLink to="/xec2" className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
              <Cpu className="size-4" />
              XEC2
            </NavLink>
          )}
          {entitled('xcontainers') && (
            <NavLink
              to="/xcontainers"
              className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}
            >
              <Box className="size-4" />
              XContainers
            </NavLink>
          )}
          {(entitled('xmongodb') ||
            entitled('xredis') ||
            entitled('xmq') ||
            entitled('xlb') ||
            entitled('xpostgres')) && (
            <NavLink to="/services" className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
              <Server className="size-4" />
              Serviços
            </NavLink>
          )}
          <NavLink to="/account" className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
            <UserRound className="size-4" />
            Conta
          </NavLink>
          <NavLink to="/billing" className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
            <CreditCard className="size-4" />
            Faturas
          </NavLink>
        </nav>
      }
    />
  )
}
