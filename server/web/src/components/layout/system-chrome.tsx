import type { ReactNode } from 'react'
import { Outlet, useLocation } from 'react-router-dom'
import { AnimatePresence, motion } from 'framer-motion'
import { cn } from '@/lib/utils'
import { headerProduct } from '@/lib/product-host'
import { PanelHeader } from '@/components/layout/panel-header'
import { PageHeading } from '@/components/layout/page-heading'
import { PanelStatusBar } from '@/components/layout/panel-status-bar'
import { MaintenanceBanner } from '@/components/layout/maintenance-banner'

/** Chrome de sistema compartilhado — nav esquerda, conteúdo à direita. */
export function SystemChrome({
  variant,
  subtitle,
  nav,
  className,
  asideClassName,
  mainClassName,
}: {
  variant: 'user' | 'admin' | 'social'
  subtitle: string
  nav: ReactNode
  className?: string
  asideClassName?: string
  mainClassName?: string
}) {
  const location = useLocation()
  const product = headerProduct()

  return (
    <div
      data-product={product}
      className={cn('watch-face relative flex h-svh w-full flex-col overflow-hidden', className)}
    >
      <div className="watch-vignette pointer-events-none absolute inset-0" aria-hidden="true" />
      <MaintenanceBanner />
      <PanelHeader variant={variant} />
      <div className="relative z-10 flex min-h-0 flex-1">
        <aside
          className={cn(
            'relative z-20 flex h-full w-60 shrink-0 flex-col border-r border-white/8',
            variant === 'admin' ? 'w-64' : '',
            'watch-complication',
            asideClassName,
          )}
        >
          <div className={cn('px-5 pt-4', variant === 'admin' && 'px-6')}>
            <span className="hud-label text-muted-foreground/70">{subtitle}</span>
          </div>
          {variant === 'admin' && <div className="scanline mx-3 mt-3" />}
          {nav}
        </aside>
        <div className="relative z-10 flex min-w-0 flex-1 flex-col">
          <div className="flex min-h-0 flex-1">
            <main
              className={cn(
                'min-h-0 min-w-0 flex-1 overflow-y-auto',
                variant === 'admin' ? 'p-8' : 'p-6 md:p-8',
                mainClassName,
              )}
            >
              <PageHeading variant={variant} />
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
          </div>
          <PanelStatusBar variant={variant === 'admin' ? 'admin' : 'user'} />
        </div>
      </div>
    </div>
  )
}
