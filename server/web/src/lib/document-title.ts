import { PRODUCT_META } from '@xvpn/ui/react/products'
import { headerProduct } from '@/lib/product-host'
import { pageMetaForPath } from '@/lib/page-meta'

export function titleBrand(hostname: string, pathname: string): string {
  return PRODUCT_META[headerProduct(hostname, pathname)].label
}

function lastPathSegment(pathname: string, prefix: RegExp): string {
  const m = pathname.match(prefix)
  if (!m?.[1]) return ''
  try {
    return decodeURIComponent(m[1])
  } catch {
    return m[1]
  }
}

/** Rótulo à esquerda do · — pasta ou título da rota. */
export function titlePage(opts: {
  hostname: string
  pathname: string
  pageOverride?: string
}): string {
  const override = opts.pageOverride?.trim()
  if (override) return override

  const path = opts.pathname.replace(/\/+$/, '') || '/'
  if (path === '/login' || path === '/my/login' || path === '/admin/login') {
    return 'Entrar'
  }
  const app = lastPathSegment(path, /^\/app\/([^/]+)/)
  if (app) return app
  if (path === '/') return ''

  const page = pageMetaForPath(opts.pathname, opts.hostname).title.trim()
  const brand = titleBrand(opts.hostname, opts.pathname)
  if (!page || page === brand || page === 'Painel') return ''
  return page
}

export function documentTitle(opts: {
  hostname: string
  pathname: string
  pageOverride?: string
}): string {
  const brand = titleBrand(opts.hostname, opts.pathname)
  const page = titlePage(opts)
  return page && page !== brand ? `${page} · ${brand}` : brand
}
