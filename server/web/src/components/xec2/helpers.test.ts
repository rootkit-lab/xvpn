import { describe, expect, it } from 'vitest'
import {
  buildLaunchSummaryLines,
  buildLaunchTags,
  buildRdpContents,
  buildSshCommand,
  clampRootDiskGiB,
  encodeLaunchUserData,
  filterInstances,
  formatInstanceId,
  formatVolumeId,
  instanceAvailabilityZone,
  instanceConnectHost,
  isWindowsOs,
  isRouterOSInstance,
  routerOSWinboxTarget,
  pickWindowsSafePlan,
  planSupportsWindows,
  resolveConnectHost,
  sgShowsAnywhereWarning,
  statusCheckLabel,
  statusCheckTextClass,
  statusCheckTone,
  userDataPlaceholder,
  XEC2_PUBLIC_IPV4,
} from './helpers'
import type { XEC2Instance, XEC2Plan } from '@/lib/api'

describe('xec2 helpers', () => {
  it('formats instance ids like AWS', () => {
    expect(formatInstanceId(1)).toBe('i-00000001')
    expect(formatInstanceId(255)).toBe('i-000000ff')
  })

  it('detects windows and blocks small plans', () => {
    expect(isWindowsOs('windows')).toBe(true)
    expect(isWindowsOs('linux')).toBe(false)
    const micro: XEC2Plan = {
      name: 'ec2.micro',
      vcpu: 1,
      memory_mb: 2048,
      disk_gb: 40,
      os_types: ['linux'],
    }
    const small: XEC2Plan = {
      name: 'ec2.small',
      vcpu: 2,
      memory_mb: 4096,
      disk_gb: 80,
      os_types: ['linux', 'windows'],
    }
    expect(planSupportsWindows(micro)).toBe(false)
    expect(planSupportsWindows(small)).toBe(true)
    expect(pickWindowsSafePlan([micro, small], 'ec2.micro')).toBe('ec2.small')
  })

  it('detects RouterOS Winbox target', () => {
    const ros: XEC2Instance = {
      id: 8,
      name: 'test-ros',
      hostname: 'test-ros',
      status: 'stopped',
      plan_name: 'ec2.micro',
      os_type: 'linux',
      image_id: 'ami-routeros',
      vpn_domain: 'test-ros.ec2.corp.ihuull.com',
      client_id: 1,
      created_at: '2026-01-01T00:00:00Z',
      updated_at: '2026-01-01T00:00:00Z',
    }
    expect(isRouterOSInstance(ros)).toBe(true)
    expect(routerOSWinboxTarget(ros)).toBe('test-ros.ec2.corp.ihuull.com:8291')
  })

  it('builds ssh and rdp payloads', () => {
    expect(buildSshCommand({ keyName: 'prod', user: 'ubuntu', host: '10.66.81.5' })).toBe(
      'ssh -i ~/.ssh/prod.pem ubuntu@10.66.81.5',
    )
    const rdp = buildRdpContents('vm.example.com')
    expect(rdp).toContain('full address:s:vm.example.com:3389')
    expect(rdp).toContain('username:s:Administrator')
  })

  it('switches user-data placeholder by OS', () => {
    expect(userDataPlaceholder('linux')).toContain('#!/bin/bash')
    expect(userDataPlaceholder('windows')).toContain('#ps1_sysnative')
  })

  it('filters instances by query and state', () => {
    const items: XEC2Instance[] = [
      {
        id: 10,
        client_id: 1,
        name: 'web',
        hostname: 'web',
        plan_name: 'ec2.small',
        os_type: 'linux',
        status: 'running',
        private_ip: '10.66.81.10',
        created_at: '',
        updated_at: '',
      },
      {
        id: 11,
        client_id: 1,
        name: 'db',
        hostname: 'db',
        plan_name: 'ec2.micro',
        os_type: 'linux',
        status: 'stopped',
        private_ip: '10.66.81.11',
        created_at: '',
        updated_at: '',
      },
    ]
    expect(filterInstances(items, 'web', 'all')).toHaveLength(1)
    expect(filterInstances(items, '', 'stopped')).toHaveLength(1)
    expect(filterInstances(items, 'i-0000000a', 'all')[0]?.name).toBe('web')
  })

  it('resolves connect host with vpn_domain preference and platform fallback', () => {
    const base: XEC2Instance = {
      id: 1,
      client_id: 1,
      name: 'teste',
      hostname: 'teste',
      plan_name: 'ec2.small',
      os_type: 'windows',
      status: 'running',
      created_at: '',
      updated_at: '',
    }
    expect(resolveConnectHost({ ...base, vpn_domain: 'teste.ec2.corp.ihuull.com' }).source).toBe(
      'vpn_domain',
    )
    expect(instanceConnectHost({ ...base, private_ip: '10.66.96.2' })).toBe('10.66.96.2')
    expect(resolveConnectHost({ ...base, public_domain: 'app.example.com' }).host).toBe(
      'app.example.com',
    )
    const fallback = resolveConnectHost(base)
    expect(fallback.host).toBe(XEC2_PUBLIC_IPV4)
    expect(fallback.source).toBe('platform_public')
    expect(fallback.warning).toMatch(/RDP/)
    expect(resolveConnectHost({ ...base, status: 'stopped' }).host).toBe('')
  })

  it('builds launch summary lines for sticky panel', () => {
    const lines = buildLaunchSummaryLines({
      imageLabel: 'Ubuntu 24.04',
      planLabel: 'ec2.micro (1 vCPU, 2048 MB)',
      keyLabel: 'dev',
      sgLabel: 'default',
      storageLabel: '1 volume(s) — 40 GiB root',
      tagsLabel: 'Name=web, env=dev',
    })
    expect(lines.length).toBeGreaterThanOrEqual(5)
    expect(lines[0]?.value).toBe('Ubuntu 24.04')
    expect(lines[2]?.value).toBe('default')
  })

  it('encodes user-data and clamps disk within plan', () => {
    expect(encodeLaunchUserData('#!/bin/bash\necho hi', false)).toBe(
      btoa(unescape(encodeURIComponent('#!/bin/bash\necho hi'))),
    )
    expect(encodeLaunchUserData('YWJj', true)).toBe('YWJj')
    const plan: XEC2Plan = {
      name: 'ec2.micro',
      vcpu: 1,
      memory_mb: 2048,
      disk_gb: 40,
      os_types: ['linux'],
    }
    expect(clampRootDiskGiB(100, plan)).toBe(40)
    expect(clampRootDiskGiB(20, plan, 20)).toBe(20)
  })

  it('builds launch tags and detects SG anywhere warning', () => {
    expect(buildLaunchTags('web', [{ key: 'env', value: 'prod' }])).toEqual({
      Name: 'web',
      env: 'prod',
    })
    expect(
      sgShowsAnywhereWarning({ ssh: true, http: false, https: false, sshSource: 'anywhere' }),
    ).toBe(true)
    expect(
      sgShowsAnywhereWarning({ ssh: true, http: false, https: false, sshSource: 'vpn' }),
    ).toBe(false)
  })

  it('derives status check tone and AZ/volume stubs', () => {
    expect(statusCheckLabel('running')).toBe('2/2 checks passed')
    expect(statusCheckTone('running')).toBe('ok')
    expect(statusCheckTextClass('ok')).toContain('emerald')
    expect(statusCheckTone('error')).toBe('fail')
    expect(instanceAvailabilityZone({} as XEC2Instance)).toBe('ihuull-1a')
    expect(formatVolumeId(1)).toBe('vol-00000001')
  })
})
