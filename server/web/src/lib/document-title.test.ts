import { describe, expect, it } from 'vitest'
import { documentTitle, titleBrand, titlePage } from '@/lib/document-title'

describe('titleBrand', () => {
  it('usa o produto do host', () => {
    expect(titleBrand('xvpn.ihuull.com', '/')).toBe('XVPN')
    expect(titleBrand('xgit.corp.ihuull.com', '/')).toBe('XGIT')
    expect(titleBrand('marketplace.ihuull.com', '/')).toBe('Marketplace')
  })
})

describe('documentTitle', () => {
  it('marca só a brand na raiz', () => {
    expect(documentTitle({ hostname: 'xvpn.ihuull.com', pathname: '/' })).toBe('XVPN')
  })

  it('aceita override de página', () => {
    expect(
      documentTitle({
        hostname: 'xvpn.ihuull.com',
        pathname: '/my/files',
        pageOverride: 'docs',
      }),
    ).toBe('docs · XVPN')
  })

  it('login', () => {
    expect(titlePage({ hostname: 'xvpn.ihuull.com', pathname: '/my/login' })).toBe('Entrar')
  })
})
