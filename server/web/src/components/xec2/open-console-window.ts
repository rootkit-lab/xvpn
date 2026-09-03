import { productKind } from '@/lib/product-host'

export type XEC2ConsoleKind = 'console' | 'vnc'

/** Path for serial (`console`) or noVNC (`vnc`) popout — xportal vs xadmin. */
export function xec2ConsolePath(
  kind: XEC2ConsoleKind,
  instanceId: number,
  hostname = typeof window !== 'undefined' ? window.location.hostname : '',
): string {
  const suffix = kind === 'vnc' ? 'vnc' : 'console'
  if (productKind(hostname) === 'xadmin-corp') {
    return `/admin/xec2/instances/${instanceId}/${suffix}`
  }
  return `/xec2/instances/${instanceId}/${suffix}`
}

/**
 * Open serial/VNC console in a dedicated browser window (same origin → cookie + ws-token).
 * If the popup is blocked, navigates the current tab to the console route.
 */
export function openXEC2ConsoleWindow(kind: XEC2ConsoleKind, instanceId: number): void {
  const path = xec2ConsolePath(kind, instanceId)
  const name = `xec2-${kind}-${instanceId}`
  const features = 'popup=yes,width=1280,height=800'
  const win = window.open(path, name, features)
  if (win) {
    try {
      win.opener = null
    } catch {
      /* ignore cross-origin / locked opener */
    }
    win.focus()
    return
  }
  window.location.assign(path)
}
