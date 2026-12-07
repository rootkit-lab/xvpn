import { describe, expect, it } from 'vitest'
import {
  buildLaunchSummaryLines,
  containerFqdn,
  filterContainers,
  formatContainerId,
  formatExtraPorts,
  isValidContainerSlug,
  parseEnvText,
} from './helpers'
import type { XContainer } from '@/lib/api'

function stub(partial: Partial<XContainer> & Pick<XContainer, 'id' | 'name' | 'status'>): XContainer {
  return {
    image: 'ubuntu:24.04',
    host_port: 0,
    network: 'vpn',
    cpu_limit: '1',
    mem_limit: '512m',
    url: '',
    fqdn: `${partial.name}.container.ihuull.com`,
    created_at: '',
    updated_at: '',
    ...partial,
  }
}

describe('xcontainers helpers', () => {
  it('formats container ids', () => {
    expect(formatContainerId(1)).toBe('c-00000001')
  })

  it('validates slugs and fqdn', () => {
    expect(isValidContainerSlug('my-app')).toBe(true)
    expect(isValidContainerSlug('A')).toBe(false)
    expect(containerFqdn('web')).toBe('web.container.ihuull.com')
  })

  it('parses env text', () => {
    expect(parseEnvText('KEY=value\nPORT=80').keys).toEqual({ KEY: 'value', PORT: '80' })
    expect(parseEnvText('badline').error).toBeTruthy()
  })

  it('builds summary lines', () => {
    const lines = buildLaunchSummaryLines({
      name: 'app',
      fqdn: 'app.container.ihuull.com',
      image: 'ubuntu:24.04',
      network: 'VPN only',
      cpu: '1',
      mem: '512m',
      ports: ':80',
      envCount: 2,
    })
    expect(lines.find((l) => l.label === 'FQDN')?.value).toBe('app.container.ihuull.com')
  })

  it('formats extra ports', () => {
    expect(formatExtraPorts(stub({ id: 1, name: 'a', status: 'running' }))).toBe(':80')
  })

  it('filters by query and state', () => {
    const items = [
      stub({ id: 1, name: 'web', status: 'running' }),
      stub({ id: 2, name: 'db', status: 'stopped' }),
    ]
    expect(filterContainers(items, 'web', 'all')).toHaveLength(1)
    expect(filterContainers(items, '', 'stopped')).toHaveLength(1)
  })
})
