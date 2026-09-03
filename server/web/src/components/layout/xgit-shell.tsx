import { Outlet } from 'react-router-dom'
import { ProductHeader } from '@xvpn/ui/react/product-header'
import { useAuth } from '@/lib/auth-context'
import { isViewerUpRole } from '@/lib/roles'
import { AccountMenu } from '@/components/layout/account-menu'
import { AppLauncher } from '@/components/layout/app-launcher'
import { AppSettingsButton } from '@/components/layout/app-settings-button'
import { PanelStatusBar } from '@/components/layout/panel-status-bar'
import { MaintenanceBanner } from '@/components/layout/maintenance-banner'

/** Home do forge em xgit.corp — chrome de produto. */
export function XgitShell() {
  const { user } = useAuth()

  return (
    <div data-product="xgit" className="watch-face relative flex h-svh flex-col overflow-hidden">
      <div className="watch-vignette pointer-events-none absolute inset-0" aria-hidden="true" />
      <MaintenanceBanner />
      <ProductHeader
        product="xgit"
        href="/"
        trailing={
          user ? (
            <>
              {isViewerUpRole(user.role) ? <AppSettingsButton kind="xgit" /> : null}
              <AppLauncher variant="xgit" />
              <AccountMenu variant="user" />
            </>
          ) : null
        }
      />
      <div className="relative z-10 flex min-h-0 flex-1">
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex min-h-0 flex-1">
            <main className="min-h-0 min-w-0 flex-1 overflow-y-auto p-6 md:p-8">
              <Outlet />
            </main>
          </div>
          <PanelStatusBar variant="user" />
        </div>
      </div>
    </div>
  )
}
