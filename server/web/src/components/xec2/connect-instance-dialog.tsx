import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import type { XEC2Image, XEC2Instance, XEC2KeyPair } from '@/lib/api'
import { CopyInline } from './copy-inline'
import { XEC2StatusBadge } from './status-badge'
import {
  buildSshCommand,
  formatInstanceId,
  instancePrivateIp,
  instancePublicDns,
  instancePublicIp,
  isRouterOSInstance,
  isWindowsOs,
  resolveConnectHost,
  routerOSWinboxTarget,
  sshUserForInstance,
} from './helpers'

/**
 * Toolbar Connect dialog (AWS-like chrome).
 * Deep serial/VNC lives in Connect PR #195 — this shell only exposes endpoints + SSH hint.
 */
export function ConnectInstanceDialog({
  open,
  onOpenChange,
  instance,
  images,
  keys,
  onOpenConnectTab,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  instance: XEC2Instance | null
  images: XEC2Image[]
  keys: XEC2KeyPair[]
  /** Opens the details pane Connect tab for SSH/RDP steps. */
  onOpenConnectTab?: () => void
}) {
  if (!instance) return null

  const iid = formatInstanceId(instance.id)
  const privateIp = instancePrivateIp(instance)
  const publicIp = instancePublicIp(instance)
  const publicDns = instancePublicDns(instance)
  const connect = resolveConnectHost(instance)
  const windows = isWindowsOs(instance.os_type)
  const routeros = isRouterOSInstance(instance)
  const winboxTarget = routerOSWinboxTarget(instance)
  const key = keys.find((k) => k.id === instance.ssh_key_id)
  const user = sshUserForInstance(instance, images)
  const sshCmd = buildSshCommand({
    keyName: key?.name,
    user,
    host: connect.host || privateIp,
  })

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg" showCloseButton>
        <DialogHeader>
          <DialogTitle>Connect to instance</DialogTitle>
          <DialogDescription asChild>
            <div className="flex flex-wrap items-center gap-2 text-sm">
              <span className="font-mono text-foreground">{iid}</span>
              <span className="text-muted-foreground">({instance.name})</span>
              <XEC2StatusBadge status={instance.status} message={instance.status_message} />
            </div>
          </DialogDescription>
        </DialogHeader>

        <dl className="grid gap-3 text-sm">
          <div className="space-y-0.5">
            <dt className="text-xs text-muted-foreground">Public IPv4 / DNS</dt>
            <dd>
              <CopyInline value={publicIp || publicDns} label="Public endpoint" />
            </dd>
          </div>
          <div className="space-y-0.5">
            <dt className="text-xs text-muted-foreground">Private IP / VPN domain</dt>
            <dd className="flex flex-col gap-1">
              <CopyInline value={privateIp} label="Private IP" />
              <CopyInline value={instance.vpn_domain || ''} label="VPN domain" />
            </dd>
          </div>
          <div className="space-y-0.5">
            <dt className="text-xs text-muted-foreground">
              {windows ? 'RDP host' : routeros ? 'Winbox' : 'SSH hint'}
            </dt>
            <dd>
              {windows ? (
                <CopyInline
                  value={connect.host ? `${connect.host}:3389` : ''}
                  label="RDP host"
                />
              ) : routeros ? (
                <CopyInline value={winboxTarget} label="Winbox target" />
              ) : (
                <CopyInline value={sshCmd} label="SSH command" />
              )}
            </dd>
          </div>
        </dl>

        <p className="text-xs text-muted-foreground">
          Para serial console, inject de chave SSH ou passos RDP completos, use a tab{' '}
          <strong className="text-foreground">Connect</strong> no painel de detalhes.
        </p>

        <DialogFooter>
          {onOpenConnectTab ? (
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                onOpenConnectTab()
                onOpenChange(false)
              }}
            >
              Open Connect tab
            </Button>
          ) : null}
          <Button type="button" onClick={() => onOpenChange(false)}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
