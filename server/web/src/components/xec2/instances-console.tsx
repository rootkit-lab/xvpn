import { useCallback, useMemo, useState } from 'react'
import { ChevronDown, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import {
  api,
  type XEC2Image,
  type XEC2Instance,
  type XEC2InstanceStatus,
  type XEC2KeyPair,
  type XEC2Plan,
  type XEC2SecurityGroup,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { CopyInline } from './copy-inline'
import { InstanceDetailsPanel } from './instance-details-panel'
import { LaunchInstanceDialog, type LaunchInstancePayload } from './launch-instance-dialog'
import { XEC2StatusBadge } from './status-badge'
import {
  canReboot,
  canStart,
  canStop,
  canTerminate,
  filterInstances,
  formatInstanceId,
  instancePrivateIp,
  instancePublicDns,
  instancePublicIp,
  osLabel,
  statusCheckLabel,
} from './helpers'

export type XEC2InstancesConsoleProps = {
  /** listXEC2Instances opts — portal uses tenant scope; admin uses scope=all */
  listScope?: 'all'
  /** Show Launch instances + create form */
  allowLaunch?: boolean
  /** Allow start/stop/reboot/terminate/domain */
  canManage?: boolean
  /** Show client_id column (admin) */
  showClientColumn?: boolean
  /** Empty / entitlement gate rendered by parent when false */
  entitled?: boolean
  entitledFallback?: React.ReactNode
}

export function XEC2InstancesConsole({
  listScope,
  allowLaunch = true,
  canManage = true,
  showClientColumn = false,
  entitled = true,
  entitledFallback,
}: XEC2InstancesConsoleProps) {
  const fetchList = useCallback(
    () => api.listXEC2Instances(listScope === 'all' ? { scope: 'all' } : undefined),
    [listScope],
  )
  const { data, error, loading, reload } = usePollingData(fetchList, 10_000)
  const fetchPlans = useCallback(() => api.listXEC2Plans(), [])
  const { data: plansData } = usePollingData(fetchPlans, 60_000)
  const fetchImages = useCallback(() => api.listXEC2Images(), [])
  const { data: imagesData } = usePollingData(fetchImages, 60_000)
  const fetchKeys = useCallback(() => api.listXEC2KeyPairs(), [])
  const { data: keysData } = usePollingData(fetchKeys, 60_000)
  const fetchSgs = useCallback(() => api.listXEC2SecurityGroups(), [])
  const { data: sgData } = usePollingData(fetchSgs, 60_000)

  const plans: XEC2Plan[] = plansData?.items ?? []
  const images: XEC2Image[] = imagesData?.items ?? []
  const keys: XEC2KeyPair[] = keysData?.items ?? []
  const securityGroups: XEC2SecurityGroup[] = sgData?.items ?? []
  const allItems = data?.items ?? []

  const [query, setQuery] = useState('')
  const [stateFilter, setStateFilter] = useState<string>('all')
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [detailsOpen, setDetailsOpen] = useState(false)
  const [detailsTab, setDetailsTab] = useState('details')
  const [launchOpen, setLaunchOpen] = useState(false)
  const [busy, setBusy] = useState('')

  const filtered = useMemo(
    () => filterInstances(allItems, query, stateFilter),
    [allItems, query, stateFilter],
  )

  const selected = useMemo(
    () => (selectedId != null ? allItems.find((i) => i.id === selectedId) ?? null : null),
    [allItems, selectedId],
  )

  function selectInstance(inst: XEC2Instance, tab = 'details') {
    setSelectedId(inst.id)
    setDetailsTab(tab)
    setDetailsOpen(true)
  }

  async function runAction(label: string, fn: () => Promise<unknown>) {
    setBusy(label)
    try {
      await fn()
      toast.success('Atualizado')
      await reload()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Falha')
    } finally {
      setBusy('')
    }
  }

  async function onLaunch(payload: LaunchInstancePayload) {
    setBusy('create')
    try {
      await api.createXEC2Instance(payload)
      toast.success('Instância lançada')
      await reload()
    } finally {
      setBusy('')
    }
  }

  if (!entitled) {
    return <>{entitledFallback}</>
  }

  const statusOpts: Array<'all' | XEC2InstanceStatus> = [
    'all',
    'running',
    'pending',
    'stopping',
    'stopped',
    'error',
    'terminated',
  ]

  return (
    <div className="flex flex-col gap-3">
      {error ? <p className="text-sm text-destructive">{error}</p> : null}

      <div className="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 className="font-display text-lg font-semibold">
            Instances ({filtered.length}/{allItems.length})
          </h2>
          <p className="text-xs text-muted-foreground">XEC2 · KVM · estilo AWS EC2 Management Console</p>
        </div>
      </div>

      <div className="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-center">
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search instances..."
            className="max-w-md"
          />
          <select
            className="flex h-9 rounded-md border border-input bg-transparent px-3 text-sm"
            value={stateFilter}
            onChange={(e) => setStateFilter(e.target.value)}
            aria-label="Filter by instance state"
          >
            {statusOpts.map((s) => (
              <option key={s} value={s}>
                {s === 'all' ? 'Instance state = any' : `Instance state = ${s}`}
              </option>
            ))}
          </select>
          {(query || stateFilter !== 'all') && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => {
                setQuery('')
                setStateFilter('all')
              }}
            >
              Clear filters
            </Button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="icon"
            title="Refresh"
            disabled={!!busy}
            onClick={() => void reload()}
          >
            <RefreshCw className={cn('size-4', loading && 'animate-spin')} />
          </Button>

          <Button
            type="button"
            variant="outline"
            disabled={!selected || !canManage}
            onClick={() => {
              if (!selected) return
              selectInstance(selected, 'connect')
            }}
          >
            Connect
          </Button>

          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="outline" disabled={!selected || !canManage || !!busy}>
                Instance state
                <ChevronDown className="size-4 opacity-60" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem
                disabled={!selected || !canStart(selected.status)}
                onClick={() => {
                  if (!selected) return
                  void runAction(`start-${selected.id}`, () => api.startXEC2Instance(selected.id))
                }}
              >
                Start instance
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={!selected || !canStop(selected.status)}
                onClick={() => {
                  if (!selected) return
                  void runAction(`stop-${selected.id}`, () => api.stopXEC2Instance(selected.id))
                }}
              >
                Stop instance
              </DropdownMenuItem>
              <DropdownMenuItem
                disabled={!selected || !canReboot(selected.status)}
                onClick={() => {
                  if (!selected) return
                  void runAction(`reboot-${selected.id}`, () => api.rebootXEC2Instance(selected.id))
                }}
              >
                Reboot instance
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                disabled={!selected || !canTerminate(selected.status)}
                onClick={() => {
                  if (!selected) return
                  if (!confirm(`Terminate ${selected.name}?`)) return
                  void runAction(`term-${selected.id}`, () => api.terminateXEC2Instance(selected.id))
                }}
              >
                Terminate instance
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>

          {allowLaunch && canManage ? (
            <Button
              type="button"
              className="bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black"
              onClick={() => setLaunchOpen(true)}
            >
              Launch instances
            </Button>
          ) : null}
        </div>
      </div>

      <div className="overflow-hidden rounded-lg border border-white/10">
        {loading && !data ? (
          <p className="p-4 text-sm text-muted-foreground">A carregar…</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="w-10" />
                <TableHead>Name</TableHead>
                <TableHead>Instance ID</TableHead>
                <TableHead>Instance state</TableHead>
                <TableHead>Instance type</TableHead>
                <TableHead>Status check</TableHead>
                <TableHead>Public IPv4 DNS</TableHead>
                <TableHead>Public IPv4 address</TableHead>
                <TableHead>Private IPv4 addresses</TableHead>
                <TableHead>VPN Domain</TableHead>
                <TableHead>OS / AMI</TableHead>
                {showClientColumn ? <TableHead>Client</TableHead> : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((inst) => {
                const selectedRow = selectedId === inst.id && detailsOpen
                const iid = formatInstanceId(inst.id)
                return (
                  <TableRow
                    key={inst.id}
                    data-state={selectedRow ? 'selected' : undefined}
                    className="cursor-pointer"
                    onClick={() => selectInstance(inst)}
                  >
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <Checkbox
                        checked={selectedRow}
                        onCheckedChange={(v) => {
                          if (v) selectInstance(inst)
                          else {
                            setDetailsOpen(false)
                            setSelectedId(null)
                          }
                        }}
                        aria-label={`Select ${inst.name}`}
                      />
                    </TableCell>
                    <TableCell className="font-medium">{inst.name}</TableCell>
                    <TableCell>
                      <button
                        type="button"
                        className="font-mono text-xs text-primary hover:underline"
                        onClick={(e) => {
                          e.stopPropagation()
                          selectInstance(inst)
                        }}
                      >
                        {iid}
                      </button>
                    </TableCell>
                    <TableCell>
                      <XEC2StatusBadge status={inst.status} message={inst.status_message} />
                    </TableCell>
                    <TableCell className="font-mono text-xs">{inst.plan_name}</TableCell>
                    <TableCell
                      className="max-w-[12rem] truncate text-xs text-muted-foreground"
                      title={inst.status_message || undefined}
                    >
                      {inst.status === 'error' && inst.status_message
                        ? inst.status_message
                        : statusCheckLabel(inst.status)}
                    </TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <CopyInline
                        value={instancePublicDns(inst)}
                        label="Public DNS"
                        href={
                          instancePublicDns(inst) ? `https://${instancePublicDns(inst)}` : undefined
                        }
                      />
                    </TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <CopyInline value={instancePublicIp(inst)} label="Public IP" />
                    </TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <CopyInline value={instancePrivateIp(inst)} label="Private IP" />
                    </TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <CopyInline value={inst.vpn_domain || ''} label="VPN Domain" />
                    </TableCell>
                    <TableCell className="max-w-[10rem] truncate text-xs">
                      {osLabel(inst, images)}
                    </TableCell>
                    {showClientColumn ? (
                      <TableCell className="font-mono text-xs">#{inst.client_id}</TableCell>
                    ) : null}
                  </TableRow>
                )
              })}
              {filtered.length === 0 ? (
                <TableRow>
                  <TableCell
                    colSpan={showClientColumn ? 12 : 11}
                    className="h-24 text-center text-muted-foreground"
                  >
                    {allItems.length === 0 ? 'Nenhuma instância XEC2.' : 'Nenhum resultado para o filtro.'}
                  </TableCell>
                </TableRow>
              ) : null}
            </TableBody>
          </Table>
        )}

        {detailsOpen && selected ? (
          <InstanceDetailsPanel
            key={selected.id}
            instance={selected}
            images={images}
            keys={keys}
            securityGroups={securityGroups}
            canManage={canManage}
            busy={busy}
            setBusy={setBusy}
            initialTab={detailsTab}
            onClose={() => {
              setDetailsOpen(false)
            }}
            onReload={reload}
          />
        ) : null}
      </div>

      {allowLaunch && canManage ? (
        <LaunchInstanceDialog
          open={launchOpen}
          onOpenChange={setLaunchOpen}
          plans={plans}
          images={images}
          keys={keys}
          busy={busy === 'create'}
          onSubmit={onLaunch}
        />
      ) : null}
    </div>
  )
}
