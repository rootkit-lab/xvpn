import type { XEC2Image, XEC2Instance, XEC2InstanceStatus, XEC2Plan } from '@/lib/api'

/** Canonical public IPv4 of the ihuull dedicated (shared .100 endpoint). */
export const XEC2_PUBLIC_IPV4 = '66.29.147.100'

export const WINDOWS_MIN_MEMORY_MB = 4096
export const WINDOWS_MIN_PLAN = 'ec2.small'

export type ConnectHostSource =
  | 'vpn_domain'
  | 'private_ip'
  | 'public_domain'
  | 'platform_public'
  | 'none'

export type ConnectHostInfo = {
  host: string
  source: ConnectHostSource
  /** Short operator-facing reason (shown under Host address). */
  reason: string
  /** Extra caution when falling back to the shared public IP (esp. Windows RDP). */
  warning?: string
}

export function formatInstanceId(id: number): string {
  return `i-${id.toString(16).padStart(8, '0')}`
}

export function planMemoryMb(plan: Pick<XEC2Plan, 'memory_mb' | 'ram_mb'> | undefined): number {
  if (!plan) return 0
  return plan.memory_mb || plan.ram_mb || 0
}

export function isWindowsOs(osType: string | undefined): boolean {
  return (osType || '').toLowerCase().includes('windows')
}

export function isRouterOSInstance(inst: Pick<XEC2Instance, 'os_type' | 'image_id'>): boolean {
  const hay = `${inst.os_type || ''} ${inst.image_id || ''}`.toLowerCase()
  return hay.includes('routeros') || hay.includes('ami-routeros')
}

export function routerOSWinboxTarget(inst: XEC2Instance): string {
  const host = (inst.vpn_domain || instancePrivateIp(inst) || '').trim()
  if (!host) return ''
  return host.includes(':') ? host : `${host}:8291`
}

export function planSupportsWindows(plan: XEC2Plan | undefined): boolean {
  return planMemoryMb(plan) >= WINDOWS_MIN_MEMORY_MB
}

export function pickWindowsSafePlan(plans: XEC2Plan[], current: string): string {
  const byName = new Map(plans.map((p) => [p.name, p]))
  const currentPlan = byName.get(current)
  if (planSupportsWindows(currentPlan)) return current
  const preferred = byName.get(WINDOWS_MIN_PLAN)
  if (preferred && planSupportsWindows(preferred)) return WINDOWS_MIN_PLAN
  const firstOk = plans.find((p) => planSupportsWindows(p))
  return firstOk?.name || current
}

export function instancePrivateIp(inst: XEC2Instance): string {
  return inst.private_ip || inst.ip_address || ''
}

export function instancePublicIp(inst: XEC2Instance): string {
  if (inst.public_domain) return XEC2_PUBLIC_IPV4
  return ''
}

export function instancePublicDns(inst: XEC2Instance): string {
  return inst.public_domain || ''
}

/**
 * Resolve SSH/RDP host for Connect.
 * Preference: vpn_domain → private_ip → public_domain → platform .100 (Running only).
 */
export function resolveConnectHost(inst: XEC2Instance): ConnectHostInfo {
  const vpn = (inst.vpn_domain || '').trim()
  if (vpn) {
    return {
      host: vpn,
      source: 'vpn_domain',
      reason: 'VPN domain (*.corp) — preferir com XVPN ligado',
    }
  }
  const priv = instancePrivateIp(inst)
  if (priv) {
    return {
      host: priv,
      source: 'private_ip',
      reason: 'Private IPv4 no pool overlay XEC2',
    }
  }
  const pubDom = (inst.public_domain || '').trim()
  if (pubDom) {
    return {
      host: pubDom,
      source: 'public_domain',
      reason: 'Public domain (XDNS → 66.29.147.100 via Nginx SNI)',
    }
  }
  if (inst.status === 'running') {
    const windows = isWindowsOs(inst.os_type)
    return {
      host: XEC2_PUBLIC_IPV4,
      source: 'platform_public',
      reason: 'Fallback: IP público partilhado da plataforma (sem EIP por VM)',
      warning: windows
        ? 'RDP Windows deve usar VPN/overlay — não abrir 3389 em 0.0.0.0/0. Anexe um domínio VPN ou use o private_ip após alocação.'
        : 'SSH preferencialmente via overlay/VPN; .100 é o endpoint partilhado (SNI/Nginx), não um shell directo na VM.',
    }
  }
  return { host: '', source: 'none', reason: 'Sem host — instância sem rede ou não Running' }
}

export function instanceConnectHost(inst: XEC2Instance): string {
  return resolveConnectHost(inst).host
}

export function sshUserForInstance(inst: XEC2Instance, images: XEC2Image[] = []): string {
  if (isWindowsOs(inst.os_type)) return 'Administrator'
  if (isRouterOSInstance(inst)) return 'admin'
  const img = images.find((i) => i.image_id === inst.image_id)
  if (img?.default_user) return img.default_user
  const name = (img?.name || inst.image_id || '').toLowerCase()
  if (name.includes('ubuntu')) return 'ubuntu'
  if (name.includes('debian')) return 'debian'
  if (name.includes('alpine')) return 'alpine'
  if (name.includes('fedora')) return 'fedora'
  if (name.includes('kali')) return 'kali'
  if (name.includes('parrot')) return 'user'
  if (name.includes('pop')) return 'ubuntu'
  if (name.includes('centos') || name.includes('rocky') || name.includes('alma')) return 'centos'
  return 'ubuntu'
}

export function osLabel(inst: XEC2Instance, images: XEC2Image[] = []): string {
  const img = images.find((i) => i.image_id === inst.image_id)
  if (img?.name) {
    return img.version ? `${img.name}` : img.name
  }
  if (isRouterOSInstance(inst)) return 'MikroTik RouterOS CHR'
  if (isWindowsOs(inst.os_type)) return 'Windows Server'
  return inst.os_type ? `Linux (${inst.os_type})` : '—'
}

export type StatusCheckTone = 'ok' | 'warn' | 'fail' | 'na'

export function statusCheckLabel(status: XEC2InstanceStatus): string {
  switch (status) {
    case 'running':
      return '2/2 checks passed'
    case 'pending':
    case 'stopping':
    case 'terminating':
      return 'Initializing'
    case 'stopped':
      return '—'
    case 'error':
      return '0/2 checks failed'
    case 'terminated':
      return '—'
    default:
      return '—'
  }
}

export function statusCheckTone(status: XEC2InstanceStatus): StatusCheckTone {
  switch (status) {
    case 'running':
      return 'ok'
    case 'pending':
    case 'stopping':
    case 'terminating':
      return 'warn'
    case 'error':
      return 'fail'
    case 'stopped':
    case 'terminated':
    default:
      return 'na'
  }
}

export function statusCheckTextClass(tone: StatusCheckTone): string {
  switch (tone) {
    case 'ok':
      return 'text-emerald-400'
    case 'warn':
      return 'text-amber-400'
    case 'fail':
      return 'text-red-400'
    default:
      return 'text-muted-foreground'
  }
}

/** Single-node dedicated — stable stub until multi-AZ lands in API. */
export function instanceAvailabilityZone(_inst: XEC2Instance): string {
  return 'ihuull-1a'
}

export function formatVolumeId(instanceId: number): string {
  return `vol-${instanceId.toString(16).padStart(8, '0')}`
}

export function statusDotClass(status: XEC2InstanceStatus): string {
  switch (status) {
    case 'running':
      return 'bg-emerald-500'
    case 'pending':
    case 'stopping':
    case 'terminating':
      return 'bg-amber-400'
    case 'error':
    case 'terminated':
      return 'bg-red-500'
    case 'stopped':
    default:
      return 'bg-zinc-400'
  }
}

export function canStart(status: XEC2InstanceStatus): boolean {
  return status === 'stopped' || status === 'pending' || status === 'error'
}

export function canStop(status: XEC2InstanceStatus): boolean {
  return status === 'running'
}

export function canReboot(status: XEC2InstanceStatus): boolean {
  return status === 'running'
}

export function canTerminate(status: XEC2InstanceStatus): boolean {
  return status !== 'terminated' && status !== 'terminating'
}

export function buildSshCommand(opts: {
  keyName?: string
  user: string
  host: string
}): string {
  const key = opts.keyName?.trim() || 'key'
  const host = opts.host || '<host>'
  return `ssh -i ~/.ssh/${key}.pem ${opts.user}@${host}`
}

export function buildRdpContents(host: string, username = 'Administrator'): string {
  const address = host.includes(':') ? host : `${host}:3389`
  return [
    'full address:s:' + address,
    'prompt for credentials:i:1',
    'administrative session:i:1',
    'username:s:' + username,
    '',
  ].join('\r\n')
}

export function downloadRdpFile(filename: string, host: string, username = 'Administrator'): void {
  const body = buildRdpContents(host, username)
  const blob = new Blob([body], { type: 'application/x-rdp' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename.endsWith('.rdp') ? filename : `${filename}.rdp`
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

export async function copyText(value: string, label?: string): Promise<void> {
  await navigator.clipboard.writeText(value)
  // toast is optional at call site; keep helper free of UI deps when unused
  void label
}

export function userDataPlaceholder(osType: string | undefined): string {
  return isWindowsOs(osType) ? '#ps1_sysnative\n# PowerShell user-data…' : '#!/bin/bash\n# cloud-init / bash…'
}

export function encodeLaunchUserData(raw: string, alreadyBase64: boolean): string | undefined {
  const trimmed = raw.trim()
  if (!trimmed) return undefined
  if (alreadyBase64) return trimmed
  return btoa(unescape(encodeURIComponent(trimmed)))
}

const QUICK_START_IDS = [
  'ami-ubuntu-2404',
  'ami-ubuntu-2404-desktop',
  'ami-kali-xfce',
  'ami-pop-os-desktop',
  'ami-parrot-desktop',
  'ami-win-2022',
] as const

export type AmiTab = 'recents' | 'quick'

export function quickStartImageIds(): readonly string[] {
  return QUICK_START_IDS
}

export function isFreeTierPlan(planName: string | undefined): boolean {
  return planName === 'ec2.micro' || planName === 'ec2.nano'
}

export function loadRecentAmiIds(): string[] {
  try {
    const raw = localStorage.getItem('xec2-launch-recent-amis')
    if (!raw) return []
    const parsed = JSON.parse(raw) as unknown
    if (!Array.isArray(parsed)) return []
    return parsed.filter((v): v is string => typeof v === 'string').slice(0, 6)
  } catch {
    return []
  }
}

export function rememberRecentAmi(imageId: string): void {
  const id = imageId.trim()
  if (!id) return
  const prev = loadRecentAmiIds().filter((x) => x !== id)
  prev.unshift(id)
  localStorage.setItem('xec2-launch-recent-amis', JSON.stringify(prev.slice(0, 6)))
}

export function sgShowsAnywhereWarning(rules: {
  ssh: boolean
  http: boolean
  https: boolean
  sshSource: 'anywhere' | 'vpn'
}): boolean {
  if (rules.http || rules.https) return true
  return rules.ssh && rules.sshSource === 'anywhere'
}

export function clampRootDiskGiB(input: number, plan: XEC2Plan | undefined, minDisk = 8): number {
  const max = plan?.disk_gb ?? 320
  const min = Math.max(minDisk, 8)
  return Math.min(max, Math.max(min, Math.floor(input)))
}

export function buildLaunchTags(
  name: string,
  extra: Array<{ key: string; value: string }>,
): Record<string, string> | undefined {
  const tags: Record<string, string> = {}
  const trimmedName = name.trim()
  if (trimmedName) tags.Name = trimmedName
  for (const row of extra) {
    const key = row.key.trim()
    const value = row.value.trim()
    if (!key || key === 'Name') continue
    tags[key] = value
  }
  if (Object.keys(tags).length === 0) return undefined
  return tags
}

export function downloadPrivateKeyFile(name: string, body: string, ext: string): void {
  const safe = name.trim().replace(/[^\w.-]+/g, '-') || 'key'
  const blob = new Blob([body], { type: 'application/octet-stream' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${safe}.${ext}`
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

export function filterInstances(
  items: XEC2Instance[],
  query: string,
  stateFilter: string,
): XEC2Instance[] {
  const q = query.trim().toLowerCase()
  return items.filter((inst) => {
    if (stateFilter && stateFilter !== 'all' && inst.status !== stateFilter) return false
    if (!q) return true
    const id = formatInstanceId(inst.id)
    const hay = [
      inst.name,
      id,
      inst.status,
      inst.plan_name,
      inst.os_type,
      inst.hostname,
      instancePrivateIp(inst),
      inst.public_domain,
      inst.vpn_domain,
      String(inst.client_id),
    ]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    return hay.includes(q)
  })
}

export type LaunchSummaryLine = {
  label: string
  value: string
  muted?: boolean
}

/** Live Summary sidebar lines for the launch wizard. */
export function buildLaunchSummaryLines(input: {
  imageLabel?: string
  planLabel?: string
  keyLabel?: string
  sgLabel?: string
  storageLabel?: string
  tagsLabel?: string
  userDataLabel?: string
}): LaunchSummaryLine[] {
  const lines: LaunchSummaryLine[] = [
    { label: 'Software Image (AMI)', value: input.imageLabel || 'Not selected' },
    { label: 'Virtual server type (instance type)', value: input.planLabel || 'Not selected' },
    { label: 'Firewall (security group)', value: input.sgLabel || 'Default (platform)' },
    { label: 'Storage (volumes)', value: input.storageLabel || 'From instance type' },
    {
      label: 'Key pair (login)',
      value: input.keyLabel || '(none)',
      muted: !input.keyLabel,
    },
  ]
  if (input.tagsLabel) {
    lines.push({ label: 'Tags', value: input.tagsLabel })
  }
  if (input.userDataLabel) {
    lines.push({ label: 'User data', value: input.userDataLabel, muted: true })
  }
  return lines
}
