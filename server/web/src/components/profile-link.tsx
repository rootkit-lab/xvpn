import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { PANEL_ORIGIN, productKind } from '@/lib/product-host'

/** Link para a página de perfil da conta (sem rede social). */
export function ProfileLink({
  username,
  className,
  children,
}: {
  username: string
  className?: string
  children: ReactNode
}) {
  const onPanel = productKind() === 'xvpn'
  const path = '/my/profile'
  if (onPanel) {
    return (
      <Link to={path} className={className} title={username}>
        {children}
      </Link>
    )
  }
  return (
    <a href={`${PANEL_ORIGIN}${path}`} className={className} title={username}>
      {children}
    </a>
  )
}
