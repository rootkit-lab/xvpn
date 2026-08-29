import { NavLink } from 'react-router-dom'
import { CreditCard, Home, Laptop, UserRound } from 'lucide-react'
import { SystemChrome } from '@/components/layout/system-chrome'
import { cn } from '@/lib/utils'

export function XPortalShell() {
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
          <NavLink to="/devices" className={({ isActive }) => cn('nav-link', isActive && 'nav-link-active')}>
            <Laptop className="size-4" />
            Dispositivos
          </NavLink>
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
