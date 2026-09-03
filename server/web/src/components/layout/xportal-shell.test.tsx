import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { MemoryRouter } from 'react-router-dom'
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

import { XPortalShell } from './xportal-shell'

function wrap(ui: ReactNode, path: string) {
  return render(<MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>)
}

afterEach(cleanup)

describe('XPortalShell console chrome', () => {
  it('mostra Services no header do portal', () => {
    wrap(
      <XPortalShell />
      , '/',
    )
    expect(screen.getByRole('button', { name: /Services/i })).toBeInTheDocument()
    expect(screen.getByLabelText('Search services')).toBeInTheDocument()
  })

  it('em /xec2 mostra service nav e breadcrumb', () => {
    wrap(<XPortalShell />, '/xec2')
    expect(screen.getByRole('navigation', { name: 'XEC2 navigation' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Instances' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Breadcrumb' })).toBeInTheDocument()
  })
})
