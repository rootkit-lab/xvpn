// Cliente HTTP único para a API do control-plane XVPN — ver
// .cursor/rules/frontend-react.mdc (nunca `fetch` espalhado por
// componentes, sempre passar por aqui para tratamento de erro/auth
// consistente).
import type { Product, Role } from '@/lib/roles'
import { productKind, ssoLoginURL } from '@/lib/product-host'

const TOKEN_KEY = 'xvpn_token'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

/**
 * JWE curto para o primeiro frame de WebSocket (serial console).
 * Sempre pede ao servidor — não reutiliza localStorage (token expirado
 * dava "token inválido" em sessões SSO só-cookie no xportal público).
 */
export async function fetchWsToken(): Promise<string | null> {
  try {
    const res = await fetch('/api/auth/ws-token', { credentials: 'include' })
    if (res.status === 401) {
      clearToken()
      return null
    }
    if (!res.ok) return null
    const body = (await res.json()) as { token?: string }
    const token = body.token?.trim()
    if (token) {
      setToken(token)
      return token
    }
  } catch {
    // rede / VPN
  }
  return null
}

/** @deprecated use fetchWsToken */
export const ensureAccessToken = fetchWsToken

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY)
}

export class ApiError extends Error {
  status: number
  redirect?: string

  constructor(status: number, message: string, redirect?: string) {
    super(message)
    this.status = status
    this.redirect = redirect
  }
}

// parseErrorMessage extrai `{"error": "..."}` do corpo de uma resposta não-OK
// — compartilhado por request() e pelos dois helpers de marketplace abaixo
// (upload/download), que não podem passar por request() porque não usam
// downloadMarketplaceAsset baixa o blob autenticado (JWT) e dispara o
// save-as do browser — não passa por request() porque a resposta é
// binária, não JSON.
async function parseErrorPayload(res: Response): Promise<{ message: string; redirect?: string }> {
  let message = `Erro ${res.status}`
  let redirect: string | undefined
  try {
    const body = (await res.json()) as { error?: string; detail?: string; redirect?: string }
    if (body?.error) message = body.error
    if (body?.detail) message = `${message}: ${body.detail}`
    if (body?.redirect) redirect = body.redirect
  } catch {
    // corpo não é JSON (ex.: 502 do Nginx) — mantém mensagem genérica
  }
  return { message, redirect }
}

async function parseErrorMessage(res: Response): Promise<string> {
  return (await parseErrorPayload(res)).message
}

// handleUnauthorized centraliza o que request()/upload/download fazem
// quando o token expirou ou é inválido — mesmo efeito colateral (limpar
// token e mandar pro /login) nos três casos.
function handleUnauthorized(path: string) {
  clearToken()
  if (path.startsWith('/auth/login') || path === '/auth/me' || path === '/auth/logout') return
  if (productKind() === 'xauth') {
    if (window.location.pathname !== '/login' && window.location.pathname !== '/') {
      window.location.href = '/login'
    }
    return
  }
  window.location.href = ssoLoginURL()
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers)
  headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }

  const res = await fetch(`/api${path}`, { ...options, headers, credentials: 'include' })

  if (res.status === 401) {
    handleUnauthorized(path)
  }

  if (!res.ok) {
    const err = await parseErrorPayload(res)
    throw new ApiError(res.status, err.message, err.redirect)
  }

  if (res.status === 204) {
    return undefined as T
  }
  return (await res.json()) as T
}

async function requestText(path: string): Promise<string> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const res = await fetch(`/api${path}`, { headers, credentials: 'include' })
  if (res.status === 401) handleUnauthorized(path)
  if (!res.ok) {
    const err = await parseErrorPayload(res)
    throw new ApiError(res.status, err.message, err.redirect)
  }
  return res.text()
}

async function downloadBinary(path: string, filename: string): Promise<void> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const res = await fetch(`/api${path}`, { headers, credentials: 'include' })
  if (res.status === 401) handleUnauthorized(path)
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function uploadProjectPackage(
  slug: string,
  fields: { name: string; version: string; kind?: ForgePackageKind; description?: string; file: File },
): Promise<ForgePackage> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const fd = new FormData()
  fd.append('name', fields.name)
  fd.append('version', fields.version)
  if (fields.kind) fd.append('kind', fields.kind)
  if (fields.description) fd.append('description', fields.description)
  fd.append('file', fields.file)
  const path = projectAPI(slug, '/packages')
  const res = await fetch(`/api${path}`, { method: 'POST', headers, body: fd, credentials: 'include' })
  if (res.status === 401) handleUnauthorized(path)
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  return (await res.json()) as ForgePackage
}

async function downloadProjectPackage(slug: string, id: number, filename: string): Promise<void> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const path = projectAPI(slug, `/packages/${id}/download`)
  const res = await fetch(`/api${path}`, { headers, credentials: 'include' })
  if (res.status === 401) handleUnauthorized(path)
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

// downloadMarketplaceAsset também não passa por request(): a resposta é o
// binário do asset, não JSON, e um <a href> simples não anexaria o header
// Authorization (o token vive em localStorage, não em cookie) — o
// download autenticado (PLAN.md §6.8) precisa desse fetch manual. Simula o
// clique num link temporário apontando pro blob já baixado em memória.
async function downloadMarketplaceAsset(assetId: number, filename: string): Promise<void> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)

  const path = `/marketplace/assets/${assetId}/download`
  const res = await fetch(`/api${path}`, { headers, credentials: 'include' })

  if (res.status === 401) {
    handleUnauthorized(path)
  }
  if (!res.ok) {
    throw new ApiError(res.status, await parseErrorMessage(res))
  }

  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function uploadDriverFile(root: DriverRoot, path: string, file: File): Promise<{ ok: boolean; name: string }> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const fd = new FormData()
  fd.append('root', root)
  fd.append('path', path)
  fd.append('file', file)
  const res = await fetch('/api/driver/upload', { method: 'POST', headers, body: fd, credentials: 'include' })
  if (res.status === 401) handleUnauthorized('/driver/upload')
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  return (await res.json()) as { ok: boolean; name: string }
}

async function uploadSocialAttachment(file: File): Promise<SocialAttachment> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const fd = new FormData()
  fd.append('file', file)
  const res = await fetch('/api/social/attachments', { method: 'POST', headers, body: fd, credentials: 'include' })
  if (res.status === 401) handleUnauthorized('/social/attachments')
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  return (await res.json()) as SocialAttachment
}

async function fetchSocialAttachment(id: number): Promise<Blob> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const path = `/social/attachments/${id}`
  const res = await fetch(`/api${path}`, { headers, credentials: 'include' })
  if (res.status === 401) handleUnauthorized(path)
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  return res.blob()
}

export function driverFileURL(root: DriverRoot, path: string, inline = false): string {
  const sp = new URLSearchParams({ root, path })
  if (inline) sp.set('inline', '1')
  return `/api/driver/download?${sp}`
}

async function fetchDriverBlob(root: DriverRoot, path: string, inline = false): Promise<Blob> {
  const headers = new Headers()
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const url = driverFileURL(root, path, inline)
  const apiPath = url.replace(/^\/api/, '')
  const res = await fetch(url, { headers, credentials: 'include' })
  if (res.status === 401) handleUnauthorized(apiPath)
  if (!res.ok) throw new ApiError(res.status, await parseErrorMessage(res))
  return res.blob()
}

async function downloadDriverFile(root: DriverRoot, path: string, filename: string): Promise<void> {
  const blob = await fetchDriverBlob(root, path)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

export interface User {
  id: number
  username: string
  role: Role
  created_at: string
  // Escopo de produto (Fase 33). Lista vazia = admin irrestrito.
  products?: Product[]
  // Acesso a arquivos (Fase 13, PLAN.md §6.9): toggles de SFTP/Samba
  // + chave pública SSH do usuário. Omitidos em respostas antigas
  // (back-end pré-Fase 13) — trate como false/"" se ausente.
  sftp_enabled?: boolean
  samba_enabled?: boolean
  ssh_public_key?: string
  disk_quota_mb?: number
  xgit_enabled?: boolean
  xcodespaces_enabled?: boolean
}

export interface FileAccessResponse {
  sftp_enabled: boolean
  samba_enabled: boolean
  ssh_public_key: string
  disk_quota_mb: number
}

export interface DeviceSSHKey {
  device_id: number
  device_name: string
  fingerprint: string
  updated_at?: string
}

export interface ForgeSSHKey {
  id: number
  title: string
  fingerprint: string
  device_id?: number
  last_used_at?: string | null
  created_at: string
}

export interface Device {
  id: number
  user_id: number
  name: string
  public_key: string
  allowed_ip: string
  created_at: string
  last_handshake?: string
  receive_bytes: number
  transmit_bytes: number
  endpoint?: string
}

export interface InviteResponse {
  token: string
  expires_at: string
}

export interface ResetPasswordResponse {
  // Só preenchido quando nenhuma senha foi informada no pedido — o
  // servidor gera uma e devolve nesta única resposta (ver
  // PLAN.md/AGENTS.md: nunca recuperável depois).
  password?: string
}

export interface ProvisionWaitlistResponse {
  user: User
  password: string
  invite: InviteResponse
}

export interface StatusResponse {
  api_version: number
  uptime_seconds: number
  connected_peers: number
  total_peers: number
  receive_bytes_total: number
  transmit_bytes_total: number
  maintenance?: boolean
  maintenance_message?: string
}

export interface MaintenanceFlag {
  active: boolean
  message?: string
  started_at?: string
}

export interface AuditLog {
  id: number
  actor: string
  action: string
  detail: string
  created_at: string
}

export interface WaitlistEntry {
  id: number
  name: string
  email: string
  message: string
  status: 'pending' | 'approved' | 'rejected'
  created_at: string
  reviewed_at?: string
}

export type ClientStatus = 'prospect' | 'active' | 'suspended' | 'churned'
export type EntitlementProduct =
  | 'xvpn'
  | 'xgit'
  | 'xcontainers'
  | 'xmongodb'
  | 'xredis'
  | 'xmq'
  | 'xlb'
  | 'xec2'
  | 'xpostgres'
  | 'service_accounts'

export interface PlanEntitlement {
  product: EntitlementProduct
  limit: number
}

export interface Plan {
  id: number
  slug: string
  name: string
  entitlements: PlanEntitlement[]
  active: boolean
  created_at: string
  updated_at: string
}

export interface ClientSubscription {
  id: number
  plan_id: number
  status: string
  started_at: string
  ends_at?: string
  plan?: Plan
}

export interface ClientMember {
  id: number
  user_id: number
  username?: string
  role: 'owner' | 'billing' | 'member'
  created_at: string
}

export interface ClientAccount {
  id: number
  slug: string
  display_name: string
  status: ClientStatus
  network_id?: number
  created_at: string
  updated_at: string
  subscription?: ClientSubscription
  members?: ClientMember[]
  member_role?: string
}

export interface InvoiceLine {
  product: string
  metric: string
  quantity: number
  unit_cents: number
  amount_cents: number
  description?: string
  usage_ids?: string[]
}

export interface UsageAggregate {
  product: string
  metric: string
  quantity: number
}

export interface UsageRecord {
  id: string
  client_id: number
  product: string
  metric: string
  quantity: number
  window_start: string
  window_end: string
  resource_id?: string
  created_at: string
}

export interface Invoice {
  id: number
  public_id: string
  client_id: number
  subscription_id?: number
  number: string
  amount_cents: number
  currency: string
  status: 'draft' | 'issued' | 'paid' | 'void' | 'overdue'
  external_ref: string
  period_start: string
  period_end: string
  issued_at?: string
  due_at?: string
  paid_at?: string
  notes?: string
  lines: InvoiceLine[]
  created_at: string
}

export interface PortalUsage {
  product: string
  used: number
  limit: number
  entitled: boolean
  href?: string
}

export interface PortalDashboard {
  client: ClientAccount
  plan?: Plan
  entitlements: PlanEntitlement[]
  usage: PortalUsage[]
}

export interface ConfigResponse {
  wireguard_interface: string
  wireguard_address: string
  wireguard_allowed_subnet: string
  wireguard_listen_port: number
  wireguard_endpoint: string
  server_public_key: string
  invite_token_ttl_minutes: number
  jwt_token_ttl_minutes: number
}

export type CodespaceLLMProvider = 'glm' | 'openai' | 'anthropic' | 'compatible'

export interface CodespaceLLMModelOption {
  id: string
  label: string
}

export interface CodespaceLLMSettings {
  provider: CodespaceLLMProvider
  base_url: string
  model: string
  has_key: boolean
  catalog?: Record<string, CodespaceLLMModelOption[]>
}

export type LLMProtocol = 'openai_compat' | 'anthropic' | 'google' | string

export interface LLMModelAdmin {
  id: number
  provider_id: number
  external_id: string
  label: string
  enabled: boolean
  is_default: boolean
  sort: number
}

export interface LLMProviderAdmin {
  id: number
  slug: string
  display_name: string
  protocol: LLMProtocol
  base_url: string
  has_key: boolean
  enabled: boolean
  sort: number
  models?: LLMModelAdmin[]
}

export type BackupKind = 'sftp' | 'b2' | 's3' | 'webdav' | 'drive' | 'xdriver' | 'shared' | 'host'

export interface BackupSettings {
  retention_days: number
  include_mongo: boolean
  include_marketplace: boolean
  include_git: boolean
  include_social: boolean
  include_host: boolean
  auto_vpn_enabled: boolean
  trigger_username: string
  vpn_debounce_min: number
  cron_enabled: boolean
  cron_hour_utc: number
  copy_shared_mongo: boolean
}

export interface BackupStatus {
  trigger_username: string
  trigger_online: boolean
  last_handshake?: string
  auto_vpn_enabled: boolean
  last_auto_at?: string
  next_auto_allowed_at?: string
  cron_enabled: boolean
  cron_hour_utc: number
  drive_oauth_ok: boolean
  shared_path: string
}

export interface BackupDestination {
  id: number
  name: string
  kind: BackupKind
  endpoint: string
  path: string
  enabled: boolean
  has_secret: boolean
  offsite: boolean
  created_at: string
  updated_at: string
}

export interface BackupJob {
  id: number
  destination_id: number
  destination: string
  dry_run: boolean
  restore?: boolean
  trigger?: string
  status: 'pending' | 'running' | 'ok' | 'error'
  snapshot_id?: string
  bytes: number
  error?: string
  started_at?: string
  finished_at?: string
  created_at: string
}

export interface BackupSecret {
  password?: string
  sftp_user?: string
  sftp_host?: string
  sftp_path?: string
  sftp_key?: string
  b2_account_id?: string
  b2_key?: string
  s3_endpoint?: string
  s3_access?: string
  s3_secret?: string
  s3_bucket?: string
  s3_region?: string
  webdav_url?: string
  webdav_user?: string
  webdav_pass?: string
  rclone_conf?: string
}

export interface DNSRecord {
  id: number
  hostname: string
  ipv4: string
  system: boolean
  enabled: boolean
  comment: string
}

export interface DNSResponse {
  listen: string
  listening: boolean
  query_ok: boolean
  query_detail?: string
  forwarders: string[]
  cache_size: number
  catch_all: boolean
  last_applied_at?: string
  last_apply_error?: string
  records: DNSRecord[]
}

export interface CloudflareAccount {
  id: number
  name: string
  email: string
  token_hint: string
}

export interface PublicZone {
  id: number
  account_id: number
  name: string
  status: string
  name_servers: string[]
  intranet: boolean
}

export interface PublicRecord {
  id: number
  type: string
  name: string
  content: string
  ttl: number
  proxied: boolean
  intranet_ipv4?: string
  comment?: string
}

// Espelha store.Platform/store.AppVisibility (server/internal/store/models.go)
// — Fase 11, ver PLAN.md §6.8.
export type MarketplacePlatform = 'linux' | 'windows' | 'android'
export type MarketplaceVisibility = 'global' | 'restricted'
export type MarketplaceNetwork = 'public' | 'vpn'
export type MarketplaceKind = 'desktop' | 'web' | 'service' | 'library' | 'infra' | 'docs' | 'container'
export type MarketplaceChannel = 'stable' | 'beta'

export interface MarketplaceAsset {
  id: number
  version_id: number
  platform: MarketplacePlatform
  arch: string
  filename: string
  sha256: string
  size_bytes: number
  download_count: number
  created_at: string
}

export interface MarketplaceVersion {
  id: number
  app_id: number
  version: string
  channel: string
  changelog: string
  created_at: string
  assets: MarketplaceAsset[]
}

export interface MarketplaceApp {
  id: number
  slug: string
  name: string
  description: string
  icon_url?: string
  visibility: MarketplaceVisibility
  network: MarketplaceNetwork
  kind: MarketplaceKind
  source?: string
  source_path?: string
  created_at: string
  versions: MarketplaceVersion[]
  // access_user_ids só vem preenchido quando quem pediu administra o
  // marketplace (ver handleListMarketplaceApps no servidor) — nunca
  // presente na resposta pra member/viewer, mesmo em apps que eles
  // enxergam.
  access_user_ids?: number[]
}

// Espelha marketplaceAssetStat/marketplaceStatsResponse
// (server/internal/api/marketplace_handler.go) — Fase 12, estatísticas
// agregadas do catálogo pro dashboard admin (ver ROADMAP.md).
export interface MarketplaceAssetStat {
  asset_id: number
  app_id: number
  app_name: string
  version: string
  platform: MarketplacePlatform
  arch: string
  filename: string
  download_count: number
}

export interface MarketplaceStats {
  total_apps: number
  total_versions: number
  total_assets: number
  total_downloads: number
  total_storage_bytes: number
  top_assets: MarketplaceAssetStat[]
}

export interface PageParams {
  page?: number
  per_page?: number
  q?: string
  role?: string
  status?: string
  sftp?: string
  samba?: string
  disabled?: string
}

/** Service Account (API v1 admin) — secret never in list responses. */
export interface ServiceAccount {
  id: string
  name: string
  client_id?: number
  forge_username?: string
  forge_user_id?: number
  disabled: boolean
  created_at: string
}

export interface ServiceAccountAPIKey {
  id: string
  prefix: string
  scopes: string[]
  disabled: boolean
  expires_at?: string
  last_used_at?: string
  created_at: string
}

/** Secret returned once on create/rotate — never persist or re-fetch. */
export interface ServiceAccountAPIKeySecret {
  id: string
  prefix: string
  scopes: string[]
  secret: string
  expires_at?: string
  revoked_key_id?: string
}

export type PresenceStatus = 'online' | 'away' | 'dnd' | 'invisible' | 'offline'

export interface SocialProfile {
  user_id: number
  username: string
  display_name: string
  bio: string
  avatar_url: string
  banner_url: string
  theme: string
  following: boolean
  followers: number
  following_count: number
  presence?: PresenceStatus
}

export interface SocialPostOriginal {
  id: number
  username: string
  display_name: string
  avatar_url: string
  body: string
  created_at: string
}

export interface SocialPost {
  id: number
  author_id: number
  username: string
  display_name: string
  avatar_url: string
  body: string
  kind: 'text' | 'repost' | string
  presence?: PresenceStatus
  starred: boolean
  stars: number
  comments: number
  reposts: number
  reposted: boolean
  original?: SocialPostOriginal
  project_slug?: string
  project_name?: string
  social_group_id?: number
  created_at: string
}

export interface SocialPostComment {
  id: number
  post_id: number
  author_id: number
  username: string
  display_name: string
  avatar_url: string
  body: string
  created_at: string
}

export interface SocialStoryItem {
  id: number
  author_id: number
  username: string
  kind: 'text' | 'image' | string
  body: string
  attachment_id?: number
  mime?: string
  viewed: boolean
  expires_at: string
  created_at: string
}

export interface SocialStoryAuthor {
  author_id: number
  username: string
  avatar_url?: string
  unseen: boolean
  items: SocialStoryItem[]
}

export interface SocialAttachment {
  id: number
  filename: string
  mime: string
  size_bytes: number
  kind: string
}

export type DriverRoot = 'home' | 'shared' | `project:${string}`

export type ProjectRole = 'guest' | 'reporter' | 'developer' | 'maintainer' | 'owner'

export interface ProjectMember {
  user_id: number
  username: string
  role: ProjectRole
}

export type OverlayNetworkKind = 'infra' | 'users' | 'custom'

export interface OverlayNetwork {
  id: number
  slug: string
  name: string
  kind: OverlayNetworkKind | string
  cidr: string
  system: boolean
  exit: boolean
}

export interface NetworkMember {
  id: number
  network_id: number
  subject_kind: 'user' | 'device' | 'mesh_server' | string
  subject_id: number
  role: string
}

export interface NetworkRule {
  id: number
  slug: string
  src_network_id: number
  dst_network_id: number
  action: string
  proto: string
  ports: string
  system: boolean
}

export type MeshServerRole = 'control' | 'mesh' | 'runner' | 'external'

export interface MeshServer {
  id: number
  bitlaunch_id: string
  name: string
  hostname: string
  role: MeshServerRole | string
  ipv4: string
  wg_ip: string
  region: string
  size: string
  status: string
  labels: string[]
  group_id?: number
  device_id?: number
  access_user_ids?: number[]
  account_id?: number
  notes?: string
  protected?: boolean
  has_runner_token?: boolean
  has_agent_token?: boolean
  provider?: 'local' | 'manual' | 'bitlaunch' | string
  created_at: string
  enroll_token?: string
  bootstrap?: string
}

export type ServiceKind = 'mongo' | 'redis' | 'rabbitmq' | 'lb' | 'postgres'

export interface XEC2Plan {
  name: string
  vcpu: number
  /** Backend JSON field (preferred). */
  memory_mb: number
  /** Alias used in some UI sketches — prefer memory_mb. */
  ram_mb?: number
  disk_gb: number
  os_types: string[]
  allowed_os?: string[]
  price_cents_hour?: number
}

export interface XEC2Image {
  id: number
  image_id: string
  name: string
  os_type: string
  version?: string
  min_disk_gb?: number
  min_ram_mb?: number
  path?: string
  is_public?: boolean
  distro?: string
  min_plan?: string
  default_user?: string
}

export type XEC2InstanceStatus =
  | 'pending'
  | 'running'
  | 'stopping'
  | 'stopped'
  | 'terminating'
  | 'terminated'
  | 'error'

export interface XEC2Instance {
  id: number
  client_id: number
  name: string
  hostname: string
  plan_name: string
  vcpu?: number
  memory_mb?: number
  disk_gb?: number
  os_type: string
  image_id?: string
  status: XEC2InstanceStatus
  status_message?: string
  private_ip?: string
  /** Display alias for private_ip when present. */
  ip_address?: string
  mac_address?: string
  vpn_domain?: string
  public_domain?: string
  ssh_key_id?: number
  security_group_id?: number
  tags?: Record<string, string>
  user_data?: string
  created_at: string
  updated_at: string
  terminated_at?: string
}


export type XVDIWorkspaceStatus = XEC2InstanceStatus

export interface XVDIWorkspace {
  id: number
  client_id: number
  owner_user_id: number
  name: string
  instance_id: number
  image_id: string
  plan_name: string
  status?: XVDIWorkspaceStatus
  status_message?: string
  private_ip?: string
  vpn_domain?: string
  os_type?: string
  created_at: string
  updated_at: string
  terminated_at?: string | null
}

export interface XVDIConnectInfo {
  workspace_id: number
  instance_id: number
  name: string
  status: string
  method: 'vnc' | 'rdp' | string
  available: boolean
  vnc_ws_path?: string
  rdp_host?: string
  rdp_port?: number
  note: string
}

export interface XEC2SecurityRule {
  id: number
  security_group_id?: number
  direction: string
  protocol: string
  port_range_min?: number
  port_range_max?: number
  port_range?: string
  cidr: string
  action?: string
  description?: string
  created_at?: string
}

export interface XEC2SecurityGroup {
  id: number
  client_id: number
  name: string
  description?: string
  rules?: XEC2SecurityRule[]
  created_at?: string
}

export interface XEC2KeyPair {
  id: number
  client_id: number
  name: string
  fingerprint: string
  public_key: string
  created_at: string
}

export interface XEC2PlansResponse {
  items: XEC2Plan[]
  host?: string
  max_vcpu?: number
  max_memory_mb?: number
  max_disk_gb?: number
}

export interface XEC2Metadata {
  instance_id: string
  hostname: string
  plan: string
  vcpu: number
  memory_mb: number
  disk_gb: number
  os_type: string
  private_ip?: string
  public_domain?: string
  vpn_domain?: string
  status: string
  created_at: string
}

function parseXEC2PortRange(portRange: string): { port_range_min: number; port_range_max: number } {
  const trimmed = portRange.trim()
  const [lo, hi] = trimmed.split('-').map((p) => parseInt(p.trim(), 10))
  const min = Number.isFinite(lo) ? lo : 0
  const max = Number.isFinite(hi) ? hi : min
  return { port_range_min: min, port_range_max: max }
}
export type ServiceBind = 'wg0' | 'loopback'
export type ServiceHost = 'local' | 'mesh'
export type ServiceStatus = 'pending' | 'ready' | 'error' | 'stopped'

export interface ManagedService {
  id: number
  slug: string
  kind: ServiceKind
  project_slug?: string
  host: ServiceHost
  mesh_server_id?: number
  mesh_hostname?: string
  bind: ServiceBind
  listen: string
  port: number
  hostname?: string
  endpoint: string
  status: ServiceStatus
  error?: string
  created_at: string
  password?: string
}

export type MongoDBRole = 'read' | 'readWrite' | 'dbAdmin'

export interface ServiceMongoRoleGrant {
  role: MongoDBRole
  db: string
}

export interface ServiceMongoDatabase {
  name: string
  created_at?: string
}

export interface ServiceMongoUser {
  username: string
  roles: ServiceMongoRoleGrant[]
  uri_hint?: string
  password?: string
  created_at?: string
}

export interface ServiceMongoMetrics {
  connections: { current: number; available: number }
  mem_mb: { resident: number; virtual: number }
  storage_engine: string
  data_size: number
  index_size: number
  cached?: boolean
  fetched_at: string
}

export interface ServiceMongoCollection {
  name: string
  count: number
}

export interface ServiceMongoFindResult {
  items: unknown[]
  skip: number
  limit: number
  returned: number
}

export type XContainerStatus = 'stopped' | 'starting' | 'running' | 'error'

export interface XContainerSettings {
  max_per_user: number
  max_per_user_super: number
  max_total: number
  images: string[]
  extra_ports: number[]
  has_service_token: boolean
}

export interface XContainerExtraPort {
  container_port: number
  host_port: number
  fqdn: string
  url: string
}

export interface XContainer {
  id: number
  name: string
  image: string
  status: XContainerStatus | string
  host_port: number
  extra_ports?: XContainerExtraPort[]
  ttyd_port?: number
  network: 'public' | 'vpn' | string
  cpu_limit: string
  mem_limit: string
  url: string
  fqdn: string
  console_url?: string
  deploy_mode?: string
  deploy_org?: string
  deploy_slug?: string
  deploy_ref?: string
  env?: Record<string, string>
  env_keys?: string[]
  owner?: string
  error?: string
  created_at: string
  updated_at: string
}

export type CiJobStatus =
  | 'awaiting_approval'
  | 'pending'
  | 'running'
  | 'success'
  | 'failed'
  | 'canceled'
  | 'skipped'

export interface CiJobStep {
  id?: string
  name: string
  status: CiJobStatus | string
  needs?: string[]
}

export interface CiLogStep {
  name: string
  status: CiJobStatus | string
  job_name?: string
  duration_ms?: number
  log_start: number
  log_end: number
}

export interface CiFailFast {
  step_name: string
  job_name?: string
  log_start: number
  log_end: number
  excerpt: string
}

export interface CiLogChunk {
  content: string
  offset: number
  next: number
  complete: boolean
  size?: number
}

export interface CiAnnotation {
  level: 'error' | 'warning' | 'notice' | string
  message: string
  title?: string
  path?: string
  start_line?: number
  end_line?: number
  start_column?: number
  end_column?: number
  job_name?: string
  step_name?: string
}

export interface CiGraph {
  jobs: CiJobStep[]
  concurrency?: { group?: string; cancel_in_progress?: boolean }
}

export interface CiWorkflow {
  name: string
  path: string
}

export interface CiJobsFilter {
  workflow?: string
  mr?: number
  status?: string
  branch?: string
  event?: string
  page?: number
  per_page?: number
  exclude_in_progress?: boolean
}

export type CiJobsPage = PageEnvelope<CiJob> & { workflows: CiWorkflow[] }

export interface WorkflowTemplateCategory {
  id: string
  label: string
}

export interface WorkflowTemplate {
  id: string
  name: string
  description: string
  category: string
  languages: string[]
  icon: string
}

export interface CiJob {
  number: number
  workflow: string
  workflow_path?: string
  title: string
  event: string
  trigger: string
  ref: string
  branch: string
  sha: string
  actor?: string
  merge_request_number?: number
  status: CiJobStatus
  runner?: string
  has_log: boolean
  has_artifact: boolean
  error?: string
  jobs: CiJobStep[]
  steps?: CiLogStep[]
  fail_fast?: CiFailFast
  graph?: CiGraph
  annotations?: CiAnnotation[]
  duration_ms?: number
  can_approve?: boolean
  can_rerun?: boolean
  can_cancel?: boolean
  started_at?: string
  finished_at?: string
  created_at: string
}

export interface CiRunner {
  hostname: string
  name: string
  status: string
  labels?: string[]
  wg_ip?: string
}

export interface BitLaunchAccount {
  id: number
  name: string
  email: string
  token_hint: string
  balance_usd?: number
  used?: number
  limit?: number
  cost_per_hr?: number
  billing_alert_days?: number
}

export interface BitLaunchTopUp {
  id: string
  address: string
  crypto_symbol: string
  amount_usd: number
  amount_crypto: string
  status: string
  status_url: string
}

export interface MonitorCheck {
  slug: string
  name: string
  status: 'ok' | 'warn' | 'critical' | 'skipped' | string
  summary: string
  detail?: string
  checked_at: string
}

export interface MonitorNode {
  hostname: string
  mesh_server_id: number
  load1: number
  disk_used_pct: number
  disk_avail_gb: number
  cpu_pct?: number
  mem_used_bytes?: number
  mem_total_bytes?: number
  uptime_seconds?: number
  net_rx_bytes?: number
  net_tx_bytes?: number
  reported_at?: string
  stale?: boolean
  wg_ip?: string
  role?: string
}

export interface MonitorDashboard {
  checks: MonitorCheck[]
  nodes: MonitorNode[]
  updated_at?: string
  critical_count?: number
  stale_after_secs?: number
}

export interface ServerGroup {
  id: number
  name: string
  description: string
  created_at: string
}

function projectAPI(repo: string, rest = '') {
  const parts = repo.split('/').filter(Boolean)
  if (parts.length !== 2) {
    throw new Error('repo deve ser org/slug')
  }
  return `/projects/${encodeURIComponent(parts[0])}/${encodeURIComponent(parts[1])}${rest}`
}

export interface Project {
  org: string
  slug: string
  full_name: string
  name: string
  description: string
  app_id?: number
  social_group_id: number
  files_enabled: boolean
  visibility: MarketplaceVisibility
  network: MarketplaceNetwork
  runners: string[]
  member_count: number
  members?: ProjectMember[]
  created_at: string
  updated_at: string
  language?: string
  last_commit_at?: string
  starred?: boolean
  star_count?: number
  pinned?: boolean
  fork_count?: number
  parent?: string
  is_fork?: boolean
  open_issues?: number
  open_pull_requests?: number
  spark?: number[]
  team?: string
  default_branch?: string
  archived_at?: string
  actions_fork_prs?: boolean
  act_platforms?: string[]
  html_url?: string
  api_url?: string
  clone_url?: string
  git_remote?: string
}

export interface ForgeOrgTeam {
  slug: string
  name: string
  parent?: string
  repos: Project[]
  templates?: { id: string; name: string; description: string; category: string; languages: string[]; icon: string }[]
}

export interface ForgeOrg {
  slug: string
  name: string
  description: string
  teams: ForgeOrgTeam[]
  root: Project[]
}

export interface XgitAchievement {
  id: string
  title: string
  description: string
  target: number
  progress: number
  unlocked: boolean
  unlocked_at?: string
}

export interface XgitAchievements {
  version: number
  items: XgitAchievement[]
  unlocked_count: number
}

export interface XgitOverview {
  profile: SocialProfile
  repo_count: number
  star_count: number
  popular: Project[]
  contributions: { total: number; days: { date: string; count: number }[] }
  activity: XgitActivityItem[]
  activity_month: string
  activity_has_more: boolean
  activity_prev_month?: string
  achievements?: XgitAchievements
}

export interface XgitActivityPage {
  month: string
  items: XgitActivityItem[]
  has_more: boolean
  prev_month?: string
}

export type ForgePackageKind = 'generic' | 'npm' | 'pypi' | 'maven' | 'nuget' | 'rubygems' | 'container'

export interface ForgePackageVersion {
  id: number
  version: string
  filename: string
  sha256: string
  size: number
  description?: string
  published_by?: string
  download_count: number
  created_at: string
}

export interface ForgePackage {
  id: number
  project_slug: string
  kind: ForgePackageKind
  name: string
  latest?: string
  versions: ForgePackageVersion[]
  registry_url?: string
  can_publish: boolean
}

export interface XgitActivityItem {
  kind: 'commits' | 'repos_created' | 'repo_created' | 'merge_request' | 'issue_opened' | 'issue_closed' | string
  month?: string
  count?: number
  repo_count?: number
  repos?: string[]
  slug?: string
  number?: number
  title?: string
  description?: string
  status?: string
  comments?: number
  thread_id?: number
  language?: string
  created_at: string
}

export interface ProtectedBranch {
  pattern: string
  min_push_role: ProjectRole
  required_approvals?: number
  required_status_checks?: string[]
}

export interface ProjectCodespaceEnv {
  name: string
  secret: boolean
  value?: string
  has_value: boolean
}

export type WebhookEvent = 'push' | 'pull_request' | 'release'

export interface ProjectEnvironment {
  id: number
  name: string
  required_reviewers: string[]
  created_at: string
  updated_at: string
}

export interface ProjectWebhook {
  id: number
  url: string
  events: WebhookEvent[]
  active: boolean
  has_secret: boolean
  created_at: string
  updated_at: string
}

export interface ProjectDeployKey {
  id: number
  title: string
  fingerprint: string
  read_only: boolean
  last_used_at?: string
  created_at: string
}

export interface WebhookDelivery {
  id: number
  delivery_id: string
  event: string
  status_code: number
  success: boolean
  request_snippet?: string
  response_snippet?: string
  error?: string
  created_at: string
}

export interface ProjectGit {
  clone_url: string
  exists: boolean
  default_branch?: string
  protected_branches: ProtectedBranch[]
}

export interface GitLangStat {
  name: string
  bytes: number
  pct: number
}

export interface GitTreeEntry {
  name: string
  path: string
  type: 'blob' | 'tree' | string
  mode: string
  size: number
  sha: string
  last_commit?: GitCommit
}

export interface GitCommit {
  sha: string
  subject: string
  author: string
  date: string
}

export interface GitCommitView {
  sha: string
  subject: string
  message: string
  author: string
  date: string
  parents: string[]
  files: string[]
  diff: string
}

export interface BranchRecent {
  name: string
  date: string
}

export interface CompareResult {
  base: string
  head: string
  base_sha: string
  head_sha: string
  ahead: number
  behind: number
  mergeable: 'clean' | 'conflict' | 'unknown' | string
  commits: GitCommit[]
  diff: string
}

export type MergeRequestStatus = 'open' | 'merged' | 'closed'

export interface MergeRequest {
  number: number
  title: string
  description: string
  source_branch: string
  target_branch: string
  author_id: number
  author: string
  status: MergeRequestStatus
  labels: string[]
  assignees: string[]
  reviewers: string[]
  milestone_number?: number
  milestone_title?: string
  projects?: { number: number; title: string }[]
  participants?: string[]
  thread_id: number
  social_post_id?: number
  merged_at?: string
  merged_by?: string
  created_at: string
  updated_at: string
  can_merge?: boolean
  can_edit?: boolean
  can_close?: boolean
  checks_block?: string
  mergeable?: 'clean' | 'conflict' | 'unknown' | string
  checks_status?: 'success' | 'failed' | 'pending' | 'none' | string
  draft?: boolean
  subscribed?: boolean
  linked_issues?: { number: number; title: string; status: IssueStatus | string }[]
}

export interface MRDiffFile {
  path: string
  old_path?: string
  status: string
  additions: number
  deletions: number
  patch: string
}

export interface MRDiffResult {
  diff: string
  files: MRDiffFile[]
  additions: number
  deletions: number
}

export type IssueStatus = 'open' | 'closed'

export interface IssueAgentRun {
  id: string
  issue_number: number
  bot_username: string
  status: string
  codespace_public_id?: string
  ci_job_id?: number
  ci_job_number?: number
  error?: string
  agent_label?: string
  pr_number?: number
  model?: string
  trigger_actor?: string
  created_at: string
  updated_at: string
  started_at?: string
  finished_at?: string
}

export interface IssueLinkedMR {
  number: number
  title: string
  status: string
  source_branch: string
  target_branch: string
  draft?: boolean
}

export interface IssueSubIssue {
  number: number
  title: string
  status: IssueStatus | string
}

export interface IssueLabel {
  name: string
  color: string
  description?: string
}

export interface Issue {
  number: number
  title: string
  body: string
  status: IssueStatus
  labels: string[]
  labels_detail?: IssueLabel[]
  assignees: string[]
  milestone?: number
  milestone_title?: string
  parent_id?: number
  parent_title?: string
  sub_issues?: IssueSubIssue[]
  linked_merge_requests?: IssueLinkedMR[]
  agent_runs?: IssueAgentRun[]
  author_id: number
  author: string
  thread_id: number
  closed_at?: string
  closed_by?: string
  created_at: string
  updated_at: string
  can_close?: boolean
  can_reopen?: boolean
  can_update?: boolean
}

export interface IssueComment {
  id: number
  body: string
  author_id: number
  author: string
  agent_label?: string
  created_at: string
}

export interface IssueList {
  items: Issue[]
  open_count: number
  closed_count: number
}

export type DiscussionStatus = 'open' | 'closed'

export interface DiscussionCategory {
  slug: string
  label: string
  emoji: string
}

export interface DiscussionPollOption {
  id: number
  position: number
  label: string
  vote_count: number
  vote_percent?: number
}

export interface Discussion {
  number: number
  title: string
  body: string
  category: string
  status: DiscussionStatus
  author_id: number
  author: string
  thread_id: number
  related_issue_number?: number
  related_issue_title?: string
  answer_message_id?: number
  answered?: boolean
  pinned: boolean
  locked: boolean
  vote_count: number
  user_voted?: boolean
  comment_count?: number
  poll_options?: DiscussionPollOption[]
  user_poll_option_id?: number
  closed_at?: string
  closed_by?: string
  created_at: string
  updated_at: string
  can_update?: boolean
  can_close?: boolean
  can_reopen?: boolean
  can_pin?: boolean
  can_lock?: boolean
  can_mark_answer?: boolean
}

export interface DiscussionComment {
  id: number
  body: string
  author_id: number
  author: string
  agent_label?: string
  vote_count: number
  user_voted?: boolean
  is_answer?: boolean
  created_at: string
}

export interface DiscussionList {
  items: Discussion[]
  open_count: number
  closed_count: number
}

export interface Milestone {
  number: number
  title: string
  description: string
  status: 'open' | 'closed'
  due_on?: string
  open_issues: number
  closed_issues: number
  author: string
  closed_at?: string
  created_at: string
  updated_at: string
  can_update?: boolean
}

export interface ProjectRelease {
  id: number
  tag_name: string
  name: string
  body: string
  draft: boolean
  prerelease: boolean
  target: string
  sha: string
  author_id: number
  author: string
  published_at?: string
  created_at: string
  updated_at: string
  can_write?: boolean
}

export interface ProjectTag {
  name: string
  sha?: string
  has_release: boolean
}

export type WorkProjectLayout = 'table' | 'board' | 'list'
export type WorkProjectTemplate = 'kanban' | 'board' | 'table' | 'bug' | 'roadmap' | 'list'

export interface WorkProjectView {
  id: string
  name: string
  layout: WorkProjectLayout | string
  filter?: string
}

export interface WorkProjectWorkflow {
  id: string
  enabled: boolean
  column?: string
  filter?: string
  kinds?: string[]
}

export interface WorkItemLabel {
  name: string
  color: string
}

export interface WorkItem {
  id: number
  title: string
  column: string
  position: number
  issue?: number
  mr?: number
  issue_status?: string
  mr_status?: string
  labels?: WorkItemLabel[]
  assignees?: string[]
  milestone?: number
  author: string
  created_at: string
}

export interface Codespace {
  id: string
  org: string
  slug: string
  full_name: string
  branch: string
  author: string
  kind: 'quick' | 'remote' | string
  status: 'stopped' | 'starting' | 'running' | 'error' | string
  created_at: string
  updated_at: string
  can_write?: boolean
  open_url: string
  runtime_url?: string
  demo_name?: string
  demo_host?: string
  demo_url?: string
}

export interface AgentSwarmMemberInput {
  org: string
  slug: string
  branch?: string
  role?: string
  initial_prompt?: string
  issue_number?: number
  provider?: string
  model?: string
}

export interface AgentSwarmMember extends AgentSwarmMemberInput {
  id?: number
  sort?: number
}

export interface AgentSwarmRun {
  member_id: number
  codespace_public_id?: string
  status: string
  error?: string
  started_at?: string
  stopped_at?: string
  open_url?: string
  runtime_url?: string
}

export interface AgentEvent {
  id: string
  kind: string
  title?: string
  text?: string
  tool?: string
  at: string
  member_id?: number
  source?: string
}

export interface AgentSwarm {
  id: string
  name: string
  status: string
  mode: string
  allowlist_ref?: string
  max_concurrent: number
  host_cap: number
  org_cap: number
  members: AgentSwarmMember[]
  runs?: AgentSwarmRun[]
  last_error?: string
  author: string
  created_at: string
  updated_at: string
  started_at?: string
  stopped_at?: string
  can_write?: boolean
}

export interface CreateAgentSwarmInput {
  name: string
  max_concurrent?: number
  mode?: string
  allowlist_ref?: string
  members: AgentSwarmMemberInput[]
}

export interface PatchAgentSwarmInput {
  name?: string
  max_concurrent?: number
  mode?: string
  allowlist_ref?: string
  members?: AgentSwarmMemberInput[]
}

export interface WorkProject {
  number: number
  title: string
  description: string
  status: 'open' | 'closed'
  layout: WorkProjectLayout | string
  template: string
  columns: string[]
  views?: WorkProjectView[]
  workflows?: WorkProjectWorkflow[]
  item_count: number
  author: string
  repo?: string
  org?: string
  slug?: string
  closed_at?: string
  created_at: string
  updated_at: string
  can_update?: boolean
  items?: WorkItem[]
}

export type MRReviewState = 'approve' | 'request_changes' | 'comment'

export interface MRReview {
  id: number
  author: string
  state: MRReviewState
  body: string
  agent_label?: string
  parent_id?: number
  resolved?: boolean
  resolved_by?: string
  resolved_at?: string
  reactions?: { emoji: string; count: number; me?: boolean }[]
  created_at: string
}

export interface DriverEntry {
  name: string
  path: string
  is_dir: boolean
  size: number
  mod_time: number
  /** Atalho do hub Compartilhado: muda o root em vez de navegar path. */
  target_root?: DriverRoot
  virtual?: boolean
}

export interface DriverList {
  root: DriverRoot
  path: string
  items: DriverEntry[]
  hub?: boolean
}

export interface SocialGroup {
  id: number
  name: string
  description: string
  owner_user_id: number
  member_count: number
}

export interface SocialThread {
  id: number
  kind: 'dm' | 'group'
  title: string
  peer_user_id?: number
  last_body?: string
  last_at?: string
}

export interface SocialMessage {
  id: number
  thread_kind: string
  thread_id: number
  author_id: number
  body: string
  created_at: string
}

export interface PageEnvelope<T> {
  items: T[]
  total: number
  page: number
  per_page: number
}

function withQuery(path: string, params?: PageParams): string {
  if (!params) return path
  const sp = new URLSearchParams()
  if (params.page != null) sp.set('page', String(params.page))
  if (params.per_page != null) sp.set('per_page', String(params.per_page))
  if (params.q) sp.set('q', params.q)
  if (params.role) sp.set('role', params.role)
  if (params.status) sp.set('status', params.status)
  if (params.sftp) sp.set('sftp', params.sftp)
  if (params.samba) sp.set('samba', params.samba)
  if (params.disabled) sp.set('disabled', params.disabled)
  const qs = sp.toString()
  return qs ? `${path}?${qs}` : path
}

export const api = {
  login: (username: string, password: string, aud?: string) =>
    request<{ token: string; user: User }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password, ...(aud ? { aud } : {}) }),
    }),
  logout: () => request<void>('/auth/logout', { method: 'POST' }),
  // me restaura {id, username, role} depois de um refresh — cookie SSO
  // ou Bearer. 401 aqui não redireciona (sonda de sessão).
  me: () => request<User>('/auth/me'),

  status: () => request<StatusResponse>('/status'),

  /** Nginx static flag — works while xvpn-server is restarting. */
  maintenance: async (): Promise<MaintenanceFlag> => {
    const res = await fetch('/maintenance.json', { credentials: 'omit', cache: 'no-store' })
    if (res.status === 404) return { active: false }
    if (!res.ok) throw new ApiError(res.status, `maintenance ${res.status}`)
    return (await res.json()) as MaintenanceFlag
  },

  listUsers: (params?: PageParams) => request<PageEnvelope<User>>(withQuery('/users', params)),
  getUser: (id: number) => request<User>(`/users/${id}`),
  createUser: (username: string, password: string, role: Role, products?: Product[]) =>
    request<User>('/users', {
      method: 'POST',
      body: JSON.stringify({ username, password, role, products }),
    }),
  updateUser: (id: number, changes: { username?: string; role?: Role; products?: Product[] }) =>
    request<User>(`/users/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(changes),
    }),
  resetPassword: (id: number, password?: string) =>
    request<ResetPasswordResponse>(`/users/${id}/reset-password`, {
      method: 'POST',
      body: JSON.stringify({ password: password || undefined }),
    }),
  deleteUser: (id: number) => request<void>(`/users/${id}`, { method: 'DELETE' }),
  createInvite: (userId: number) => request<InviteResponse>(`/users/${userId}/invite`, { method: 'POST' }),
  // Acesso a arquivos (Fase 13, PLAN.md §6.9): aplica o estado desejado
  // de SFTP/Samba + chave pública SSH. O back-end calcula o diff e só
  // chama o provisionador pro que mudou (idempotente).
  setFileAccess: (id: number, body: {
    sftp_enabled: boolean
    samba_enabled: boolean
    ssh_public_key: string
    disk_quota_mb: number
  }) =>
    request<FileAccessResponse>(`/users/${id}/file-access`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  // Chaves SSH auto-registradas pelos dispositivos do usuário (Fase 14).
  // Só leitura — para revogar, revoga-se o dispositivo.
  listUserSSHKeys: (id: number) =>
    request<{ device_keys: DeviceSSHKey[] }>(`/users/${id}/ssh-keys`),

  listDevices: (params?: PageParams) => request<PageEnvelope<Device>>(withQuery('/devices', params)),
  deleteDevice: (id: number) => request<void>(`/devices/${id}`, { method: 'DELETE' }),

  // listMyDevices/deleteMyDevice são o autosserviço da Fase 10 (ver
  // PLAN.md §6.7): qualquer papel autenticado gerencia os próprios
  // dispositivos, sem precisar das telas administrativas.
  listMyDevices: () => request<Device[]>('/me/devices'),
  getMyPortal: () => request<PortalDashboard>('/me/portal'),
  listMyServices: () => request<{ items: ManagedService[] }>('/me/services'),
  createMyService: (body: { slug: string; kind: string; port?: number; backends?: string[] }) =>
    request<ManagedService>('/me/services', { method: 'POST', body: JSON.stringify(body) }),
  getMyService: (slug: string) => request<ManagedService>(`/me/services/${encodeURIComponent(slug)}`),
  deleteMyService: (slug: string) =>
    request<{ ok: boolean }>(`/me/services/${encodeURIComponent(slug)}`, { method: 'DELETE' }),
  listMyXContainers: () => request<{ items: XContainer[] }>('/me/xcontainers'),
  createMyXContainer: (body: {
    name: string
    image?: string
    network?: 'public' | 'vpn'
    cpu_limit?: string
    mem_limit?: string
    env?: Record<string, string>
  }) => request<XContainer>('/me/xcontainers', { method: 'POST', body: JSON.stringify(body) }),
  getMyXContainer: (name: string) =>
    request<XContainer>(`/me/xcontainers/${encodeURIComponent(name)}`),
  deleteMyXContainer: (name: string) =>
    request<void>(`/me/xcontainers/${encodeURIComponent(name)}`, { method: 'DELETE' }),
  createMyInvite: () => request<InviteResponse>('/me/invite', { method: 'POST' }),
  deleteMyDevice: (id: number) => request<void>(`/me/devices/${id}`, { method: 'DELETE' }),
  // Chave SSH manual no portal (Fase 15) — distinta das chaves automáticas
  // dos dispositivos (POST /me/ssh-key via túnel).
  updateMySSHPublicKey: (sshPublicKey: string) =>
    request<User>('/me/ssh-public-key', {
      method: 'PUT',
      body: JSON.stringify({ ssh_public_key: sshPublicKey }),
    }),
  listMyForgeSSHKeys: () => request<{ keys: ForgeSSHKey[] }>('/me/forge-ssh-keys'),
  createMyForgeSSHKey: (body: { title: string; public_key: string }) =>
    request<ForgeSSHKey>('/me/forge-ssh-keys', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  deleteMyForgeSSHKey: (id: number) => request<void>(`/me/forge-ssh-keys/${id}`, { method: 'DELETE' }),
  // Autosserviço de senha (Fase 18). 204 sem corpo — a senha nova nunca
  // volta na resposta (diferente do reset administrativo, que devolve a
  // gerada uma única vez).
  changeMyPassword: (currentPassword: string, newPassword: string) =>
    request<void>('/me/password', {
      method: 'PATCH',
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),

  listAudit: (params?: PageParams) => request<PageEnvelope<AuditLog>>(withQuery('/audit', params)),

  getConfig: () => request<ConfigResponse>('/config'),
  updateConfig: (body: { invite_token_ttl_minutes?: number; jwt_token_ttl_minutes?: number }) =>
    request<ConfigResponse>('/config', { method: 'PATCH', body: JSON.stringify(body) }),
  getCodespaceLLMSettings: () => request<CodespaceLLMSettings>('/config/xcodespaces'),
  updateCodespaceLLMSettings: (body: {
    provider?: CodespaceLLMProvider
    base_url?: string
    model?: string
    api_key?: string
  }) => request<CodespaceLLMSettings>('/config/xcodespaces', { method: 'PATCH', body: JSON.stringify(body) }),
  listLLMProviders: () => request<{ items: LLMProviderAdmin[] }>('/admin/llm/providers'),
  createLLMProvider: (body: {
    slug: string
    display_name?: string
    protocol: string
    base_url?: string
    api_key?: string
    enabled?: boolean
  }) => request<LLMProviderAdmin>('/admin/llm/providers', { method: 'POST', body: JSON.stringify(body) }),
  patchLLMProvider: (
    id: number,
    body: { display_name?: string; protocol?: string; base_url?: string; api_key?: string; enabled?: boolean },
  ) => request<LLMProviderAdmin>(`/admin/llm/providers/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteLLMProvider: (id: number) => request<void>(`/admin/llm/providers/${id}`, { method: 'DELETE' }),
  testLLMProvider: (id: number, body?: { model?: string; api_key?: string }) =>
    request<{ ok: boolean; model: string; text: string }>(`/admin/llm/providers/${id}/test`, {
      method: 'POST',
      body: JSON.stringify(body ?? {}),
    }),
  createLLMModel: (
    providerId: number,
    body: { external_id: string; label?: string; enabled?: boolean; is_default?: boolean },
  ) =>
    request<LLMModelAdmin>(`/admin/llm/providers/${providerId}/models`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchLLMModel: (
    id: number,
    body: { external_id?: string; label?: string; enabled?: boolean; is_default?: boolean },
  ) => request<LLMModelAdmin>(`/admin/llm/models/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteLLMModel: (id: number) => request<void>(`/admin/llm/models/${id}`, { method: 'DELETE' }),
  testCodespaceLLM: (body: {
    provider?: CodespaceLLMProvider
    base_url?: string
    model?: string
    api_key?: string
  }) =>
    request<{ ok: boolean; model: string; text: string }>('/config/xcodespaces/test', {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  getBackupSettings: () => request<BackupSettings>('/backups/settings'),
  updateBackupSettings: (body: Partial<BackupSettings>) =>
    request<BackupSettings>('/backups/settings', { method: 'PATCH', body: JSON.stringify(body) }),
  getBackupStatus: () => request<BackupStatus>('/backups/status'),
  listBackupDestinations: () => request<{ items: BackupDestination[] }>('/backups/destinations'),
  createBackupDestination: (body: {
    name: string
    kind: BackupKind
    endpoint?: string
    path?: string
    enabled?: boolean
    secret?: BackupSecret
  }) => request<BackupDestination>('/backups/destinations', { method: 'POST', body: JSON.stringify(body) }),
  updateBackupDestination: (
    id: number,
    body: {
      name?: string
      kind?: BackupKind
      endpoint?: string
      path?: string
      enabled?: boolean
      secret?: BackupSecret
    },
  ) => request<BackupDestination>(`/backups/destinations/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteBackupDestination: (id: number) => request<void>(`/backups/destinations/${id}`, { method: 'DELETE' }),
  listBackupJobs: () => request<{ items: BackupJob[] }>('/backups/jobs'),
  runBackup: (id: number, dryRun: boolean) =>
    request<BackupJob>(`/backups/destinations/${id}/run`, {
      method: 'POST',
      body: JSON.stringify({ dry_run: dryRun }),
    }),
  restoreBackup: (id: number, body: { dry_run?: boolean; confirm?: boolean; target_dir?: string }) =>
    request<BackupJob>(`/backups/jobs/${id}/restore`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  getDNS: () => request<DNSResponse>('/dns'),
  updateDNS: (body: { forwarders?: string; cache_size?: number; catch_all?: boolean }) =>
    request<DNSResponse>('/dns', { method: 'PATCH', body: JSON.stringify(body) }),
  createDNSRecord: (body: { hostname: string; ipv4: string; comment?: string; enabled?: boolean }) =>
    request<DNSResponse>('/dns/records', { method: 'POST', body: JSON.stringify(body) }),
  updateDNSRecord: (
    id: number,
    body: { hostname: string; ipv4: string; comment?: string; enabled?: boolean },
  ) => request<DNSResponse>(`/dns/records/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteDNSRecord: (id: number) => request<DNSResponse>(`/dns/records/${id}`, { method: 'DELETE' }),
  applyDNS: () => request<DNSResponse>('/dns/apply', { method: 'POST' }),
  getPublicDNSSettings: () =>
    request<{ accounts: CloudflareAccount[]; cloudflare: boolean }>('/dns/public/settings'),
  createCloudflareAccount: (body: { name: string; email: string; token: string }) =>
    request<CloudflareAccount>('/dns/public/settings/accounts', { method: 'POST', body: JSON.stringify(body) }),
  deleteCloudflareAccount: (id: number) =>
    request<void>(`/dns/public/settings/accounts/${id}`, { method: 'DELETE' }),
  listPublicZones: () => request<{ items: PublicZone[]; cloudflare: boolean }>('/dns/public/zones'),
  importPublicZones: () => request<{ items: PublicZone[]; cloudflare: boolean }>('/dns/public/zones/import', { method: 'POST' }),
  createPublicZone: (body: { name: string; account_id?: number; intranet?: boolean }) =>
    request<PublicZone>('/dns/public/zones', { method: 'POST', body: JSON.stringify(body) }),
  getPublicZone: (id: number) => request<PublicZone>(`/dns/public/zones/${id}`),
  listPublicRecords: (zoneId: number) =>
    request<{ items: PublicRecord[]; zone: PublicZone }>(`/dns/public/zones/${zoneId}/records`),
  createPublicRecord: (
    zoneId: number,
    body: {
      type: string
      name: string
      content: string
      ttl?: number
      proxied?: boolean
      intranet_ipv4?: string
      comment?: string
    },
  ) => request<PublicRecord>(`/dns/public/zones/${zoneId}/records`, { method: 'POST', body: JSON.stringify(body) }),
  deletePublicRecord: (zoneId: number, id: number) =>
    request<void>(`/dns/public/zones/${zoneId}/records/${id}`, { method: 'DELETE' }),

  // joinWaitlist é o único endpoint de escrita público (sem
  // autenticação) de toda a API — chamado da landing page em "/". Ver
  // PLAN.md pela decisão de design e o rate limit aplicado no backend.
  joinWaitlist: (name: string, email: string, message: string) =>
    request<WaitlistEntry>('/waitlist', {
      method: 'POST',
      body: JSON.stringify({ name, email, message }),
    }),
  listWaitlist: (params?: PageParams) => request<PageEnvelope<WaitlistEntry>>(withQuery('/waitlist', params)),
  approveWaitlist: (id: number) => request<WaitlistEntry>(`/waitlist/${id}/approve`, { method: 'POST' }),
  rejectWaitlist: (id: number) => request<WaitlistEntry>(`/waitlist/${id}/reject`, { method: 'POST' }),
  // provisionWaitlist orquestra "aprovar e provisionar": cria o User +
  // InviteToken num só passo e marca o cadastro como aprovado (ver
  // handleProvisionWaitlist no servidor).
  provisionWaitlist: (id: number, username: string, role: Role) =>
    request<ProvisionWaitlistResponse>(`/waitlist/${id}/provision`, {
      method: 'POST',
      body: JSON.stringify({ username, role }),
    }),

  listClients: (params?: PageParams & { status?: string }) =>
    request<PageEnvelope<ClientAccount>>(withQuery('/admin/clients', params)),
  getClient: (id: number) => request<ClientAccount>(`/admin/clients/${id}`),
  createClient: (body: { slug: string; display_name: string; status?: ClientStatus; plan_id?: number }) =>
    request<ClientAccount>('/admin/clients', { method: 'POST', body: JSON.stringify(body) }),
  patchClient: (id: number, body: { display_name?: string; status?: ClientStatus; plan_id?: number }) =>
    request<ClientAccount>(`/admin/clients/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  listPlans: (params?: PageParams) => request<PageEnvelope<Plan>>(withQuery('/admin/plans', params)),
  getPlan: (id: number) => request<Plan>(`/admin/plans/${id}`),
  createPlan: (body: { slug: string; name: string; entitlements?: PlanEntitlement[]; active?: boolean }) =>
    request<Plan>('/admin/plans', { method: 'POST', body: JSON.stringify(body) }),
  patchPlan: (id: number, body: { name?: string; entitlements?: PlanEntitlement[]; active?: boolean }) =>
    request<Plan>(`/admin/plans/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  listAdminInvoices: (params?: { client_id?: number; status?: string }) => {
    const sp = new URLSearchParams()
    if (params?.client_id != null) sp.set('client_id', String(params.client_id))
    if (params?.status) sp.set('status', params.status)
    const qs = sp.toString()
    return request<{ items: Invoice[] }>(`/admin/invoices${qs ? `?${qs}` : ''}`)
  },
  getAdminInvoice: (id: number) => request<Invoice>(`/admin/invoices/${id}`),
  createInvoiceFromUsage: (body: {
    client_id: number
    period_start: string
    period_end: string
    notes?: string
  }) => request<Invoice>('/admin/invoices', { method: 'POST', body: JSON.stringify(body) }),
  issueInvoice: (id: number) => request<Invoice>(`/admin/invoices/${id}/issue`, { method: 'POST' }),
  markInvoicePaid: (id: number) => request<Invoice>(`/admin/invoices/${id}/mark-paid`, { method: 'POST' }),
  voidInvoice: (id: number) => request<Invoice>(`/admin/invoices/${id}/void`, { method: 'POST' }),
  listMyInvoices: (params?: { status?: string }) => {
    const sp = new URLSearchParams()
    if (params?.status) sp.set('status', params.status)
    const qs = sp.toString()
    return request<{ items: Invoice[]; client_id: number }>(`/me/invoices${qs ? `?${qs}` : ''}`)
  },
  listMyUsage: (params?: { product?: string; metric?: string }) => {
    const sp = new URLSearchParams()
    if (params?.product) sp.set('product', params.product)
    if (params?.metric) sp.set('metric', params.metric)
    const qs = sp.toString()
    return request<{ items: UsageRecord[]; client_id: number }>(`/me/usage${qs ? `?${qs}` : ''}`)
  },
  aggregateMyUsage: (from: string, to: string) => {
    const sp = new URLSearchParams({ from, to })
    return request<{ client_id: number; from: string; to: string; items: UsageAggregate[] }>(
      `/me/usage/aggregate?${sp}`,
    )
  },

  // Catálogo do marketplace (Fases 11/16): listagem já filtrada por ACL;
  // publicação só via POST /marketplace/sync (CI). No painel resta ACL + download.
  listMarketplaceApps: () => request<MarketplaceApp[]>('/marketplace/apps'),
  setMarketplaceAppAccess: (id: number, userIds: number[]) =>
    request<{ user_ids: number[] }>(`/marketplace/apps/${id}/access`, {
      method: 'PUT',
      body: JSON.stringify({ user_ids: userIds }),
    }),
  downloadMarketplaceAsset,
  marketplaceStats: () => request<MarketplaceStats>('/marketplace/stats'),

  listProjects: (scope?: 'all' | 'mine', cards?: boolean, opts?: { org?: string; team?: string }) => {
    const q = new URLSearchParams()
    if (scope) q.set('scope', scope)
    if (cards) q.set('cards', '1')
    if (opts?.org) q.set('org', opts.org)
    if (opts?.team) q.set('team', opts.team)
    const qs = q.toString()
    return request<{ items: Project[] }>(qs ? `/projects?${qs}` : '/projects')
  },
  getForgeOrg: (org: string) => request<ForgeOrg>(`/orgs/${encodeURIComponent(org)}`),
  listOrgTeamMembers: (org: string, team: string) =>
    request<{ items: { user_id: number; username: string }[] }>(
      `/orgs/${encodeURIComponent(org)}/teams/${encodeURIComponent(team)}/members`,
    ),
  addOrgTeamMember: (org: string, team: string, userID: number) =>
    request<{ user_id: number; username: string }>(
      `/orgs/${encodeURIComponent(org)}/teams/${encodeURIComponent(team)}/members`,
      { method: 'POST', body: JSON.stringify({ user_id: userID }) },
    ),
  removeOrgTeamMember: (org: string, team: string, userID: number) =>
    request<{ ok: boolean }>(
      `/orgs/${encodeURIComponent(org)}/teams/${encodeURIComponent(team)}/members/${userID}`,
      { method: 'DELETE' },
    ),
  getXgitOverview: () => request<XgitOverview>('/xgit/overview'),
  getXgitActivity: (month: string) =>
    request<XgitActivityPage>(`/xgit/activity?month=${encodeURIComponent(month)}`),
  listXgitStars: () => request<{ items: Project[] }>('/xgit/stars'),
  listXgitPackages: () => request<{ items: ForgePackage[] }>('/xgit/packages'),
  listProjectPackages: (slug: string) =>
    request<{ items: ForgePackage[]; can_publish: boolean }>(projectAPI(slug, `/packages`)),
  uploadProjectPackage: (slug: string, fields: { name: string; version: string; kind?: ForgePackageKind; description?: string; file: File }) =>
    uploadProjectPackage(slug, fields),
  downloadProjectPackage: (slug: string, id: number, filename: string) =>
    downloadProjectPackage(slug, id, filename),
  toggleProjectStar: (slug: string) => request<Project>(projectAPI(slug, `/star`), { method: 'POST' }),
  toggleProjectPin: (slug: string) => request<Project>(projectAPI(slug, `/pin`), { method: 'POST' }),
  forkProject: (slug: string, body: { org: string; slug?: string }) =>
    request<Project>(projectAPI(slug, `/fork`), { method: 'POST', body: JSON.stringify(body) }),
  listForgeOrgs: () => request<{ items: { slug: string; name: string; description: string }[] }>('/orgs'),
  createXgitRepo: (body: {
    org: string
    slug: string
    name: string
    description?: string
    network?: MarketplaceNetwork
    team?: string
  }) => request<Project>('/xgit/repos', { method: 'POST', body: JSON.stringify(body) }),
  getXgitSettings: () =>
    request<{
      default_visibility: MarketplaceVisibility
      default_network: MarketplaceNetwork
      allow_member_create: boolean
      agents_max_concurrent: number
      clone_host: string
    }>('/xgit/settings'),
  updateXgitSettings: (body: {
    default_visibility?: MarketplaceVisibility
    default_network?: MarketplaceNetwork
    allow_member_create?: boolean
    agents_max_concurrent?: number
  }) =>
    request<{
      default_visibility: MarketplaceVisibility
      default_network: MarketplaceNetwork
      allow_member_create: boolean
      agents_max_concurrent: number
      clone_host: string
    }>('/xgit/settings', { method: 'PATCH', body: JSON.stringify(body) }),
  listProjectTree: (slug: string, ref?: string, path?: string) => {
    const q = new URLSearchParams()
    if (ref) q.set('ref', ref)
    if (path) q.set('path', path)
    const qs = q.toString()
    return request<{
      items: GitTreeEntry[]
      ref: string
      path: string
      commit_count?: number
      tags?: string[]
      languages?: GitLangStat[]
    }>(projectAPI(slug, `/tree${qs ? `?${qs}` : ''}`))
  },
  getProjectBlob: (slug: string, path: string, ref?: string) => {
    const q = new URLSearchParams({ path })
    if (ref) q.set('ref', ref)
    return request<{ path: string; ref: string; binary: boolean; content: string }>(
      projectAPI(slug, `/blob?${q}`),
    )
  },
  listProjectCommits: (slug: string, ref?: string, path?: string) => {
    const q = new URLSearchParams()
    if (ref) q.set('ref', ref)
    if (path) q.set('path', path)
    const qs = q.toString()
    return request<{ items: GitCommit[] }>(projectAPI(slug, `/commits${qs ? `?${qs}` : ''}`))
  },
  getCommit: (slug: string, sha: string) =>
    request<GitCommitView>(projectAPI(slug, `/commits/${encodeURIComponent(sha)}`)),
  compareBranches: (slug: string, base: string, head: string, n?: number) => {
    const q = new URLSearchParams({ base, head })
    if (n) q.set('n', String(n))
    return request<CompareResult>(projectAPI(slug, `/compare?${q}`))
  },
  getProject: (slug: string) => request<Project>(projectAPI(slug, ``)),
  listWikiPages: (slug: string) => request<{ items: { page: string }[] }>(projectAPI(slug, `/wiki`)),
  getWikiPage: (slug: string, page: string) =>
    request<{ page: string; content: string }>(projectAPI(slug, `/wiki/${encodeURIComponent(page)}`)),
  putWikiPage: (slug: string, page: string, content: string, message: string) =>
    request<{ page: string; sha: string }>(projectAPI(slug, `/wiki/${encodeURIComponent(page)}`), {
      method: 'PUT',
      body: JSON.stringify({ content, message }),
    }),
  getProjectPages: (slug: string) =>
    request<{ url: string; published: boolean }>(projectAPI(slug, `/pages`)),
  getProjectSecurity: (slug: string) =>
    request<{
      alerts: {
        id: number
        kind: string
        severity: string
        title: string
        tool: string
        status: string
        verification: string
      }[]
      targets: string[]
      policy: string
      setup: Record<string, string>
      can_report: boolean
      can_configure: boolean
    }>(projectAPI(slug, `/security`)),
  putProjectSecTargets: (slug: string, hosts: string[]) =>
    request<{ targets: string[] }>(projectAPI(slug, `/security/targets`), {
      method: 'PUT',
      body: JSON.stringify({ hosts }),
    }),
  createSecurityReport: (slug: string, title: string, body: string) =>
    request<{ number: number }>(projectAPI(slug, `/security/report`), {
      method: 'POST',
      body: JSON.stringify({ title, body }),
    }),
  publishProjectPages: (slug: string, source: 'docs' | 'public' = 'docs') =>
    request<{ ok: boolean; url: string }>(projectAPI(slug, `/pages?source=${source}`), { method: 'POST' }),
  createProject: (body: {
    org: string
    slug: string
    name: string
    description?: string
    files_enabled?: boolean
    visibility?: MarketplaceVisibility
    network?: MarketplaceNetwork
    runners?: string[]
    team?: string
  }) => request<Project>('/projects', { method: 'POST', body: JSON.stringify(body) }),
  updateProject: (
    slug: string,
    body: {
      name?: string
      description?: string
      files_enabled?: boolean
      visibility?: MarketplaceVisibility
      network?: MarketplaceNetwork
      runners?: string[]
      default_branch?: string
      archived?: boolean
      actions_fork_prs?: boolean
      act_platforms?: string[]
    },
  ) => request<Project>(projectAPI(slug, ``), { method: 'PATCH', body: JSON.stringify(body) }),
  deleteProject: (slug: string, confirm: string) =>
    request<void>(projectAPI(slug, ``), {
      method: 'DELETE',
      body: JSON.stringify({ confirm }),
    }),
  transferProject: (slug: string, org: string) =>
    request<Project>(projectAPI(slug, `/transfer`), {
      method: 'POST',
      body: JSON.stringify({ org }),
    }),
  setProjectMembers: (slug: string, members: { user_id: number; role: ProjectRole }[]) =>
    request<Project>(projectAPI(slug, `/members`), {
      method: 'PUT',
      body: JSON.stringify({ members }),
    }),
  getProjectCodespaceEnvs: (slug: string) =>
    request<{ items: ProjectCodespaceEnv[] }>(projectAPI(slug, `/codespaces/envs`)),
  putProjectCodespaceEnvs: (slug: string, items: { name: string; value: string; secret: boolean }[]) =>
    request<{ items: ProjectCodespaceEnv[] }>(projectAPI(slug, `/codespaces/envs`), {
      method: 'PUT',
      body: JSON.stringify({ items }),
    }),
  getProjectActionsEnvs: (slug: string) =>
    request<{ items: ProjectCodespaceEnv[] }>(projectAPI(slug, `/actions/envs`)),
  putProjectActionsEnvs: (slug: string, items: { name: string; value: string; secret: boolean }[]) =>
    request<{ items: ProjectCodespaceEnv[] }>(projectAPI(slug, `/actions/envs`), {
      method: 'PUT',
      body: JSON.stringify({ items }),
    }),
  listProjectEnvironments: (slug: string) =>
    request<{ items: ProjectEnvironment[] }>(projectAPI(slug, `/environments`)),
  createProjectEnvironment: (slug: string, body: { name: string; required_reviewers?: string[] }) =>
    request<ProjectEnvironment>(projectAPI(slug, `/environments`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  getProjectEnvironment: (slug: string, name: string) =>
    request<ProjectEnvironment>(projectAPI(slug, `/environments/${encodeURIComponent(name)}`)),
  patchProjectEnvironment: (
    slug: string,
    name: string,
    body: { name?: string; required_reviewers?: string[] },
  ) =>
    request<ProjectEnvironment>(projectAPI(slug, `/environments/${encodeURIComponent(name)}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteProjectEnvironment: (slug: string, name: string) =>
    request<void>(projectAPI(slug, `/environments/${encodeURIComponent(name)}`), { method: 'DELETE' }),
  getProjectEnvironmentSecrets: (slug: string, name: string) =>
    request<{ items: ProjectCodespaceEnv[] }>(
      projectAPI(slug, `/environments/${encodeURIComponent(name)}/secrets`),
    ),
  putProjectEnvironmentSecrets: (
    slug: string,
    name: string,
    items: { name: string; value: string; secret: boolean }[],
  ) =>
    request<{ items: ProjectCodespaceEnv[] }>(
      projectAPI(slug, `/environments/${encodeURIComponent(name)}/secrets`),
      { method: 'PUT', body: JSON.stringify({ items }) },
    ),
  listProjectWebhooks: (slug: string) =>
    request<{ items: ProjectWebhook[] }>(projectAPI(slug, `/hooks`)),
  createProjectWebhook: (
    slug: string,
    body: { url: string; secret?: string; events: WebhookEvent[]; active?: boolean },
  ) =>
    request<ProjectWebhook>(projectAPI(slug, `/hooks`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchProjectWebhook: (
    slug: string,
    id: number,
    body: { url?: string; secret?: string; events?: WebhookEvent[]; active?: boolean },
  ) =>
    request<ProjectWebhook>(projectAPI(slug, `/hooks/${id}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteProjectWebhook: (slug: string, id: number) =>
    request<void>(projectAPI(slug, `/hooks/${id}`), { method: 'DELETE' }),
  listWebhookDeliveries: (slug: string, id: number) =>
    request<{ items: WebhookDelivery[] }>(projectAPI(slug, `/hooks/${id}/deliveries`)),
  listProjectDeployKeys: (slug: string) =>
    request<{ items: ProjectDeployKey[] }>(projectAPI(slug, `/deploy-keys`)),
  createProjectDeployKey: (
    slug: string,
    body: { title: string; public_key: string; read_only?: boolean },
  ) =>
    request<ProjectDeployKey>(projectAPI(slug, `/deploy-keys`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  deleteProjectDeployKey: (slug: string, id: number) =>
    request<void>(projectAPI(slug, `/deploy-keys/${id}`), { method: 'DELETE' }),
  getProjectGit: (slug: string) => request<ProjectGit>(projectAPI(slug, `/git`)),
  initProjectGit: (slug: string) =>
    request<ProjectGit>(projectAPI(slug, `/git`), { method: 'POST' }),
  setProtectedBranches: (slug: string, branches: ProtectedBranch[]) =>
    request<ProjectGit>(projectAPI(slug, `/protected-branches`), {
      method: 'PUT',
      body: JSON.stringify({ branches }),
    }),
  listProjectBranches: (slug: string) =>
    request<{ items: string[] }>(projectAPI(slug, `/branches`)),
  listRecentBranches: (slug: string, n?: number) => {
    const q = new URLSearchParams({ sort: 'recent' })
    if (n) q.set('n', String(n))
    return request<{ items: BranchRecent[] }>(projectAPI(slug, `/branches?${q}`))
  },
  listMergeRequests: (
    slug: string,
    opts?: {
      status?: MergeRequestStatus
      q?: string
      author?: string
      assignee?: string
      reviewer?: string
      label?: string
      draft?: boolean
      sort?: 'newest' | 'oldest' | 'updated'
    },
  ) => {
    const q = new URLSearchParams()
    if (opts?.status) q.set('status', opts.status)
    if (opts?.q) q.set('q', opts.q)
    if (opts?.author) q.set('author', opts.author)
    if (opts?.assignee) q.set('assignee', opts.assignee)
    if (opts?.reviewer) q.set('reviewer', opts.reviewer)
    if (opts?.label) q.set('label', opts.label)
    if (opts?.draft) q.set('draft', 'true')
    if (opts?.sort) q.set('sort', opts.sort)
    const qs = q.toString()
    return request<{ items: MergeRequest[]; open_count: number; closed_count: number; merged_count: number }>(
      projectAPI(slug, `/merge-requests${qs ? `?${qs}` : ''}`),
    )
  },
  getMergeRequest: (slug: string, iid: number) =>
    request<MergeRequest>(projectAPI(slug, `/merge-requests/${iid}`)),
  createMergeRequest: (
    slug: string,
    body: {
      title: string
      description?: string
      source_branch: string
      target_branch: string
      labels?: string[]
      assignees?: string[]
      reviewers?: string[]
      draft?: boolean
    },
  ) =>
    request<MergeRequest>(projectAPI(slug, `/merge-requests`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchMergeRequest: (
    slug: string,
    iid: number,
    body: {
      title?: string
      description?: string
      labels?: string[]
      assignees?: string[]
      reviewers?: string[]
      milestone_number?: number | null
      draft?: boolean
    },
  ) =>
    request<MergeRequest>(projectAPI(slug, `/merge-requests/${iid}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  mergeMergeRequest: (slug: string, iid: number) =>
    request<MergeRequest>(projectAPI(slug, `/merge-requests/${iid}/merge`), { method: 'POST' }),
  closeMergeRequest: (slug: string, iid: number) =>
    request<MergeRequest>(projectAPI(slug, `/merge-requests/${iid}/close`), { method: 'POST' }),
  watchMergeRequest: (slug: string, iid: number, watch: boolean) =>
    request<MergeRequest>(projectAPI(slug, `/merge-requests/${iid}/watch`), {
      method: 'POST',
      body: JSON.stringify({ watch }),
    }),
  listMRCommits: (slug: string, iid: number) =>
    request<{ items: GitCommit[] }>(projectAPI(slug, `/merge-requests/${iid}/commits`)),
  getMRDiff: (slug: string, iid: number) =>
    request<MRDiffResult>(projectAPI(slug, `/merge-requests/${iid}/diff`)),
  listMRReviews: (slug: string, iid: number) =>
    request<{ items: MRReview[] }>(projectAPI(slug, `/merge-requests/${iid}/reviews`)),
  createMRReview: (
    slug: string,
    iid: number,
    body: { state: MRReviewState; body?: string; parent_id?: number },
  ) =>
    request<MRReview>(projectAPI(slug, `/merge-requests/${iid}/reviews`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  resolveMRReview: (slug: string, iid: number, reviewId: number) =>
    request<MRReview>(projectAPI(slug, `/merge-requests/${iid}/reviews/${reviewId}/resolve`), {
      method: 'POST',
    }),
  unresolveMRReview: (slug: string, iid: number, reviewId: number) =>
    request<MRReview>(projectAPI(slug, `/merge-requests/${iid}/reviews/${reviewId}/unresolve`), {
      method: 'POST',
    }),
  toggleMRReviewReaction: (slug: string, iid: number, reviewId: number, emoji: string) =>
    request<{ emoji: string; removed: boolean; reactions?: MRReview['reactions'] }>(
      projectAPI(slug, `/merge-requests/${iid}/reviews/${reviewId}/reactions`),
      {
        method: 'POST',
        body: JSON.stringify({ emoji }),
      },
    ),
  listIssues: (
    slug: string,
    opts?: {
      status?: IssueStatus
      q?: string
      author?: string
      assignee?: string
      label?: string
      mentioned?: string
      milestone?: number
      sort?: 'newest' | 'oldest' | 'updated'
    },
  ) => {
    const q = new URLSearchParams()
    if (opts?.status) q.set('status', opts.status)
    if (opts?.q) q.set('q', opts.q)
    if (opts?.author) q.set('author', opts.author)
    if (opts?.assignee) q.set('assignee', opts.assignee)
    if (opts?.label) q.set('label', opts.label)
    if (opts?.mentioned) q.set('mentioned', opts.mentioned)
    if (opts?.milestone) q.set('milestone', String(opts.milestone))
    if (opts?.sort) q.set('sort', opts.sort)
    const qs = q.toString()
    return request<IssueList>(projectAPI(slug, `/issues${qs ? `?${qs}` : ''}`))
  },
  getIssue: (slug: string, n: number) =>
    request<Issue>(projectAPI(slug, `/issues/${n}`)),
  listIssueComments: (slug: string, n: number, params?: PageParams) =>
    request<PageEnvelope<IssueComment>>(withQuery(projectAPI(slug, `/issues/${n}/comments`), params)),
  createIssueComment: (slug: string, n: number, body: string) =>
    request<IssueComment>(projectAPI(slug, `/issues/${n}/comments`), {
      method: 'POST',
      body: JSON.stringify({ body }),
    }),
  createIssue: (
    slug: string,
    body: {
      title: string
      body?: string
      labels?: string[]
      assignees?: string[]
      milestone?: number
      parent_id?: number
    },
  ) =>
    request<Issue>(projectAPI(slug, `/issues`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchIssue: (
    slug: string,
    n: number,
    body: { title?: string; body?: string; status?: IssueStatus; labels?: string[]; assignees?: string[]; milestone?: number },
  ) =>
    request<Issue>(projectAPI(slug, `/issues/${n}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  listDiscussionCategories: (slug: string) =>
    request<{ items: DiscussionCategory[] }>(projectAPI(slug, `/discussions/categories`)),
  listDiscussions: (
    slug: string,
    opts?: {
      status?: DiscussionStatus
      category?: string
      q?: string
      author?: string
      answered?: 'true' | 'false'
      sort?: 'newest' | 'oldest' | 'top' | 'updated'
    },
  ) => {
    const q = new URLSearchParams()
    if (opts?.status) q.set('status', opts.status)
    if (opts?.category) q.set('category', opts.category)
    if (opts?.q) q.set('q', opts.q)
    if (opts?.author) q.set('author', opts.author)
    if (opts?.answered) q.set('answered', opts.answered)
    if (opts?.sort) q.set('sort', opts.sort)
    const qs = q.toString()
    return request<DiscussionList>(projectAPI(slug, `/discussions${qs ? `?${qs}` : ''}`))
  },
  getDiscussion: (slug: string, n: number) =>
    request<Discussion>(projectAPI(slug, `/discussions/${n}`)),
  createDiscussion: (
    slug: string,
    body: {
      title: string
      body?: string
      category?: string
      related_issue_number?: number
      poll_options?: string[]
    },
  ) =>
    request<Discussion>(projectAPI(slug, `/discussions`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchDiscussion: (
    slug: string,
    n: number,
    body: {
      title?: string
      body?: string
      category?: string
      status?: DiscussionStatus
      related_issue_number?: number
      clear_related_issue?: boolean
      pinned?: boolean
      locked?: boolean
    },
  ) =>
    request<Discussion>(projectAPI(slug, `/discussions/${n}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  toggleDiscussionVote: (slug: string, n: number) =>
    request<{ voted: boolean; vote_count: number }>(projectAPI(slug, `/discussions/${n}/vote`), {
      method: 'POST',
    }),
  listDiscussionComments: (slug: string, n: number, params?: PageParams) =>
    request<PageEnvelope<DiscussionComment>>(withQuery(projectAPI(slug, `/discussions/${n}/comments`), params)),
  createDiscussionComment: (slug: string, n: number, body: string, agentLabel?: string) =>
    request<DiscussionComment>(projectAPI(slug, `/discussions/${n}/comments`), {
      method: 'POST',
      body: JSON.stringify({ body, ...(agentLabel ? { agent_label: agentLabel } : {}) }),
    }),
  toggleDiscussionCommentVote: (slug: string, n: number, cid: number) =>
    request<{ voted: boolean; vote_count: number }>(projectAPI(slug, `/discussions/${n}/comments/${cid}/vote`), {
      method: 'POST',
    }),
  markDiscussionAnswer: (slug: string, n: number, messageId: number) =>
    request<Discussion>(projectAPI(slug, `/discussions/${n}/answer`), {
      method: 'POST',
      body: JSON.stringify({ message_id: messageId }),
    }),
  voteDiscussionPoll: (slug: string, n: number, optionId: number) =>
    request<Discussion>(projectAPI(slug, `/discussions/${n}/poll/vote`), {
      method: 'POST',
      body: JSON.stringify({ option_id: optionId }),
    }),
  listIssueLabels: (slug: string) =>
    request<{ items: IssueLabel[] }>(projectAPI(slug, `/labels`)),
  createIssueLabel: (slug: string, body: { name: string; color?: string; description?: string }) =>
    request<IssueLabel>(projectAPI(slug, `/labels`), { method: 'POST', body: JSON.stringify(body) }),
  patchIssueLabel: (slug: string, name: string, body: { color?: string; description?: string }) =>
    request<IssueLabel>(projectAPI(slug, `/labels/${encodeURIComponent(name)}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  listMilestones: (slug: string, status?: 'open' | 'closed') => {
    const q = status ? `?status=${status}` : ''
    return request<{ items: Milestone[] }>(projectAPI(slug, `/milestones${q}`))
  },
  createMilestone: (slug: string, body: { title: string; description?: string; due_on?: string }) =>
    request<Milestone>(projectAPI(slug, `/milestones`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchMilestone: (slug: string, n: number, body: { title?: string; description?: string; status?: 'open' | 'closed'; due_on?: string }) =>
    request<Milestone>(projectAPI(slug, `/milestones/${n}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  listReleases: (slug: string) =>
    request<{ items: ProjectRelease[] }>(projectAPI(slug, `/releases`)),
  getRelease: (slug: string, tag: string) =>
    request<ProjectRelease>(projectAPI(slug, `/releases/${encodeURIComponent(tag)}`)),
  createRelease: (
    slug: string,
    body: { tag_name: string; target?: string; name?: string; body?: string; draft?: boolean; prerelease?: boolean },
  ) =>
    request<ProjectRelease>(projectAPI(slug, `/releases`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateRelease: (
    slug: string,
    tag: string,
    body: { name?: string; body?: string; draft?: boolean; prerelease?: boolean },
  ) =>
    request<ProjectRelease>(projectAPI(slug, `/releases/${encodeURIComponent(tag)}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteRelease: (slug: string, tag: string) =>
    request<void>(projectAPI(slug, `/releases/${encodeURIComponent(tag)}`), { method: 'DELETE' }),
  listProjectTags: (slug: string) =>
    request<{ items: ProjectTag[] }>(projectAPI(slug, `/tags`)),
  listWorkProjects: (slug: string, opts?: { status?: 'open' | 'closed'; q?: string }) => {
    const q = new URLSearchParams()
    if (opts?.status) q.set('status', opts.status)
    if (opts?.q) q.set('q', opts.q)
    const qs = q.toString()
    return request<{ items: WorkProject[] }>(projectAPI(slug, `/work-projects${qs ? `?${qs}` : ''}`))
  },
  getWorkProject: (slug: string, n: number) =>
    request<WorkProject>(projectAPI(slug, `/work-projects/${n}`)),
  createWorkProject: (slug: string, body: { title: string; description?: string; template?: WorkProjectTemplate; columns?: string[] }) =>
    request<WorkProject>(projectAPI(slug, `/work-projects`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchWorkProject: (
    slug: string,
    n: number,
    body: {
      title?: string
      description?: string
      status?: 'open' | 'closed'
      columns?: string[]
      add_column?: string
      rename_column?: { from: string; to: string }
      remove_column?: { column: string; move_items_to?: string }
      add_view?: { id?: string; name: string; layout: WorkProjectLayout | string; filter?: string }
      remove_view?: string
      seed_roadmap_views?: boolean
      workflows?: WorkProjectWorkflow[]
    },
  ) =>
    request<WorkProject>(projectAPI(slug, `/work-projects/${n}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  listUserWorkProjects: (opts?: { status?: 'open' | 'closed'; q?: string }) => {
    const q = new URLSearchParams()
    if (opts?.status) q.set('status', opts.status)
    if (opts?.q) q.set('q', opts.q)
    const qs = q.toString()
    return request<{ items: WorkProject[] }>(`/xgit/work-projects${qs ? `?${qs}` : ''}`)
  },
  getUserWorkProject: (n: number) => request<WorkProject>(`/xgit/work-projects/${n}`),
  createUserWorkProject: (body: { title: string; description?: string; template?: WorkProjectTemplate; columns?: string[] }) =>
    request<WorkProject>('/xgit/work-projects', { method: 'POST', body: JSON.stringify(body) }),
  patchUserWorkProject: (
    n: number,
    body: {
      title?: string
      description?: string
      status?: 'open' | 'closed'
      columns?: string[]
      add_column?: string
      rename_column?: { from: string; to: string }
      remove_column?: { column: string; move_items_to?: string }
      add_view?: { id?: string; name: string; layout: WorkProjectLayout | string; filter?: string }
      remove_view?: string
      seed_roadmap_views?: boolean
      workflows?: WorkProjectWorkflow[]
    },
  ) => request<WorkProject>(`/xgit/work-projects/${n}`, { method: 'PATCH', body: JSON.stringify(body) }),
  createUserWorkItem: (n: number, body: { title: string; column?: string }) =>
    request<WorkItem>(`/xgit/work-projects/${n}/items`, { method: 'POST', body: JSON.stringify(body) }),
  patchUserWorkItem: (n: number, id: number, body: { title?: string; column?: string; position?: number }) =>
    request<WorkItem>(`/xgit/work-projects/${n}/items/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteUserWorkItem: (n: number, id: number) =>
    request<void>(`/xgit/work-projects/${n}/items/${id}`, { method: 'DELETE' }),
  deleteUserWorkProject: (n: number) => request<void>(`/xgit/work-projects/${n}`, { method: 'DELETE' }),
  createWorkItem: (slug: string, n: number, body: { title?: string; issue?: number; mr?: number; column?: string }) =>
    request<WorkItem>(projectAPI(slug, `/work-projects/${n}/items`), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  patchWorkItem: (slug: string, n: number, id: number, body: { title?: string; column?: string; position?: number }) =>
    request<WorkItem>(projectAPI(slug, `/work-projects/${n}/items/${id}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteWorkItem: (slug: string, n: number, id: number) =>
    request<void>(projectAPI(slug, `/work-projects/${n}/items/${id}`), { method: 'DELETE' }),
  putContents: (
    slug: string,
    body: { path: string; ref: string; content: string; message: string; description?: string; new_branch?: string; open_pr?: boolean },
  ) =>
    request<{ sha: string; branch: string; merge_request_number?: number }>(
      projectAPI(slug, `/contents`),
      { method: 'PUT', body: JSON.stringify(body) },
    ),
  downloadProjectArchive: (slug: string, ref?: string, format: 'zip' | 'tar.gz' = 'zip') => {
    const q = new URLSearchParams()
    if (ref) q.set('ref', ref)
    if (format && format !== 'zip') q.set('format', format)
    const qs = q.toString()
    const ext = format === 'tar.gz' ? 'tar.gz' : 'zip'
    return downloadBinary(projectAPI(slug, `/archive${qs ? `?${qs}` : ''}`), `${slug}.${ext}`)
  },
  listProjectAgents: (repo: string, filter?: string) => {
    const q = filter ? `?filter=${encodeURIComponent(filter)}` : ''
    return request<{ items: Codespace[]; mine: number; attention: number; see_all: boolean }>(
      projectAPI(repo, `/agents${q}`),
    )
  },
  listProjectAgentRuns: (repo: string, opts?: { issue?: number; status?: string }) => {
    const q = new URLSearchParams()
    if (opts?.issue) q.set('issue', String(opts.issue))
    if (opts?.status) q.set('status', opts.status)
    const qs = q.toString()
    return request<{ items: IssueAgentRun[] }>(projectAPI(repo, `/agent-runs${qs ? `?${qs}` : ''}`))
  },
  getProjectAgentRun: (repo: string, id: string) =>
    request<IssueAgentRun>(projectAPI(repo, `/agent-runs/${encodeURIComponent(id)}`)),
  retryProjectAgentRun: (repo: string, id: string) =>
    request<IssueAgentRun>(projectAPI(repo, `/agent-runs/${encodeURIComponent(id)}/retry`), { method: 'POST' }),
  listProjectSwarms: (repo: string) =>
    request<{ items: AgentSwarm[]; host_cap: number; org_cap: number }>(projectAPI(repo, '/swarms')),
  getProjectSwarm: (repo: string, id: string) => request<AgentSwarm>(projectAPI(repo, `/swarms/${encodeURIComponent(id)}`)),
  createProjectSwarm: (repo: string, body: CreateAgentSwarmInput) =>
    request<AgentSwarm>(projectAPI(repo, '/swarms'), { method: 'POST', body: JSON.stringify(body) }),
  patchProjectSwarm: (repo: string, id: string, body: PatchAgentSwarmInput) =>
    request<AgentSwarm>(projectAPI(repo, `/swarms/${encodeURIComponent(id)}`), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteProjectSwarm: (repo: string, id: string) =>
    request<void>(projectAPI(repo, `/swarms/${encodeURIComponent(id)}`), { method: 'DELETE' }),
  startProjectSwarm: (repo: string, id: string) =>
    request<AgentSwarm>(projectAPI(repo, `/swarms/${encodeURIComponent(id)}/start`), { method: 'POST' }),
  stopProjectSwarm: (repo: string, id: string) =>
    request<AgentSwarm>(projectAPI(repo, `/swarms/${encodeURIComponent(id)}/stop`), { method: 'POST' }),
  listProjectSwarmAgentEvents: (repo: string, id: string, since?: string) => {
    const q = since ? `?since=${encodeURIComponent(since)}` : ''
    return request<{ items: AgentEvent[]; cursor?: string }>(
      projectAPI(repo, `/swarms/${encodeURIComponent(id)}/agent-events${q}`),
    )
  },
  listCodespaceAgentEvents: (id: string, since?: string) => {
    const q = since ? `?since=${encodeURIComponent(since)}` : ''
    return request<{ items: AgentEvent[]; cursor?: string }>(`/xcodespaces/${encodeURIComponent(id)}/agent-events${q}`)
  },
  listCodespaces: (repo?: string) => {
    if (!repo) return request<{ items: Codespace[] }>('/xcodespaces')
    const [org, slug] = repo.split('/')
    const q = new URLSearchParams()
    if (org && slug) {
      q.set('org', org)
      q.set('slug', slug)
    }
    const qs = q.toString()
    return request<{ items: Codespace[] }>(qs ? `/xcodespaces?${qs}` : '/xcodespaces')
  },
  createCodespace: (body: { org: string; slug: string; branch?: string; kind?: 'quick' | 'remote' }) =>
    request<Codespace>('/xcodespaces', { method: 'POST', body: JSON.stringify(body) }),
  getCodespace: (id: string) => request<Codespace>(`/xcodespaces/${encodeURIComponent(id)}`),
  startCodespace: (id: string) =>
    request<Codespace>(`/xcodespaces/${encodeURIComponent(id)}/start`, { method: 'POST' }),
  stopCodespace: (id: string) =>
    request<Codespace>(`/xcodespaces/${encodeURIComponent(id)}/stop`, { method: 'POST' }),
  patchCodespaceDemo: (id: string, name: string) =>
    request<Codespace>(`/xcodespaces/${encodeURIComponent(id)}/demo`, {
      method: 'PATCH',
      body: JSON.stringify({ name }),
    }),
  deleteCodespace: (id: string) =>
    request<void>(`/xcodespaces/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listCodespaceTree: (id: string, path?: string) => {
    const q = path ? `?path=${encodeURIComponent(path)}` : ''
    return request<{ path: string; items: { name: string; path: string; type: 'tree' | 'blob'; size: number }[] }>(
      `/xcodespaces/${encodeURIComponent(id)}/tree${q}`,
    )
  },
  getCodespaceBlob: (id: string, path: string) =>
    request<{ path: string; content: string; size: number }>(
      `/xcodespaces/${encodeURIComponent(id)}/blob?path=${encodeURIComponent(path)}`,
    ),
  writeCodespaceFile: (id: string, body: { path: string; content: string }) =>
    request<{ path: string }>(`/xcodespaces/${encodeURIComponent(id)}/contents`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  commitCodespace: (id: string, body: { message: string; description?: string }) =>
    request<{ sha: string; branch: string; merge_request_number?: number }>(
      `/xcodespaces/${encodeURIComponent(id)}/commit`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  listWorkflowTemplates: (category?: string, q?: string) => {
    const params = new URLSearchParams()
    if (category) params.set('category', category)
    if (q) params.set('q', q)
    const qs = params.toString()
    return request<{ categories: WorkflowTemplateCategory[]; items: WorkflowTemplate[] }>(
      `/ci/workflow-templates${qs ? `?${qs}` : ''}`,
    )
  },
  applyWorkflowTemplate: (slug: string, templateId: string) =>
    request<{ path: string; sha?: string; branch?: string; template_id: string; unchanged?: boolean }>(
      projectAPI(slug, `/workflows`),
      { method: 'POST', body: JSON.stringify({ template_id: templateId }) },
    ),
  listCiJobs: (slug: string, workflowOrFilter?: string | CiJobsFilter, mr?: number) => {
    const filter: CiJobsFilter =
      typeof workflowOrFilter === 'string' || workflowOrFilter == null
        ? { workflow: workflowOrFilter, mr }
        : workflowOrFilter
    const q = new URLSearchParams()
    if (filter.workflow) q.set('workflow', filter.workflow)
    if (filter.mr) q.set('mr', String(filter.mr))
    if (filter.status) q.set('status', filter.status)
    if (filter.branch) q.set('branch', filter.branch)
    if (filter.event) q.set('event', filter.event)
    if (filter.page != null) q.set('page', String(filter.page))
    if (filter.per_page != null) q.set('per_page', String(filter.per_page))
    if (filter.exclude_in_progress) q.set('exclude_in_progress', '1')
    const qs = q.toString()
    return request<CiJobsPage>(projectAPI(slug, `/jobs${qs ? `?${qs}` : ''}`))
  },
  getCiJob: (slug: string, n: number) =>
    request<CiJob>(projectAPI(slug, `/jobs/${n}`)),
  getCiJobAnnotations: (slug: string, n: number) =>
    request<{ items: CiAnnotation[]; error_count: number; warning_count: number }>(
      projectAPI(slug, `/jobs/${n}/annotations`),
    ),
  getCiJobLog: (slug: string, n: number) => requestText(projectAPI(slug, `/jobs/${n}/log`)),
  getCiJobLogSince: (slug: string, n: number, since: number) =>
    request<CiLogChunk>(projectAPI(slug, `/jobs/${n}/log?since=${since}`)),
  getCiJobSteps: (slug: string, n: number, job?: string) => {
    const q = job ? `?job=${encodeURIComponent(job)}` : ''
    return request<{ items: CiLogStep[]; fail_fast?: CiFailFast }>(
      projectAPI(slug, `/jobs/${n}/steps${q}`),
    )
  },
  cancelCiJob: (slug: string, n: number) =>
    request<CiJob>(projectAPI(slug, `/jobs/${n}/cancel`), { method: 'POST' }),
  approveCiJob: (slug: string, n: number) =>
    request<CiJob>(projectAPI(slug, `/jobs/${n}/approve`), { method: 'POST' }),
  rerunCiJob: (slug: string, n: number) =>
    request<CiJob>(projectAPI(slug, `/jobs/${n}/rerun`), { method: 'POST' }),
  dispatchWorkflow: (slug: string, workflow: string, ref = 'main') =>
    request<CiJob>(projectAPI(slug, `/actions/${encodeURIComponent(workflow)}/dispatch`), {
      method: 'POST',
      body: JSON.stringify({ ref }),
    }),
  listProjectRunners: (slug: string) =>
    request<{ items: CiRunner[] }>(projectAPI(slug, `/runners`)),
  downloadCiArtifact: (slug: string, n: number) =>
    downloadBinary(projectAPI(slug, `/jobs/${n}/artifact`), `job-${n}-artifact`),

  listNetworks: () =>
    request<{ items: OverlayNetwork[]; members: NetworkMember[]; rules: NetworkRule[]; pool: string }>('/networks'),
  createNetwork: (body: { slug: string; name?: string; cidr?: string; exit?: boolean; corp_access?: boolean }) =>
    request<OverlayNetwork>('/networks', { method: 'POST', body: JSON.stringify(body) }),
  deleteNetwork: (id: number) => request<{ ok: boolean }>(`/networks/${id}`, { method: 'DELETE' }),
  addNetworkMember: (id: number, body: { subject_kind: string; subject_id: number; role?: string }) =>
    request<NetworkMember>(`/networks/${id}/members`, { method: 'POST', body: JSON.stringify(body) }),
  deleteNetworkMember: (id: number, mid: number) =>
    request<{ ok: boolean }>(`/networks/${id}/members/${mid}`, { method: 'DELETE' }),
  createNetworkRule: (body: {
    slug: string
    src_network_id: number
    dst_network_id: number
    action?: string
    proto?: string
    ports?: string
  }) => request<NetworkRule>('/networks/rules', { method: 'POST', body: JSON.stringify(body) }),
  deleteNetworkRule: (id: number) => request<{ ok: boolean }>(`/networks/rules/${id}`, { method: 'DELETE' }),

  listServers: () => request<{ items: MeshServer[]; bitlaunch: boolean; accounts: BitLaunchAccount[] }>('/servers'),
  getServer: (id: number) => request<MeshServer>(`/servers/${id}`),
  importServers: () => request<{ items: MeshServer[]; bitlaunch: boolean }>('/servers/import', { method: 'POST' }),
  registerServer: (body: {
    name?: string
    hostname: string
    ipv4: string
    role?: MeshServerRole
    labels?: string[]
    notes?: string
  }) => request<MeshServer>('/servers/register', { method: 'POST', body: JSON.stringify(body) }),
  issueEnrollToken: (id: number) =>
    request<MeshServer>(`/servers/${id}/enroll-token`, { method: 'POST' }),
  createServer: (body: {
    name?: string
    hostname: string
    host_id: number
    host_image_id: string
    size_id: string
    region_id: string
    ssh_keys?: string[]
    labels?: string[]
    role?: MeshServerRole
    account_id?: number
  }) => request<MeshServer>('/servers', { method: 'POST', body: JSON.stringify(body) }),
  updateServer: (
    id: number,
    body: { name?: string; labels?: string[]; role?: MeshServerRole; group_id?: number; notes?: string },
  ) => request<MeshServer>(`/servers/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  destroyServer: (id: number) => request<void>(`/servers/${id}`, { method: 'DELETE' }),
  rebuildServer: (id: number, hostImageId: string, imageDescription?: string) =>
    request<MeshServer>(`/servers/${id}/rebuild`, {
      method: 'POST',
      body: JSON.stringify({ host_image_id: hostImageId, image_description: imageDescription }),
    }),
  setServerAccess: (id: number, userIds: number[]) =>
    request<{ ok: boolean }>(`/servers/${id}/access`, {
      method: 'PUT',
      body: JSON.stringify({ user_ids: userIds }),
    }),
  issueRunnerToken: (id: number) =>
    request<{ runner_token: string; ci_url: string }>(`/servers/${id}/runner-token`, { method: 'POST' }),
  issueAgentToken: (id: number) =>
    request<{ agent_token: string; svc_url: string }>(`/servers/${id}/agent-token`, { method: 'POST' }),
  listServices: (project?: string) =>
    request<{ items: ManagedService[] }>(project ? `/services?project=${encodeURIComponent(project)}` : '/services'),
  getService: (slug: string) => request<ManagedService>(`/services/${encodeURIComponent(slug)}`),
  createService: (body: {
    slug: string
    kind: ServiceKind
    project_slug?: string
    host: ServiceHost
    mesh_server_id?: number
    bind: ServiceBind
    port?: number
    backends?: string[]
  }) => request<ManagedService>('/services', { method: 'POST', body: JSON.stringify(body) }),
  applyService: (slug: string) =>
    request<ManagedService>(`/services/${encodeURIComponent(slug)}/apply`, { method: 'POST' }),
  stopService: (slug: string) =>
    request<ManagedService>(`/services/${encodeURIComponent(slug)}/stop`, { method: 'POST' }),
  rotateService: (slug: string) =>
    request<ManagedService>(`/services/${encodeURIComponent(slug)}/rotate`, { method: 'POST' }),
  deleteService: (slug: string) => request<{ ok: boolean }>(`/services/${encodeURIComponent(slug)}`, { method: 'DELETE' }),
  listServiceMongoDatabases: (slug: string) =>
    request<{ items: ServiceMongoDatabase[] }>(`/services/${encodeURIComponent(slug)}/mongo/databases`),
  createServiceMongoDatabase: (slug: string, name: string) =>
    request<ServiceMongoDatabase>(`/services/${encodeURIComponent(slug)}/mongo/databases`, {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
  listServiceMongoUsers: (slug: string) =>
    request<{ items: ServiceMongoUser[] }>(`/services/${encodeURIComponent(slug)}/mongo/users`),
  createServiceMongoUser: (
    slug: string,
    body: { username: string; password: string; roles: ServiceMongoRoleGrant[] },
  ) =>
    request<ServiceMongoUser>(`/services/${encodeURIComponent(slug)}/mongo/users`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
	deleteServiceMongoUser: (slug: string, username: string) =>
    request<{ ok: boolean }>(
      `/services/${encodeURIComponent(slug)}/mongo/users/${encodeURIComponent(username)}`,
      { method: 'DELETE' },
    ),
  getServiceMongoMetrics: (slug: string) =>
    request<ServiceMongoMetrics>(`/services/${encodeURIComponent(slug)}/mongo/metrics`),
  getMyServiceMongoMetrics: (slug: string) =>
    request<ServiceMongoMetrics>(`/me/services/${encodeURIComponent(slug)}/mongo/metrics`),
  listServiceMongoBackups: (slug: string) =>
    request<{ items: { id: string; path: string }[]; root: string }>(
      `/services/${encodeURIComponent(slug)}/mongo/backups`,
    ),
  backupServiceMongo: (slug: string) =>
    request<{ id: string; path: string; created_at: string }>(
      `/services/${encodeURIComponent(slug)}/mongo/backup`,
      { method: 'POST', body: '{}' },
    ),
  restoreServiceMongo: (slug: string, body: { dry_run?: boolean; confirm?: boolean; id: string }) =>
    request<{ ok: boolean; dry_run: boolean; id: string; detail?: string }>(
      `/services/${encodeURIComponent(slug)}/mongo/restore`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  listMyServiceMongoBackups: (slug: string) =>
    request<{ items: { id: string; path: string }[]; root: string }>(
      `/me/services/${encodeURIComponent(slug)}/mongo/backups`,
    ),
  backupMyServiceMongo: (slug: string) =>
    request<{ id: string; path: string; created_at: string }>(
      `/me/services/${encodeURIComponent(slug)}/mongo/backup`,
      { method: 'POST', body: '{}' },
    ),
  restoreMyServiceMongo: (slug: string, body: { dry_run?: boolean; confirm?: boolean; id: string }) =>
    request<{ ok: boolean; dry_run: boolean; id: string; detail?: string }>(
      `/me/services/${encodeURIComponent(slug)}/mongo/restore`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  listServiceMongoCollections: (slug: string, db: string) =>
    request<{ items: ServiceMongoCollection[] }>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections`,
    ),
  findServiceMongoDocs: (
    slug: string,
    db: string,
    coll: string,
    body: { filter?: Record<string, unknown>; skip?: number; limit?: number },
  ) =>
    request<ServiceMongoFindResult>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/find`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  countServiceMongoDocs: (
    slug: string,
    db: string,
    coll: string,
    body: { filter?: Record<string, unknown> },
  ) =>
    request<{ count: number }>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/count`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  listServiceMongoIndexes: (slug: string, db: string, coll: string) =>
    request<{ items: Record<string, unknown>[] }>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/indexes`,
    ),
  insertServiceMongoDoc: (slug: string, db: string, coll: string, document: Record<string, unknown>) =>
    request<Record<string, unknown>>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/docs`,
      { method: 'POST', body: JSON.stringify({ document }) },
    ),
  replaceServiceMongoDoc: (
    slug: string,
    db: string,
    coll: string,
    id: string,
    document: Record<string, unknown>,
  ) =>
    request<Record<string, unknown>>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/docs/${encodeURIComponent(id)}`,
      { method: 'PUT', body: JSON.stringify({ document }) },
    ),
  deleteServiceMongoDoc: (slug: string, db: string, coll: string, id: string) =>
    request<Record<string, unknown>>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/docs/${encodeURIComponent(id)}`,
      { method: 'DELETE' },
    ),
  createServiceMongoIndex: (
    slug: string,
    db: string,
    coll: string,
    body: { keys: Record<string, unknown>; name?: string; unique?: boolean },
  ) =>
    request<{ name: string }>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/indexes`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  dropServiceMongoIndex: (slug: string, db: string, coll: string, name: string) =>
    request<{ ok: boolean; name: string }>(
      `/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/indexes/${encodeURIComponent(name)}`,
      { method: 'DELETE' },
    ),
  listMyServiceMongoDatabases: (slug: string) =>
    request<{ items: ServiceMongoDatabase[] }>(
      `/me/services/${encodeURIComponent(slug)}/mongo/databases`,
    ),
  listMyServiceMongoCollections: (slug: string, db: string) =>
    request<{ items: ServiceMongoCollection[] }>(
      `/me/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections`,
    ),
  findMyServiceMongoDocs: (
    slug: string,
    db: string,
    coll: string,
    body: { filter?: Record<string, unknown>; skip?: number; limit?: number },
  ) =>
    request<ServiceMongoFindResult>(
      `/me/services/${encodeURIComponent(slug)}/mongo/databases/${encodeURIComponent(db)}/collections/${encodeURIComponent(coll)}/find`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  listProjectServices: (slug: string) =>
    request<{ items: ManagedService[] }>(projectAPI(slug, `/services`)),
  listXContainers: (scope?: 'all' | 'mine') =>
    request<{ items: XContainer[] }>(scope === 'all' ? '/xcontainers?scope=all' : '/xcontainers'),
  getXContainerSettings: () => request<XContainerSettings>('/xcontainers/settings'),
  issueXContainerServiceToken: () =>
    request<{ service_token: string; chat_url: string; models_url: string }>(
      '/xcontainers/settings/service-token',
      { method: 'POST' },
    ),
  getXContainer: (name: string) => request<XContainer>(`/xcontainers/${encodeURIComponent(name)}`),
  createXContainer: (body: {
    name: string
    image?: string
    network?: 'public' | 'vpn'
    cpu_limit?: string
    mem_limit?: string
    env?: Record<string, string>
  }) => request<XContainer>('/xcontainers', { method: 'POST', body: JSON.stringify(body) }),
  startXContainer: (name: string) =>
    request<XContainer>(`/xcontainers/${encodeURIComponent(name)}/start`, { method: 'POST' }),
  stopXContainer: (name: string) =>
    request<XContainer>(`/xcontainers/${encodeURIComponent(name)}/stop`, { method: 'POST' }),
  deleteXContainer: (name: string) =>
    request<void>(`/xcontainers/${encodeURIComponent(name)}`, { method: 'DELETE' }),
  setXContainerEnv: (name: string, body: { env: Record<string, string>; mem_limit?: string }) =>
    request<XContainer>(`/xcontainers/${encodeURIComponent(name)}/env`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  addXContainerPort: (name: string, containerPort: number) =>
    request<XContainer>(`/xcontainers/${encodeURIComponent(name)}/ports`, {
      method: 'POST',
      body: JSON.stringify({ container_port: containerPort }),
    }),
  deleteXContainerPort: (name: string, containerPort: number) =>
    request<XContainer>(
      `/xcontainers/${encodeURIComponent(name)}/ports/${encodeURIComponent(String(containerPort))}`,
      { method: 'DELETE' },
    ),
  deployXContainer: (
    name: string,
    body: { org: string; slug: string; mode: 'static' | 'image'; ref?: string; env?: Record<string, string> },
  ) =>
    request<XContainer>(`/xcontainers/${encodeURIComponent(name)}/deploy`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  listServerGroups: () => request<{ items: ServerGroup[] }>('/server-groups'),
  createServerGroup: (name: string, description?: string) =>
    request<ServerGroup>('/server-groups', {
      method: 'POST',
      body: JSON.stringify({ name, description }),
    }),
  setServerGroupAccess: (id: number, userIds: number[]) =>
    request<{ ok: boolean; access_user_ids: number[] }>(`/server-groups/${id}/access`, {
      method: 'PUT',
      body: JSON.stringify({ user_ids: userIds }),
    }),
  getComputeSettings: () => request<{ accounts: BitLaunchAccount[]; bitlaunch: boolean }>('/compute/settings'),
  getXmonitorDashboard: () => request<MonitorDashboard>('/xmonitor/dashboard'),
  refreshXmonitor: () => request<MonitorDashboard>('/xmonitor/refresh', { method: 'POST' }),
  createBitLaunchAccount: (body: { name: string; email: string; token: string }) =>
    request<BitLaunchAccount>('/compute/settings/accounts', { method: 'POST', body: JSON.stringify(body) }),
  updateBitLaunchAccount: (id: number, body: { name: string; email: string; token?: string }) =>
    request<BitLaunchAccount>(`/compute/settings/accounts/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteBitLaunchAccount: (id: number) => request<void>(`/compute/settings/accounts/${id}`, { method: 'DELETE' }),
  topUpBitLaunchAccount: (id: number, body: { amount_usd: number; crypto_symbol: 'BTC' | 'LTC' | 'ETH' }) =>
    request<BitLaunchTopUp>(`/compute/settings/accounts/${id}/topup`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  listSocialPeople: (params?: PageParams) =>
    request<PageEnvelope<SocialProfile>>(withQuery('/social/people', params)),
  getSocialMe: () => request<SocialProfile>('/social/profile'),
  patchSocialMe: (body: {
    display_name?: string
    bio?: string
    avatar_url?: string
    banner_url?: string
    theme?: string
  }) => request<SocialProfile>('/social/profile', { method: 'PATCH', body: JSON.stringify(body) }),
  getSocialProfile: (username: string) => request<SocialProfile>(`/social/u/${encodeURIComponent(username)}`),
  followUser: (username: string) =>
    request<{ ok: boolean }>(`/social/follow/${encodeURIComponent(username)}`, { method: 'POST' }),
  unfollowUser: (username: string) =>
    request<{ ok: boolean }>(`/social/follow/${encodeURIComponent(username)}`, { method: 'DELETE' }),
  listSocialGroups: (params?: PageParams) =>
    request<PageEnvelope<SocialGroup>>(withQuery('/social/groups', params)),
  createSocialGroup: (name: string, description: string) =>
    request<SocialGroup>('/social/groups', {
      method: 'POST',
      body: JSON.stringify({ name, description }),
    }),
  inviteToSocialGroup: (id: number, username: string) =>
    request<{ ok: boolean }>(`/social/groups/${id}/invite`, {
      method: 'POST',
      body: JSON.stringify({ username }),
    }),
  listSocialThreads: (params?: PageParams) =>
    request<PageEnvelope<SocialThread>>(withQuery('/social/threads', params)),
  openSocialThread: (username: string) =>
    request<SocialThread>('/social/threads', {
      method: 'POST',
      body: JSON.stringify({ username }),
    }),
  listSocialMessages: (kind: string, id: number, params?: PageParams) =>
    request<PageEnvelope<SocialMessage>>(withQuery(`/social/threads/${kind}/${id}/messages`, params)),
  postSocialMessage: (kind: string, id: number, body: string) =>
    request<SocialMessage>(`/social/threads/${kind}/${id}/messages`, {
      method: 'POST',
      body: JSON.stringify({ body }),
    }),
  listSocialFeed: (params?: PageParams) => request<PageEnvelope<SocialPost>>(withQuery('/social/feed', params)),
  listSocialUserPosts: (username: string, params?: PageParams) =>
    request<PageEnvelope<SocialPost>>(withQuery(`/social/u/${encodeURIComponent(username)}/posts`, params)),
  createSocialPost: (body: string, projectSlug?: string) =>
    request<SocialPost>('/social/posts', {
      method: 'POST',
      body: JSON.stringify({ body, project_slug: projectSlug || undefined }),
    }),
  deleteSocialPost: (id: number) => request<void>(`/social/posts/${id}`, { method: 'DELETE' }),
  starSocialPost: (id: number) =>
    request<{ starred: boolean; stars: number; post_id: number }>(`/social/posts/${id}/star`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),
  listSocialComments: (id: number, params?: PageParams) =>
    request<PageEnvelope<SocialPostComment>>(withQuery(`/social/posts/${id}/comments`, params)),
  createSocialComment: (id: number, body: string) =>
    request<SocialPostComment>(`/social/posts/${id}/comments`, {
      method: 'POST',
      body: JSON.stringify({ body }),
    }),
  repostSocialPost: (id: number) =>
    request<{ reposted: boolean; reposts: number; post_id: number }>(`/social/posts/${id}/repost`, {
      method: 'POST',
      body: JSON.stringify({}),
    }),
  listSocialStories: () => request<{ items: SocialStoryAuthor[] }>('/social/stories'),
  createSocialStory: (body: string, extra?: { kind?: string; attachment_id?: number }) =>
    request<SocialStoryItem>('/social/stories', {
      method: 'POST',
      body: JSON.stringify({ body, kind: extra?.kind ?? 'text', attachment_id: extra?.attachment_id }),
    }),
  viewSocialStory: (id: number) =>
    request<{ ok: boolean }>(`/social/stories/${id}/view`, { method: 'POST', body: JSON.stringify({}) }),
  uploadSocialAttachment: (file: File) => uploadSocialAttachment(file),
  fetchSocialAttachment: (id: number) => fetchSocialAttachment(id),

  listXVDIWorkspaces: (opts?: { scope?: 'all' }) =>
    request<{ items: XVDIWorkspace[] }>(
      opts?.scope === 'all' ? '/v1/xvdi/workspaces?scope=all' : '/v1/xvdi/workspaces',
    ),
  getXVDIWorkspace: (id: number) => request<XVDIWorkspace>('/v1/xvdi/workspaces/' + id),
  createXVDIWorkspace: (body: {
    name: string
    image_id?: string
    plan_name?: string
    owner_user_id?: number
  }) =>
    request<XVDIWorkspace>('/v1/xvdi/workspaces', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  startXVDIWorkspace: (id: number) =>
    request<XVDIWorkspace>('/v1/xvdi/workspaces/' + id + '/start', { method: 'POST' }),
  stopXVDIWorkspace: (id: number) =>
    request<XVDIWorkspace>('/v1/xvdi/workspaces/' + id + '/stop', { method: 'POST' }),
  rebootXVDIWorkspace: (id: number) =>
    request<XVDIWorkspace>('/v1/xvdi/workspaces/' + id + '/reboot', { method: 'POST' }),
  terminateXVDIWorkspace: (id: number) =>
    request<XVDIWorkspace>('/v1/xvdi/workspaces/' + id, { method: 'DELETE' }),
  connectXVDIWorkspace: (id: number) =>
    request<XVDIConnectInfo>('/v1/xvdi/workspaces/' + id + '/connect'),

  listXEC2Plans: () => request<XEC2PlansResponse>('/v1/xec2/plans'),
  listXEC2Images: () => request<{ items: XEC2Image[] }>('/v1/xec2/images'),
  listXEC2Instances: (opts?: { scope?: 'all' }) =>
    request<{ items: XEC2Instance[] }>(
      opts?.scope === 'all' ? '/v1/xec2/instances?scope=all' : '/v1/xec2/instances',
    ),
  getXEC2Instance: (id: number) => request<XEC2Instance>('/v1/xec2/instances/' + id),
  getXEC2Metadata: (id: number) => request<XEC2Metadata>('/v1/xec2/instances/' + id + '/metadata'),
  getXEC2Console: (id: number) =>
    request<{
      instance_id: number
      name: string
      status: string
      serial: boolean
      serial_ws_path: string
      vnc_ws_path: string
      has_key_pair: boolean
      ssh_user?: string
      hint?: string
      vnc?: { available: boolean; listen?: string; display?: string; note?: string }
    }>('/v1/xec2/instances/' + id + '/console'),
  replaceXEC2Key: (id: number, body: { ssh_key_id: number; stop_if_running?: boolean }) =>
    request<{
      instance: XEC2Instance
      ssh_user: string
      injected: boolean
      started: boolean
    }>('/v1/xec2/instances/' + id + '/replace-key', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  setXEC2WindowsPassword: (
    id: number,
    body: { password?: string; generate?: boolean; stop_if_running?: boolean; start_after?: boolean },
  ) =>
    request<{
      instance: XEC2Instance
      password: string
      hint: string
      started: boolean
    }>('/v1/xec2/instances/' + id + '/windows-password', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  createXEC2Instance: (body: {
    name: string
    plan_name: string
    os_type: string
    hostname?: string
    image_id?: string
    user_data?: string
    ssh_key_id?: number
    security_group_id?: number
    disk_gb?: number
    tags?: Record<string, string>
  }) =>
    request<XEC2Instance>('/v1/xec2/instances', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  startXEC2Instance: (id: number) =>
    request<XEC2Instance>('/v1/xec2/instances/' + id + '/start', { method: 'POST' }),
  stopXEC2Instance: (id: number) =>
    request<XEC2Instance>('/v1/xec2/instances/' + id + '/stop', { method: 'POST' }),
  rebootXEC2Instance: (id: number) =>
    request<XEC2Instance>('/v1/xec2/instances/' + id + '/reboot', { method: 'POST' }),
  terminateXEC2Instance: (id: number) =>
    request<XEC2Instance>('/v1/xec2/instances/' + id, { method: 'DELETE' }),
  attachXEC2Domain: (id: number, body: { domain: string; visibility: string }) =>
    request<XEC2Instance>('/v1/xec2/instances/' + id + '/domains/attach', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  detachXEC2Domain: (id: number, domain: string) =>
    request<XEC2Instance>('/v1/xec2/instances/' + id + '/domains/detach', {
      method: 'POST',
      body: JSON.stringify({ domain }),
    }),
  listXEC2SecurityGroups: () => request<{ items: XEC2SecurityGroup[] }>('/v1/xec2/security-groups'),
  createXEC2SecurityGroup: (body: { name: string; description?: string }) =>
    request<XEC2SecurityGroup>('/v1/xec2/security-groups', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  addXEC2SecurityRule: (
    sgId: number,
    body: { direction: string; protocol: string; port_range: string; cidr: string; action?: string },
  ) => {
    const ports = parseXEC2PortRange(body.port_range)
    return request<XEC2SecurityRule>('/v1/xec2/security-groups/' + sgId + '/rules', {
      method: 'POST',
      body: JSON.stringify({
        direction: body.direction,
        protocol: body.protocol,
        cidr: body.cidr,
        description: body.action,
        ...ports,
      }),
    })
  },
  listXEC2KeyPairs: () => request<{ items: XEC2KeyPair[] }>('/v1/xec2/key-pairs'),
  createXEC2KeyPair: (body: {
    name: string
    public_key?: string
    key_type?: 'rsa' | 'ed25519'
    format?: 'pem' | 'ppk'
  }) =>
    request<
      XEC2KeyPair & {
        private_key?: string
        private_key_format?: string
        private_key_file_ext?: string
      }
    >('/v1/xec2/key-pairs', {
      method: 'POST',
      body: JSON.stringify(body),
    }),

  listServiceAccounts: (params?: PageParams) =>
    request<PageEnvelope<ServiceAccount>>(withQuery('/v1/service-accounts', params)),
  createServiceAccount: (body: { name: string; forge_username?: string; client_id?: number }) =>
    request<ServiceAccount>('/v1/service-accounts', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  disableServiceAccount: (id: string) =>
    request<{ ok: boolean }>(`/v1/service-accounts/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listServiceAccountKeys: (saId: string) =>
    request<{ items: ServiceAccountAPIKey[] }>(
      `/v1/service-accounts/${encodeURIComponent(saId)}/keys`,
    ),
  createServiceAccountKey: (saId: string, body: { scopes?: string[]; expires_at?: string }) =>
    request<ServiceAccountAPIKeySecret>(`/v1/service-accounts/${encodeURIComponent(saId)}/keys`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  rotateServiceAccountKey: (saId: string, keyId: string, body?: { expires_at?: string }) =>
    request<ServiceAccountAPIKeySecret>(
      `/v1/service-accounts/${encodeURIComponent(saId)}/keys/${encodeURIComponent(keyId)}/rotate`,
      {
        method: 'POST',
        body: JSON.stringify(body ?? {}),
      },
    ),
  revokeServiceAccountKey: (saId: string, keyId: string) =>
    request<{ ok: boolean }>(
      `/v1/service-accounts/${encodeURIComponent(saId)}/keys/${encodeURIComponent(keyId)}`,
      { method: 'DELETE' },
    ),

  listDriver: (root: DriverRoot, path = '') => {
    const sp = new URLSearchParams({ root })
    if (path) sp.set('path', path)
    return request<DriverList>(`/driver/ls?${sp}`)
  },
  mkdirDriver: (root: DriverRoot, path: string, name: string) =>
    request<{ ok: boolean }>('/driver/mkdir', {
      method: 'POST',
      body: JSON.stringify({ root, path, name }),
    }),
  uploadDriver: (root: DriverRoot, path: string, file: File) => uploadDriverFile(root, path, file),
  downloadDriver: (root: DriverRoot, path: string, filename: string) => downloadDriverFile(root, path, filename),
  fetchDriverBlob: (root: DriverRoot, path: string, inline = false) => fetchDriverBlob(root, path, inline),
  writeDriver: (root: DriverRoot, path: string, content: string) =>
    request<{ ok: boolean }>('/driver/write', { method: 'PUT', body: JSON.stringify({ root, path, content }) }),
  extractDriver: (root: DriverRoot, path: string) =>
    request<{ ok: boolean; path: string }>('/driver/extract', { method: 'POST', body: JSON.stringify({ root, path }) }),
  rmDriver: (root: DriverRoot, path: string) =>
    request<void>('/driver/rm', { method: 'DELETE', body: JSON.stringify({ root, path }) }),
}
