import { describe, expect, it } from 'vitest'
import { filterContainers, formatContainerId } from './helpers'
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

  it('filters by query and state', () => {
    const items = [
      stub({ id: 1, name: 'web', status: 'running' }),
      stub({ id: 2, name: 'db', status: 'stopped' }),
    ]
    expect(filterContainers(items, 'web', 'all')).toHaveLength(1)
    expect(filterContainers(items, '', 'stopped')).toHaveLength(1)
    expect(filterContainers(items, 'c-00000002', 'all')[0]?.name).toBe('db')
  })
})
