import { afterEach, describe, expect, it, vi } from 'vitest'
import { openXEC2ConsoleWindow, xec2ConsolePath } from './open-console-window'

describe('xec2ConsolePath', () => {
  it('uses xportal path by default', () => {
    expect(xec2ConsolePath('vnc', 42, 'xportal.corp.ihuull.com')).toBe('/xec2/instances/42/vnc')
    expect(xec2ConsolePath('console', 42, 'xportal.corp.ihuull.com')).toBe('/xec2/instances/42/console')
  })

  it('uses admin path on xadmin.corp', () => {
    expect(xec2ConsolePath('vnc', 7, 'xadmin.corp.ihuull.com')).toBe('/admin/xec2/instances/7/vnc')
    expect(xec2ConsolePath('console', 7, 'xadmin.corp.ihuull.com')).toBe('/admin/xec2/instances/7/console')
  })
})

describe('openXEC2ConsoleWindow', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('opens a named popup window', () => {
    const focus = vi.fn()
    const opened = { opener: window as Window | null, focus }
    const open = vi.fn(() => opened)
    vi.stubGlobal('open', open)
    openXEC2ConsoleWindow('vnc', 99)
    expect(open).toHaveBeenCalledWith(
      expect.stringMatching(/\/xec2\/instances\/99\/vnc$|\/admin\/xec2\/instances\/99\/vnc$/),
      'xec2-vnc-99',
      'popup=yes,width=1280,height=800',
    )
    expect(opened.opener).toBeNull()
    expect(focus).toHaveBeenCalled()
  })

  it('falls back to same-tab navigation when popup blocked', () => {
    const assign = vi.fn()
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...window.location, assign, hostname: window.location.hostname },
    })
    vi.stubGlobal('open', vi.fn(() => null))
    openXEC2ConsoleWindow('console', 3)
    expect(assign).toHaveBeenCalledWith(
      expect.stringMatching(/\/xec2\/instances\/3\/console$|\/admin\/xec2\/instances\/3\/console$/),
    )
  })
})
