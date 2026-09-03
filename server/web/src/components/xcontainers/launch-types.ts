/** Payload for POST /me/xcontainers — shared by launch page and legacy dialog. */
export type LaunchContainerPayload = {
  name: string
  image?: string
  network?: 'public' | 'vpn'
  cpu_limit?: string
  mem_limit?: string
  env?: Record<string, string>
}

export type LaunchSummaryLine = {
  label: string
  value?: string
  muted?: boolean
}
