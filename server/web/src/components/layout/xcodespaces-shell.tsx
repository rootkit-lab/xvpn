import { Outlet } from 'react-router-dom'
import { ProductHeader } from '@xvpn/ui/react/product-header'
import { useAuth } from '@/lib/auth-context'
import { AccountMenu } from '@/components/layout/account-menu'
import { AppLauncher } from '@/components/layout/app-launcher'
import { PanelStatusBar } from '@/components/layout/panel-status-bar'
import { MaintenanceBanner } from '@/components/layout/maintenance-banner'

export function XcodespacesShell() {
  const { user } = useAuth()

  return (
    <div data-product="xcodespaces" className="watch-face relative flex h-svh flex-col overflow-hidden">
      <div className="watch-vignette pointer-events-none absolute inset-0" aria-hidden="true" />
      <MaintenanceBanner />
      <ProductHeader
        product="xcodespaces"
        href="/"
        trailing={
          user ? (
            <>
              <AppLauncher variant="xgit" />
              <AccountMenu variant="user" />
            </>
          ) : null
        }
      />
      <div className="relative z-10 flex min-h-0 flex-1">
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex min-h-0 flex-1">
            <main className="min-h-0 min-w-0 flex-1 overflow-hidden">
              <Outlet />
            </main>
          </div>
          <PanelStatusBar variant="user" />
        </div>
      </div>
    </div>
  )
}
