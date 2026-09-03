import { useEffect, useMemo, useState } from 'react'
import { Download, X } from 'lucide-react'
import { toast } from 'sonner'
import {
  api,
  type XEC2Image,
  type XEC2Instance,
  type XEC2KeyPair,
  type XEC2Metadata,
  type XEC2SecurityGroup,
} from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { XMONITOR_CORP_ORIGIN } from '@/lib/product-host'
import { CopyInline } from './copy-inline'
import { StatusCheckLabel } from './status-check'
import { XEC2StatusBadge } from './status-badge'
import { SerialConsolePanel } from './serial-console-panel'
import {
  buildSshCommand,
  downloadRdpFile,
  formatInstanceId,
  formatVolumeId,
  instanceAvailabilityZone,
  instancePrivateIp,
  instancePublicDns,
  instancePublicIp,
  isRouterOSInstance,
  isWindowsOs,
  osLabel,
  routerOSWinboxTarget,
  resolveConnectHost,
  sshUserForInstance,
  statusCheckTone,
} from './helpers'

function SummaryField({
  label,
  children,
}: {
  label: string
  children: React.ReactNode
}) {
  return (
    <div className="min-w-0 space-y-0.5">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm">{children}</dd>
    </div>
  )
}

export function InstanceDetailsPanel({
  instance,
  images,
  keys,
  securityGroups,
  canManage,
  onClose,
  onReload,
  busy,
  setBusy,
  initialTab = 'details',
}: {
  instance: XEC2Instance
  images: XEC2Image[]
  keys: XEC2KeyPair[]
  securityGroups: XEC2SecurityGroup[]
  canManage: boolean
  onClose: () => void
  onReload: () => void | Promise<void>
  busy: string
  setBusy: (v: string) => void
  initialTab?: string
}) {
  const [tab, setTab] = useState(initialTab)
  const [meta, setMeta] = useState<XEC2Metadata | null>(null)
  const [metaError, setMetaError] = useState('')
  const [domain, setDomain] = useState('')
  const [visibility, setVisibility] = useState('vpn')
  const [connectMethod, setConnectMethod] = useState<'serial' | 'ssh' | 'replace'>('serial')
  const [serialOpen, setSerialOpen] = useState(false)
  const [replaceKeyId, setReplaceKeyId] = useState('')
  const [consoleHint, setConsoleHint] = useState('')
  const [monitorRange, setMonitorRange] = useState('3h')

  const iid = formatInstanceId(instance.id)
  const privateIp = instancePrivateIp(instance)
  const publicIp = instancePublicIp(instance)
  const publicDns = instancePublicDns(instance)
  const connect = resolveConnectHost(instance)
  const host = connect.host
  const windows = isWindowsOs(instance.os_type)
  const routeros = isRouterOSInstance(instance)
  const winboxTarget = routerOSWinboxTarget(instance)
  const key = keys.find((k) => k.id === instance.ssh_key_id)
  const hasKey = !!key
  const user = sshUserForInstance(instance, images)
  const sshCmd = buildSshCommand({ keyName: key?.name, user, host: host || privateIp })

  useEffect(() => {
    setTab(initialTab)
  }, [instance.id, initialTab])

  useEffect(() => {
    // Prefer serial when no private key (AWS-like recovery path).
    setConnectMethod(routeros ? 'serial' : hasKey || windows ? 'ssh' : 'serial')
    setSerialOpen(false)
    setReplaceKeyId(keys[0] ? String(keys[0].id) : '')
    setConsoleHint('')
  }, [instance.id, hasKey, windows, routeros, keys])

  useEffect(() => {
    let cancelled = false
    if (tab !== 'connect') return
    void (async () => {
      try {
        const info = await api.getXEC2Console(instance.id)
        if (!cancelled) setConsoleHint(info.hint || info.vnc?.note || '')
      } catch {
        if (!cancelled) setConsoleHint('')
      }
    })()
    return () => {
      cancelled = true
    }
  }, [tab, instance.id])

  useEffect(() => {
    let cancelled = false
    if (tab !== 'status' && tab !== 'monitoring') return
    setMetaError('')
    void (async () => {
      try {
        const data = await api.getXEC2Metadata(instance.id)
        if (!cancelled) setMeta(data)
      } catch (err) {
        if (!cancelled) setMetaError(err instanceof Error ? err.message : String(err))
      }
    })()
    return () => {
      cancelled = true
    }
  }, [tab, instance.id])

  const relatedSgs = useMemo(() => {
    // Tenant SGs — show all until instance↔SG binding exists in API
    return securityGroups
  }, [securityGroups])

  async function attachDomain() {
    if (!domain.trim()) return
    setBusy('domain-attach')
    try {
      await api.attachXEC2Domain(instance.id, { domain: domain.trim(), visibility })
      toast.success('Domínio anexado')
      setDomain('')
      await onReload()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Falha ao anexar')
    } finally {
      setBusy('')
    }
  }

  async function detachDomain(d: string) {
    setBusy('domain-detach')
    try {
      await api.detachXEC2Domain(instance.id, d)
      toast.success('Domínio desanexado')
      await onReload()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Falha ao desanexar')
    } finally {
      setBusy('')
    }
  }

  async function injectKey() {
    const id = Number(replaceKeyId)
    if (!id) {
      toast.error('Seleccione um key pair')
      return
    }
    setBusy('replace-key')
    try {
      const res = await api.replaceXEC2Key(instance.id, {
        ssh_key_id: id,
        stop_if_running: instance.status === 'running',
      })
      toast.success(
        res.started
          ? `Chave injectada e instância a arrancar (user ${res.ssh_user})`
          : `Chave injectada (user ${res.ssh_user}) — Start quando quiser SSH`,
      )
      await onReload()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Falha ao injectar chave')
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="flex flex-col border-t border-border/80 bg-muted/20">
      <div className="flex items-center justify-between gap-3 border-b border-border/60 px-4 py-2">
        <h2 className="truncate font-mono text-sm">
          Instance: <span className="text-primary">{iid}</span>
          <span className="text-muted-foreground"> ({instance.name})</span>
        </h2>
        <Button type="button" variant="ghost" size="icon-xs" onClick={onClose} title="Fechar">
          <X className="size-4" />
        </Button>
      </div>

      <Tabs value={tab} onValueChange={setTab} className="gap-0">
        <div className="overflow-x-auto border-b border-border/60 px-2">
          <TabsList variant="line" className="h-9 w-max min-w-full justify-start rounded-none bg-transparent p-0">
            {(
              [
                ['details', 'Details'],
                ['connect', 'Connect'],
                ['security', 'Security'],
                ['networking', 'Networking'],
                ['storage', 'Storage'],
                ['status', 'Status checks'],
                ['monitoring', 'Monitoring'],
                ['tags', 'Tags'],
              ] as const
            ).map(([value, label]) => (
              <TabsTrigger
                key={value}
                value={value}
                className="rounded-none data-[state=active]:text-[#ff9900] data-[state=active]:after:bg-[#ff9900]"
              >
                {label}
              </TabsTrigger>
            ))}
          </TabsList>
        </div>

        <div className="max-h-[min(42vh,420px)] overflow-y-auto p-4">
          <TabsContent value="details" className="mt-0">
            <p className="mb-3 text-xs font-medium uppercase tracking-wide text-muted-foreground">
              Instance summary
            </p>
            <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <SummaryField label="Instance ID">
                <CopyInline value={iid} label="Instance ID" />
              </SummaryField>
              <SummaryField label="Public IPv4 address">
                <CopyInline
                  value={publicIp}
                  label="Public IPv4"
                  href={publicIp ? `https://${publicIp}` : undefined}
                />
              </SummaryField>
              <SummaryField label="Private IPv4 addresses">
                <CopyInline value={privateIp} label="Private IP" />
              </SummaryField>
              <SummaryField label="Instance state">
                <XEC2StatusBadge status={instance.status} message={instance.status_message} />
              </SummaryField>
              <SummaryField label="Public IPv4 DNS">
                <CopyInline
                  value={publicDns}
                  label="Public DNS"
                  href={publicDns ? `https://${publicDns}` : undefined}
                />
              </SummaryField>
              <SummaryField label="Private IP DNS name">
                <CopyInline value={instance.vpn_domain || ''} label="VPN DNS" />
              </SummaryField>
              <SummaryField label="Instance type">
                <span className="font-mono text-xs">
                  {instance.plan_name}
                  {instance.vcpu != null || instance.memory_mb != null || instance.disk_gb != null
                    ? ` · ${instance.vcpu ?? '—'} vCPU / ${instance.memory_mb ?? '—'} MB / ${instance.disk_gb ?? '—'} GB`
                    : ''}
                </span>
              </SummaryField>
              <SummaryField label="Hostname">
                <CopyInline value={instance.hostname || ''} label="Hostname" />
              </SummaryField>
              <SummaryField label="Launch time">
                <span className="font-mono text-xs">{instance.created_at || '—'}</span>
              </SummaryField>
              <SummaryField label="Key pair name">
                <span className="font-mono text-xs">{key?.name || '—'}</span>
              </SummaryField>
              <SummaryField label="AMI / OS">
                <span className="text-sm">{osLabel(instance, images)}</span>
              </SummaryField>
              <SummaryField label="VPN Domain">
                <CopyInline value={instance.vpn_domain || ''} label="VPN Domain" />
              </SummaryField>
              <SummaryField label="Availability Zone">
                <span className="font-mono text-xs">{instanceAvailabilityZone(instance)}</span>
              </SummaryField>
            </dl>
          </TabsContent>

          <TabsContent value="connect" className="mt-0 space-y-4">
            <div>
              <h3 className="text-sm font-semibold">Connect to instance</h3>
              <p className="mt-1 text-xs text-muted-foreground">
                {iid} · {instance.name} ·{' '}
                <XEC2StatusBadge status={instance.status} message={instance.status_message} />
              </p>
              {!hasKey && !windows && !routeros ? (
                <p className="mt-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                  Key pair name = — — sem private key. Use <strong>Serial console</strong> ou{' '}
                  <strong>Replace / inject SSH public key</strong>.
                </p>
              ) : null}
              {routeros ? (
                <p className="mt-2 rounded-md border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-xs text-sky-100">
                  RouterOS CHR — Winbox (8291 via VPN) ou consola serial. Login: <code>admin</code> / password vazia no primeiro boot.
                  {winboxTarget ? <> Winbox: <CopyInline value={winboxTarget} label="Winbox" className="text-foreground" /></> : null}
                </p>
              ) : null}
              {consoleHint ? <p className="mt-2 text-xs text-muted-foreground">{consoleHint}</p> : null}
            </div>

            {!windows && !routeros ? (
              <fieldset className="space-y-2">
                <legend className="sr-only">Connection method</legend>
                {(
                  [
                    ['serial', 'EC2 Instance Connect — Serial console (recomendado sem chave)'],
                    ['ssh', 'SSH client (requer private key)'],
                    ['replace', 'Replace / inject SSH public key'],
                  ] as const
                ).map(([value, label]) => (
                  <label key={value} className="flex cursor-pointer items-start gap-2 text-sm">
                    <input
                      type="radio"
                      className="mt-1"
                      name="xec2-connect-method"
                      checked={connectMethod === value}
                      onChange={() => setConnectMethod(value)}
                    />
                    <span>{label}</span>
                  </label>
                ))}
              </fieldset>
            ) : null}

            {routeros ? (
              <div className="space-y-3">
                <h3 className="text-sm font-semibold">Connect to RouterOS</h3>
                <p className="text-sm text-muted-foreground">Winbox: <CopyInline value={winboxTarget} label="Winbox" className="text-foreground" /> — porta 8291, só VPN. Login admin, password vazia no 1.º boot.</p>
                <Button type="button" className="bg-[#ff9900] text-black hover:bg-[#e88b00]" disabled={instance.status !== 'running' || !canManage} onClick={() => setSerialOpen(true)}>Open serial console</Button>
                <SerialConsolePanel instanceId={instance.id} instanceName={instance.name} open={serialOpen} onClose={() => setSerialOpen(false)} />
              </div>
            ) : null}

            {!routeros && (windows || connectMethod === 'ssh') ? (
              windows ? (
                <div className="space-y-3">
                  <h3 className="text-sm font-semibold">Connect to your instance using Remote Desktop (RDP)</h3>
                  <ol className="list-decimal space-y-3 pl-5 text-sm text-muted-foreground">
                    <li>
                      Host address:{' '}
                      <CopyInline value={host ? `${host}:3389` : ''} label="RDP host" className="text-foreground" />
                      {host ? (
                        <p className="mt-1 text-xs text-muted-foreground">
                          Fonte: <span className="font-mono text-foreground">{connect.source}</span> — {connect.reason}
                        </p>
                      ) : null}
                      {connect.warning ? (
                        <p className="mt-1 text-xs text-amber-400">{connect.warning}</p>
                      ) : null}
                    </li>
                    <li>
                      Username:{' '}
                      <CopyInline value="Administrator" label="Username" className="text-foreground" />
                    </li>
                    <li>Download and open the Remote Desktop file, then enter the Administrator password when prompted.</li>
                  </ol>
                  <Button
                    type="button"
                    className="bg-[#ff9900] text-black hover:bg-[#e88b00]"
                    disabled={!host}
                    onClick={() => {
                      if (!host) return
                      downloadRdpFile(instance.name || iid, host)
                      toast.success('Ficheiro .rdp descarregado')
                    }}
                  >
                    <Download className="size-4" />
                    Download Remote Desktop file
                  </Button>
                </div>
              ) : (
                <div className="space-y-3">
                  <h3 className="text-sm font-semibold">Connect to your instance using SSH</h3>
                  {!hasKey ? (
                    <p className="text-xs text-amber-400">
                      Sem key pair associada — o comando abaixo assume um ficheiro `.pem` que pode não existir.
                      Prefira Serial ou Inject key.
                    </p>
                  ) : null}
                  <ol className="list-decimal space-y-3 pl-5 text-sm text-muted-foreground">
                    <li>
                      Host:{' '}
                      <CopyInline value={host} label="SSH host" className="text-foreground" />
                      {host ? (
                        <p className="mt-1 text-xs text-muted-foreground">
                          Fonte: <span className="font-mono text-foreground">{connect.source}</span> — {connect.reason}
                        </p>
                      ) : null}
                      {connect.warning ? (
                        <p className="mt-1 text-xs text-amber-400">{connect.warning}</p>
                      ) : null}
                    </li>
                    <li>
                      Locate your private key file (for example{' '}
                      <code className="text-foreground">~/.ssh/{key?.name || 'key'}.pem</code>).
                    </li>
                    <li>
                      Run{' '}
                      <CopyInline
                        value={`chmod 400 ~/.ssh/${key?.name || 'key'}.pem`}
                        label="chmod"
                        className="text-foreground"
                      />
                    </li>
                    <li>
                      Connect with:
                      <div className="mt-1">
                        <CopyInline value={sshCmd} label="SSH command" className="text-foreground" />
                      </div>
                    </li>
                    <li>
                      Via VPN overlay, prefer the <code className="text-foreground">*.corp</code> domain (
                      <CopyInline
                        value={instance.vpn_domain || ''}
                        label="VPN domain"
                        className="text-foreground"
                      />
                      ).
                    </li>
                  </ol>
                </div>
              )
            ) : null}

            {!routeros && !windows && connectMethod === 'serial' ? (
              <div className="space-y-3">
                <p className="text-sm text-muted-foreground">
                  Serial console via WebSocket no portal (virsh console no host). Requer XVPN ligada e acesso ao
                  portal *.corp — VNC/serial nunca em eth0.
                </p>
                <Button
                  type="button"
                  className="bg-[#ff9900] text-black hover:bg-[#e88b00]"
                  disabled={instance.status !== 'running' || !canManage}
                  onClick={() => setSerialOpen(true)}
                >
                  Open serial console
                </Button>
                <SerialConsolePanel
                  instanceId={instance.id}
                  instanceName={instance.name}
                  open={serialOpen}
                  onClose={() => setSerialOpen(false)}
                />
              </div>
            ) : null}

            {!routeros && !windows && connectMethod === 'replace' ? (
              <div className="space-y-3">
                <p className="text-sm text-muted-foreground">
                  Associa um key pair e injecta a <em>public</em> key no disco da instância (clone COW se ainda
                  usar AMI partilhada). Se Running, a VM é stop→inject→start. Depois:{' '}
                  <code className="text-foreground">ssh -i ~/.ssh/&lt;key&gt;.pem {user}@{host || privateIp || '…'}</code>
                </p>
                {keys.length === 0 ? (
                  <p className="text-sm text-amber-400">
                    Nenhum key pair no tenant — crie em Key pairs (importe a public key OpenSSH).
                  </p>
                ) : (
                  <div className="flex flex-wrap items-end gap-2">
                    <div className="min-w-[200px] flex-1 space-y-1">
                      <Label htmlFor="xec2-replace-key">Key pair</Label>
                      <select
                        id="xec2-replace-key"
                        className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                        value={replaceKeyId}
                        onChange={(e) => setReplaceKeyId(e.target.value)}
                      >
                        {keys.map((k) => (
                          <option key={k.id} value={k.id}>
                            {k.name}
                          </option>
                        ))}
                      </select>
                    </div>
                    <Button
                      type="button"
                      disabled={!!busy || !canManage || !replaceKeyId}
                      onClick={() => void injectKey()}
                    >
                      {busy === 'replace-key' ? '…' : 'Inject into instance'}
                    </Button>
                  </div>
                )}
              </div>
            ) : null}
          </TabsContent>

          <TabsContent value="security" className="mt-0 space-y-3">
            <p className="text-sm text-muted-foreground">
              Security groups e portas típicas: SSH <span className="font-mono">22</span>, RDP{' '}
              <span className="font-mono">3389</span>, HTTP/HTTPS <span className="font-mono">80/443</span>. Firewall da
              VM segue default-deny no host.
            </p>
            {relatedSgs.length === 0 ? (
              <p className="text-sm text-muted-foreground">Nenhum security group no tenant.</p>
            ) : (
              relatedSgs.map((sg) => (
                <div key={sg.id} className="rounded-lg border border-white/10 p-3">
                  <p className="font-mono text-sm">{sg.name}</p>
                  {sg.description ? <p className="text-xs text-muted-foreground">{sg.description}</p> : null}
                  {(sg.rules ?? []).length === 0 ? (
                    <p className="mt-2 text-xs text-muted-foreground">Sem regras (default-deny).</p>
                  ) : (
                    <ul className="mt-2 space-y-1 font-mono text-xs text-muted-foreground">
                      {(sg.rules ?? []).map((r) => (
                        <li key={r.id}>
                          {r.direction}/{r.protocol}{' '}
                          {r.port_range ||
                            (r.port_range_min != null
                              ? r.port_range_max && r.port_range_max !== r.port_range_min
                                ? `${r.port_range_min}-${r.port_range_max}`
                                : String(r.port_range_min)
                              : '—')}{' '}
                          {r.cidr} {r.action || ''}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              ))
            )}
          </TabsContent>

          <TabsContent value="networking" className="mt-0 space-y-4">
            <dl className="grid gap-3 sm:grid-cols-2">
              <SummaryField label="Primary private IPv4">
                <CopyInline value={privateIp} label="Private IP" />
              </SummaryField>
              <SummaryField label="MAC">
                <CopyInline value={instance.mac_address || ''} label="MAC" />
              </SummaryField>
              <SummaryField label="Public domain (XDNS)">
                <CopyInline value={publicDns} label="Public domain" />
              </SummaryField>
              <SummaryField label="VPN domain (*.corp)">
                <CopyInline value={instance.vpn_domain || ''} label="VPN domain" />
              </SummaryField>
            </dl>

            {canManage ? (
              <div className="space-y-3 rounded-lg border border-white/10 p-3">
                <p className="text-sm font-medium">Attach domain (XDNS)</p>
                <div className="grid gap-2 sm:grid-cols-3">
                  <div className="space-y-1 sm:col-span-2">
                    <Label htmlFor="xec2-attach-dom">Domain</Label>
                    <Input
                      id="xec2-attach-dom"
                      value={domain}
                      onChange={(e) => setDomain(e.target.value)}
                      placeholder="app.exemplo.com ou vm.corp.ihuull.com"
                    />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="xec2-attach-vis">Visibility</Label>
                    <select
                      id="xec2-attach-vis"
                      className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                      value={visibility}
                      onChange={(e) => setVisibility(e.target.value)}
                    >
                      <option value="vpn">vpn</option>
                      <option value="public">public</option>
                    </select>
                  </div>
                </div>
                <Button
                  type="button"
                  size="sm"
                  disabled={!!busy || !domain.trim()}
                  onClick={() => void attachDomain()}
                >
                  {busy === 'domain-attach' ? '…' : 'Attach'}
                </Button>
                <div className="flex flex-wrap gap-2">
                  {instance.public_domain ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={!!busy}
                      onClick={() => void detachDomain(instance.public_domain!)}
                    >
                      Detach public ({instance.public_domain})
                    </Button>
                  ) : null}
                  {instance.vpn_domain ? (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={!!busy}
                      onClick={() => void detachDomain(instance.vpn_domain!)}
                    >
                      Detach VPN ({instance.vpn_domain})
                    </Button>
                  ) : null}
                </div>
              </div>
            ) : null}
          </TabsContent>

          <TabsContent value="storage" className="mt-0 space-y-4">
            <div>
              <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Root device</p>
              <p className="mt-1 font-mono text-sm">/dev/vda</p>
            </div>
            <div className="overflow-x-auto rounded border border-border/80">
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead className="h-8 px-2 text-xs">Volume ID</TableHead>
                    <TableHead className="h-8 px-2 text-xs">Device</TableHead>
                    <TableHead className="h-8 px-2 text-xs">Size (GiB)</TableHead>
                    <TableHead className="h-8 px-2 text-xs">Volume state</TableHead>
                    <TableHead className="h-8 px-2 text-xs">Attachment status</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <TableRow>
                    <TableCell className="px-2 py-1.5 font-mono text-xs text-primary">
                      {formatVolumeId(instance.id)}
                    </TableCell>
                    <TableCell className="px-2 py-1.5 font-mono text-xs">/dev/sda</TableCell>
                    <TableCell className="px-2 py-1.5 text-xs">{instance.disk_gb ?? '—'}</TableCell>
                    <TableCell className="px-2 py-1.5 text-xs font-medium text-emerald-400">In-use</TableCell>
                    <TableCell className="px-2 py-1.5 text-xs font-medium text-emerald-400">Attached</TableCell>
                  </TableRow>
                </TableBody>
              </Table>
            </div>
            <p className="text-xs text-muted-foreground">
              qcow2 / KVM virtual disk — volume único root até EBS-like multi-volume na API.
            </p>
          </TabsContent>

          <TabsContent value="status" className="mt-0 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <StatusCheckLabel status={instance.status} message={instance.status_message} />
              {instance.status === 'error' && canManage ? (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={!!busy}
                  onClick={() => {
                    setBusy('reboot-status')
                    void api
                      .rebootXEC2Instance(instance.id)
                      .then(() => onReload())
                      .catch((err) => toast.error(err instanceof Error ? err.message : 'Falha'))
                      .finally(() => setBusy(''))
                  }}
                >
                  Reboot instance
                </Button>
              ) : null}
            </div>
            <div className="grid gap-2 sm:grid-cols-3">
              <div className="rounded border border-border/80 p-3">
                <p className="text-xs text-muted-foreground">System status check</p>
                <p
                  className={`mt-1 text-sm font-medium ${
                    statusCheckTone(instance.status) === 'ok'
                      ? 'text-emerald-400'
                      : statusCheckTone(instance.status) === 'fail'
                        ? 'text-red-400'
                        : 'text-muted-foreground'
                  }`}
                >
                  {instance.status === 'running'
                    ? 'Passed'
                    : instance.status === 'error'
                      ? 'Failed'
                      : '—'}
                </p>
              </div>
              <div className="rounded border border-border/80 p-3">
                <p className="text-xs text-muted-foreground">Instance status check</p>
                <div className="mt-1">
                  <XEC2StatusBadge status={instance.status} message={instance.status_message} className="text-xs" />
                </div>
              </div>
              <div className="rounded border border-border/80 p-3">
                <p className="text-xs text-muted-foreground">EBS status check</p>
                <p className="mt-1 text-sm font-medium text-emerald-400">
                  {instance.status === 'terminated' ? '—' : 'Passed'}
                </p>
              </div>
            </div>
            {instance.status_message ? (
              <p className="text-xs text-destructive">{instance.status_message}</p>
            ) : null}
            <p className="text-xs text-muted-foreground">Cloud-init / metadata (`/v1/xec2/instances/:id/metadata`)</p>
            {metaError ? <p className="text-sm text-destructive">{metaError}</p> : null}
            {meta ? (
              <pre className="max-h-56 overflow-auto rounded-md border border-white/10 p-3 font-mono text-xs">
                {JSON.stringify(meta, null, 2)}
              </pre>
            ) : !metaError ? (
              <p className="text-sm text-muted-foreground">A carregar metadata…</p>
            ) : null}
          </TabsContent>

          <TabsContent value="monitoring" className="mt-0 space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-xs text-muted-foreground">Time range</span>
              {(['1h', '3h', '12h', '1d', '1w'] as const).map((r) => (
                <Button
                  key={r}
                  type="button"
                  size="sm"
                  variant={monitorRange === r ? 'secondary' : 'ghost'}
                  className="h-7 px-2 text-xs"
                  onClick={() => setMonitorRange(r)}
                >
                  {r}
                </Button>
              ))}
            </div>
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {['CPU utilization (%)', 'Network in (bytes)', 'Network out (bytes)', 'Disk read (ops)', 'Disk write (ops)', 'Status check failed (count)'].map(
                (title) => (
                  <div key={title} className="rounded border border-border/80 p-3">
                    <p className="text-xs text-muted-foreground">{title}</p>
                    <div className="mt-3 flex h-24 items-end gap-0.5">
                      {Array.from({ length: 12 }).map((_, i) => (
                        <div
                          key={i}
                          className="flex-1 rounded-sm bg-muted/60"
                          style={{ height: `${20 + ((i * 17) % 70)}%` }}
                        />
                      ))}
                    </div>
                    <p className="mt-2 text-[10px] text-muted-foreground">
                      Placeholder — métricas reais via XMONITOR ({monitorRange})
                    </p>
                  </div>
                ),
              )}
            </div>
            <dl className="grid gap-3 sm:grid-cols-3">
              <SummaryField label="vCPUs">
                <span className="font-mono text-xs">{instance.vcpu ?? meta?.vcpu ?? '—'}</span>
              </SummaryField>
              <SummaryField label="Memory (MB)">
                <span className="font-mono text-xs">{instance.memory_mb ?? meta?.memory_mb ?? '—'}</span>
              </SummaryField>
              <SummaryField label="Disk (GB)">
                <span className="font-mono text-xs">{instance.disk_gb ?? meta?.disk_gb ?? '—'}</span>
              </SummaryField>
            </dl>
            <Button asChild variant="outline" size="sm">
              <a href={XMONITOR_CORP_ORIGIN} target="_blank" rel="noreferrer">
                Open XMONITOR
              </a>
            </Button>
          </TabsContent>

          <TabsContent value="tags" className="mt-0 space-y-3">
            <p className="text-sm text-muted-foreground">
              Tags de recurso (Name, tenant, etc.) chegam quando a API expuser key/value.
            </p>
            <div className="overflow-x-auto rounded border border-border/80">
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead className="h-8 px-2 text-xs">Key</TableHead>
                    <TableHead className="h-8 px-2 text-xs">Value</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <TableRow>
                    <TableCell className="px-2 py-1.5 text-xs">Name</TableCell>
                    <TableCell className="px-2 py-1.5 text-xs">{instance.name}</TableCell>
                  </TableRow>
                  <TableRow>
                    <TableCell className="px-2 py-1.5 text-xs">client_id</TableCell>
                    <TableCell className="px-2 py-1.5 font-mono text-xs">#{instance.client_id}</TableCell>
                  </TableRow>
                </TableBody>
              </Table>
            </div>
          </TabsContent>
        </div>
      </Tabs>
    </div>
  )
}
