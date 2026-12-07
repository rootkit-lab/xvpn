import { describe, expect, it } from 'vitest'
import {
  filterServiceCatalog,
  SERVICE_CATALOG,
  SERVICE_CATEGORIES,
  serviceDisplayLabel,
} from './xportal-service-catalog'

describe('xportal-service-catalog', () => {
  it('lista todas as categorias do wireframe', () => {
    expect(SERVICE_CATEGORIES).toEqual(['Compute', 'Network', 'Database'])
    const byCat = Object.fromEntries(
      SERVICE_CATEGORIES.map((c) => [c, SERVICE_CATALOG.filter((s) => s.category === c).length]),
    )
    expect(byCat.Compute).toBeGreaterThanOrEqual(2)
    expect(byCat.Network).toBeGreaterThanOrEqual(2)
    expect(byCat.Database).toBeGreaterThanOrEqual(4)
  })

  it('filtra por keyword e mostra XVPN Devices no search', () => {
    const xvpn = SERVICE_CATALOG.find((s) => s.id === 'xvpn')
    expect(serviceDisplayLabel(xvpn!)).toBe('XVPN Devices')
    expect(filterServiceCatalog('xec2').some((s) => s.id === 'xec2')).toBe(true)
    expect(filterServiceCatalog('vdi').some((s) => s.id === 'xvdi')).toBe(true)
    expect(filterServiceCatalog('wireguard').some((s) => s.id === 'xvpn')).toBe(true)
    expect(filterServiceCatalog('zzznomatch')).toEqual([])
  })
})
