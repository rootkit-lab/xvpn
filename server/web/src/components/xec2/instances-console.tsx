import { useCallback, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ChevronDown, Info, RefreshCw, Search } from 'lucide-react'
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
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { ConnectInstanceDialog } from './connect-instance-dialog'
import { CopyInline } from './copy-inline'
import { InstanceDetailsPanel } from './instance-details-panel'
import { LaunchInstanceDialog, type LaunchInstancePayload } from './launch-instance-dialog'
import { StatusCheckLabel } from './status-check'
import { XEC2StatusBadge } from './status-badge'
import {
  canReboot,
  canStart,
  canStop,
  canTerminate,
  filterInstances,
  formatInstanceId,
  instanceAvailabilityZone,
  instancePrivateIp,
  instancePublicDns,
  instancePublicIp,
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

const DENSE_HEAD = 'h-8 px-2 text-xs font-semibold text-muted-foreground'
const DENSE_CELL = 'px-2 py-1.5 text-xs'

function TableSkeleton({ cols }: { cols: number }) {
  return (
    <>
      {Array.from({ length: 4 }).map((_, i) => (
        <TableRow key={i} className="hover:bg-transparent">
          {Array.from({ length: cols }).map((__, j) => (
            <TableCell key={j} className={DENSE_CELL}>
              <div className="h-3 w-full max-w-[8rem] animate-pulse rounded bg-muted/60" />
            </TableCell>
          ))}
        </TableRow>
      ))}
    </>
  )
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
  const [detailsTab, setDetailsTab] = useState('details')
  const [launchOpen, setLaunchOpen] = useState(false)
  const [connectOpen, setConnectOpen] = useState(false)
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

  const colCount = showClientColumn ? 12 : 11

  return (
    <div className="flex flex-col gap-2">
      {error ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          <span>{error}</span>
          <Button type="button" variant="outline" size="sm" onClick={() => void reload()}>
            Retry
          </Button>
        </div>
      ) : null}

      <div className="flex items-center gap-2">
        <h2 className="text-base font-semibold">
          Instances <span className="font-normal text-muted-foreground">({filtered.length})</span>
        </h2>
        <span
          className="text-muted-foreground"
          title="XEC2 KVM — lista estilo AWS EC2. Seleccione uma instância para ver detalhes no painel inferior."
        >
          <Info className="size-4" aria-hidden />
        </span>
      </div>

      <div className="flex flex-wrap items-center gap-2 border-b border-border/60 pb-2">
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="size-8"
          title="Refresh"
          disabled={!!busy}
          onClick={() => void reload()}
        >
          <RefreshCw className={cn('size-3.5', loading && 'animate-spin')} />
        </Button>

        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-8"
          disabled={!selected || !canManage}
          onClick={() => setConnectOpen(true)}
        >
          Connect
        </Button>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-8"
              disabled={!selected || !canManage || !!busy}
            >
              Instance state
              <ChevronDown className="size-3.5 opacity-60" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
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
            <DropdownMenuSeparator />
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

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-8"
              disabled={!selected || !!busy}
            >
              Actions
              <ChevronDown className="size-3.5 opacity-60" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start">
            <DropdownMenuItem
              disabled={!selected}
              onClick={() => {
                if (!selected) return
                selectInstance(selected, 'status')
              }}
            >
              Monitor and troubleshoot — Status checks
            </DropdownMenuItem>
            <DropdownMenuItem
              disabled={!selected}
              onClick={() => {
                toast.info('Get system log — API viewer chega em follow-up (Fig.4).')
              }}
            >
              Get system log
            </DropdownMenuItem>
            <DropdownMenuItem
              disabled={!selected}
              onClick={() => {
                if (!selected) return
                selectInstance(selected, 'connect')
              }}
            >
              Connect
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>

        {allowLaunch && canManage ? (
          <Button
            asChild
            size="sm"
            className="h-8 bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black"
          >
            <Link to="/xec2/launch">Launch instances</Link>
          </Button>
        ) : null}
      </div>

      <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Find instance by attribute or tag (case-sensitive)"
            className="h-8 pl-8 text-xs"
          />
        </div>
        <select
          className="flex h-8 rounded-md border border-input bg-transparent px-2 text-xs"
          value={stateFilter}
          onChange={(e) => setStateFilter(e.target.value)}
          aria-label="Filter by instance state"
        >
          {statusOpts.map((s) => (
            <option key={s} value={s}>
              {s === 'all' ? 'All states' : s.charAt(0).toUpperCase() + s.slice(1)}
            </option>
          ))}
        </select>
        {(query || stateFilter !== 'all') && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-8 text-xs"
            onClick={() => {
              setQuery('')
              setStateFilter('all')
            }}
          >
            Clear filters
          </Button>
        )}
      </div>

      <div className="overflow-hidden rounded border border-border/80 bg-background">
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead className={cn(DENSE_HEAD, 'w-8')} />
              <TableHead className={DENSE_HEAD}>Name</TableHead>
              <TableHead className={DENSE_HEAD}>Instance ID</TableHead>
              <TableHead className={DENSE_HEAD}>Instance state</TableHead>
              <TableHead className={DENSE_HEAD}>Instance type</TableHead>
              <TableHead className={DENSE_HEAD}>Status check</TableHead>
              <TableHead className={DENSE_HEAD}>Availability Zone</TableHead>
              <TableHead className={DENSE_HEAD}>Public IPv4 DNS</TableHead>
              <TableHead className={DENSE_HEAD}>Public IPv4 address</TableHead>
              <TableHead className={DENSE_HEAD}>Private IPv4 addresses</TableHead>
              <TableHead className={DENSE_HEAD}>VPN Domain</TableHead>
              {showClientColumn ? <TableHead className={DENSE_HEAD}>Client</TableHead> : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {loading && !data ? (
              <TableSkeleton cols={colCount} />
            ) : (
              <>
                {filtered.map((inst) => {
                  const selectedRow = selectedId === inst.id
                  const iid = formatInstanceId(inst.id)
                  return (
                    <TableRow
                      key={inst.id}
                      data-state={selectedRow ? 'selected' : undefined}
                      className="cursor-pointer hover:bg-muted/40"
                      onClick={() => selectInstance(inst)}
                    >
                      <TableCell className={DENSE_CELL} onClick={(e) => e.stopPropagation()}>
                        <Checkbox
                          checked={selectedRow}
                          onCheckedChange={(v) => {
                            if (v) selectInstance(inst)
                            else setSelectedId(null)
                          }}
                          aria-label={`Select ${inst.name}`}
                        />
                      </TableCell>
                      <TableCell className={cn(DENSE_CELL, 'font-medium')}>{inst.name}</TableCell>
                      <TableCell className={DENSE_CELL}>
                        <button
                          type="button"
                          className="font-mono text-primary hover:underline"
                          onClick={(e) => {
                            e.stopPropagation()
                            selectInstance(inst)
                          }}
                        >
                          {iid}
                        </button>
                      </TableCell>
                      <TableCell className={DENSE_CELL}>
                        <XEC2StatusBadge
                          status={inst.status}
                          message={inst.status_message}
                          className="text-xs"
                        />
                      </TableCell>
                      <TableCell className={cn(DENSE_CELL, 'font-mono')}>{inst.plan_name}</TableCell>
                      <TableCell className={DENSE_CELL}>
                        <StatusCheckLabel status={inst.status} message={inst.status_message} />
                      </TableCell>
                      <TableCell className={cn(DENSE_CELL, 'font-mono text-muted-foreground')}>
                        {instanceAvailabilityZone(inst)}
                      </TableCell>
                      <TableCell className={DENSE_CELL} onClick={(e) => e.stopPropagation()}>
                        <CopyInline
                          value={instancePublicDns(inst)}
                          label="Public DNS"
                          className="text-xs"
                          href={
                            instancePublicDns(inst) ? `https://${instancePublicDns(inst)}` : undefined
                          }
                        />
                      </TableCell>
                      <TableCell className={DENSE_CELL} onClick={(e) => e.stopPropagation()}>
                        <CopyInline value={instancePublicIp(inst)} label="Public IP" className="text-xs" />
                      </TableCell>
                      <TableCell className={DENSE_CELL} onClick={(e) => e.stopPropagation()}>
                        <CopyInline value={instancePrivateIp(inst)} label="Private IP" className="text-xs" />
                      </TableCell>
                      <TableCell className={DENSE_CELL} onClick={(e) => e.stopPropagation()}>
                        <CopyInline value={inst.vpn_domain || ''} label="VPN Domain" className="text-xs" />
                      </TableCell>
                      {showClientColumn ? (
                        <TableCell className={cn(DENSE_CELL, 'font-mono')}>#{inst.client_id}</TableCell>
                      ) : null}
                    </TableRow>
                  )
                })}
                {filtered.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={colCount} className="h-20 text-center text-xs text-muted-foreground">
                      {allItems.length === 0 ? (
                        <span>
                          Nenhuma instância XEC2.{' '}
                          {allowLaunch && canManage ? (
                            <Link to="/xec2/launch" className="text-primary hover:underline">
                              Launch instances
                            </Link>
                          ) : null}
                        </span>
                      ) : (
                        'Nenhum resultado para o filtro.'
                      )}
                    </TableCell>
                  </TableRow>
                ) : null}
              </>
            )}
          </TableBody>
        </Table>

        {selected ? (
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
            onClose={() => setSelectedId(null)}
            onReload={reload}
          />
        ) : (
          <div className="border-t border-border/80 px-4 py-10 text-center text-sm text-muted-foreground">
            Select an instance
          </div>
        )}
      </div>

      <ConnectInstanceDialog
        open={connectOpen}
        onOpenChange={setConnectOpen}
        instance={selected}
        images={images}
        keys={keys}
        onOpenConnectTab={() => {
          if (selected) selectInstance(selected, 'connect')
        }}
      />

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
