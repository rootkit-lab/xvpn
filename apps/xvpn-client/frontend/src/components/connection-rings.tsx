import { memo } from 'react'

import { useWindowVisible } from '@/hooks/use-window-visible'

/** Anéis concêntricos estilo Activity Rings do watchOS — decorativo. */
export const ConnectionRings = memo(function ConnectionRings({
  className = '',
  active = false,
  reconnecting = false,
}: {
  className?: string
  active?: boolean
  reconnecting?: boolean
}) {
  const visible = useWindowVisible()
  const track = 'color-mix(in oklch, var(--foreground) 12%, transparent)'
  // Ativo = verde "protegido"; reconectando = âmbar; idle = azul marca.
  const accent = reconnecting ? 'var(--glow-amber)' : active ? 'var(--glow-safe)' : 'var(--glow)'
  const accentSoft = reconnecting
    ? 'color-mix(in oklch, var(--glow-amber) 55%, white)'
    : active
      ? 'color-mix(in oklch, var(--glow-safe) 60%, white)'
      : 'color-mix(in oklch, var(--glow) 55%, white)'
  // Só gira durante reconexão — VPN estável usa anéis estáticos (WebKitGTK não aguenta
  // 3 spins SVG + blur 24/7).
  const spinning = reconnecting && visible
  const uid = 'xvpn-rings'

  return (
    <div className={`pointer-events-none select-none ${className}`} aria-hidden="true">
      <svg viewBox="0 0 200 200" className="h-full w-full overflow-visible" shapeRendering="geometricPrecision">
        <defs>
          <linearGradient id={`${uid}-grad`} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor={accentSoft} stopOpacity="1" />
            <stop offset="55%" stopColor={accent} stopOpacity="1" />
            <stop offset="100%" stopColor={accent} stopOpacity="0.35" />
          </linearGradient>
        </defs>

        <circle cx="100" cy="100" r="88" fill="none" stroke={track} strokeWidth="10" strokeLinecap="round" />
        <circle cx="100" cy="100" r="72" fill="none" stroke={track} strokeWidth="10" strokeLinecap="round" />
        <circle cx="100" cy="100" r="56" fill="none" stroke={track} strokeWidth="10" strokeLinecap="round" />

        <g
          style={{
            transformOrigin: '100px 100px',
            animation: spinning ? 'watch-ring-spin 16s linear infinite' : undefined,
          }}
        >
          <circle
            cx="100"
            cy="100"
            r="88"
            fill="none"
            stroke={`url(#${uid}-grad)`}
            strokeWidth="10"
            strokeLinecap="round"
            strokeDasharray={active ? '420 554' : reconnecting ? '110 554' : '40 554'}
            strokeDashoffset="90"
            className="transition-[stroke-dasharray,opacity] duration-700 ease-out"
            opacity={active || reconnecting ? 1 : 0.4}
          />
        </g>
        <g
          style={{
            transformOrigin: '100px 100px',
            animation: spinning ? 'watch-ring-spin-rev 22s linear infinite' : undefined,
          }}
        >
          <circle
            cx="100"
            cy="100"
            r="72"
            fill="none"
            stroke={accent}
            strokeWidth="10"
            strokeLinecap="round"
            strokeDasharray={active ? '300 452' : reconnecting ? '90 452' : '30 452'}
            strokeDashoffset="50"
            className="transition-[stroke-dasharray,opacity] duration-700 ease-out"
            opacity={active || reconnecting ? 0.9 : 0.28}
          />
        </g>
        <g
          style={{
            transformOrigin: '100px 100px',
            animation: spinning ? 'watch-ring-spin 28s linear infinite' : undefined,
          }}
        >
          <circle
            cx="100"
            cy="100"
            r="56"
            fill="none"
            stroke={accentSoft}
            strokeWidth="10"
            strokeLinecap="round"
            strokeDasharray={active ? '210 352' : reconnecting ? '70 352' : '24 352'}
            className="transition-[stroke-dasharray,opacity] duration-700 ease-out"
            opacity={active || reconnecting ? 0.75 : 0.22}
          />
        </g>
      </svg>
    </div>
  )
})
