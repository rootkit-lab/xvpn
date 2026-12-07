import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import type { ReactNode } from 'react'

vi.mock('@/hooks/use-polling-data', () => ({
  usePollingData: () => ({
    data: {
      usage: [
        { product: 'xec2', entitled: true },
        { product: 'xcontainers', entitled: false },
        { product: 'xvpn', entitled: true },
      ],
    },
    error: null,
    loading: false,
    reload: vi.fn(),
  }),
}))

vi.mock('@/lib/auth-context', () => ({
  useAuth: () => ({
    user: { username: 'rootkit', role: 'owner' },
    logout: vi.fn(),
  }),
}))

vi.mock('@/lib/product-host', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/product-host')>()
  return {
    ...actual,
    headerProduct: () => 'xportal' as const,
    productKind: () => 'xportal' as const,
  }
})

vi.mock('@/components/layout/panel-status-bar', () => ({
  PanelStatusBar: () => <footer data-testid="status-bar" />,
}))

vi.mock('@/components/layout/maintenance-banner', () => ({
  MaintenanceBanner: () => null,
}))

vi.mock('@/components/layout/app-settings-button', () => ({
  AppSettingsButton: () => null,
}))

vi.mock('@/components/layout/account-menu', () => ({
  AccountMenu: () => <button type="button">Account</button>,
  ProductSwitcher: () => null,
}))

import { ServicesMegaMenuGrid, XPortalShell } from './xportal-shell'

function wrap(ui: ReactNode, path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="*" element={ui} />
      </Routes>
    </MemoryRouter>,
  )
}

const entitled = (product: string) => {
  if (product === 'xcontainers') return false
  if (product === 'xec2' || product === 'xvpn') return true
  return false
}

afterEach(cleanup)

describe('XPortalShell console chrome', () => {
  it('mostra Services no header do portal', () => {
    wrap(<XPortalShell />, '/')
    expect(screen.getByRole('button', { name: /Services/i })).toBeInTheDocument()
    expect(screen.getByLabelText('Search services')).toBeInTheDocument()
  })

  it('portal slim: Dashboard / Conta / Faturas sem compute flat', () => {
    wrap(<XPortalShell />, '/')
    const portal = screen.getByRole('navigation', { name: 'Portal' })
    expect(portal).toHaveTextContent('Dashboard')
    expect(portal).toHaveTextContent('Conta')
    expect(portal).toHaveTextContent('Faturas')
    expect(portal).not.toHaveTextContent('XEC2')
    expect(portal).not.toHaveTextContent('XContainers')
    expect(portal).not.toHaveTextContent('VPN')
  })

  it('em /xec2 mostra service nav, breadcrumb e Instances activo', () => {
    wrap(<XPortalShell />, '/xec2')
    expect(screen.getByRole('navigation', { name: 'XEC2 navigation' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Instances' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'EC2 Dashboard' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toHaveTextContent(/XEC2/)
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toHaveTextContent(/Instances/)
  })

  it('em /xcontainers mostra service shell equivalente', () => {
    wrap(<XPortalShell />, '/xcontainers')
    expect(screen.getByRole('navigation', { name: 'XContainers navigation' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Containers' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toHaveTextContent(/XContainers/)
  })

  it('em /xec2/launch mostra breadcrumb Launch an instance', () => {
    wrap(<XPortalShell />, '/xec2/launch')
    const crumb = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(crumb).toHaveTextContent(/XEC2/)
    expect(crumb).toHaveTextContent(/Instances/)
    expect(crumb).toHaveTextContent(/Launch an instance/)
  })

  it('em /xcontainers/launch mostra breadcrumb Launch a container', () => {
    wrap(<XPortalShell />, '/xcontainers/launch')
    const crumb = screen.getByRole('navigation', { name: 'Breadcrumb' })
    expect(crumb).toHaveTextContent(/XContainers/)
    expect(crumb).toHaveTextContent(/Containers/)
    expect(crumb).toHaveTextContent(/Launch a container/)
  })

  it('hamburger colapsa a service nav', () => {
    wrap(<XPortalShell />, '/xec2')
    expect(screen.getByRole('navigation', { name: 'XEC2 navigation' })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Collapse service navigation/i }))
    expect(screen.queryByRole('navigation', { name: 'XEC2 navigation' })).not.toBeInTheDocument()
  })

  it('Services mega-menu: categorias Compute/Network/Database', () => {
    render(
      <MemoryRouter>
        <ServicesMegaMenuGrid entitled={entitled} loading={false} menuFilter="" />
      </MemoryRouter>,
    )
    const menu = screen.getByTestId('services-mega-menu')
    expect(menu).toHaveTextContent('Compute')
    expect(menu).toHaveTextContent('Network')
    expect(menu).toHaveTextContent('Database')
    expect(screen.getByRole('link', { name: /XEC2/i })).toBeInTheDocument()
    expect(screen.getByText('XContainers')).toBeInTheDocument()
    expect(screen.getAllByText('Upgrade').length).toBeGreaterThan(0)
  })

  it('Alt+S abre overlay de search com produtos', async () => {
    wrap(<XPortalShell />, '/')
    fireEvent.keyDown(window, { key: 's', altKey: true })
    const dialog = await screen.findByRole('dialog', { name: /Search products/i })
    expect(within(dialog).getByText('XVPN Devices')).toBeInTheDocument()
    expect(within(dialog).getByText('XContainers')).toBeInTheDocument()
  })

  it('search overlay: filtro sem matches e Esc fecha', async () => {
    wrap(<XPortalShell />, '/')
    fireEvent.keyDown(window, { key: 's', altKey: true })
    const dialog = await screen.findByRole('dialog', { name: /Search products/i })
    const input = within(dialog).getByRole('textbox')
    fireEvent.change(input, { target: { value: 'zzznomatch' } })
    expect(screen.getByText('No matches')).toBeInTheDocument()
    fireEvent.keyDown(window, { key: 'Escape' })
    await waitFor(() => {
      expect(screen.queryByRole('dialog', { name: /Search products/i })).not.toBeInTheDocument()
    })
  })

  it('search overlay: XContainers sem entitlement mostra Upgrade', async () => {
    wrap(<XPortalShell />, '/')
    fireEvent.click(screen.getByLabelText('Search services'))
    const dialog = await screen.findByRole('dialog', { name: /Search products/i })
    expect(within(dialog).getAllByText('Upgrade').length).toBeGreaterThan(0)
    expect(within(dialog).getByRole('link', { name: /XEC2/i })).toBeInTheDocument()
  })
})
