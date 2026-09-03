import { useCallback, useMemo, useState } from 'react'
import { ChevronDown, RefreshCw } from 'lucide-react'
import { toast } from 'sonner'
import { api, type XContainer } from '@/lib/api'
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
import { CopyInline } from '@/components/xec2/copy-inline'
import { ContainerDetailsPanel } from './container-details-panel'
import { LaunchContainerDialog, type LaunchContainerPayload } from './launch-container-dialog'
import { XContainerStatusBadge } from './status-badge'
import {
  CONTAINER_STATUS_OPTS,
  canTerminate,
  filterContainers,
  formatContainerId,
} from './helpers'

export type XContainersConsoleProps = {
  allowLaunch?: boolean
  canManage?: boolean
  entitled?: boolean
  entitledFallback?: React.ReactNode
}

export function XContainersConsole({
  allowLaunch = true,
  canManage = true,
  entitled = true,
  entitledFallback,
}: XContainersConsoleProps) {
  const fetchList = useCallback(() => api.listMyXContainers(), [])
  const { data, error, loading, reload } = usePollingData(fetchList, 10_000)
  const allItems = data?.items ?? []

  const [query, setQuery] = useState('')
  const [stateFilter, setStateFilter] = useState('all')
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [detailsOpen, setDetailsOpen] = useState(false)
  const [detailsTab, setDetailsTab] = useState('details')
  const [launchOpen, setLaunchOpen] = useState(false)
  const [busy, setBusy] = useState('')

  const filtered = useMemo(
    () => filterContainers(allItems, query, stateFilter),
    [allItems, query, stateFilter],
  )

  const selected = useMemo(
    () => (selectedId != null ? allItems.find((i) => i.id === selectedId) ?? null : null),
    [allItems, selectedId],
  )

  function selectContainer(row: XContainer, tab = 'details') {
    setSelectedId(row.id)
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

  async function onLaunch(payload: LaunchContainerPayload) {
    setBusy('create')
    try {
      await api.createMyXContainer(payload)
      toast.success('Container lançado')
      await reload()
    } finally {
      setBusy('')
    }
  }

  if (!entitled) {
    return <>{entitledFallback}</>
  }

  return (
    <div className="flex flex-col gap-3">
      {error ? <p className="text-sm text-destructive">{error}</p> : null}

      <div className="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 className="font-display text-lg font-semibold">
            Containers ({filtered.length}/{allItems.length})
          </h2>
          <p className="text-xs text-muted-foreground">
            XContainers · Docker · estilo AWS EC2 Management Console
          </p>
        </div>
      </div>

      <div className="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-center">
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search containers..."
            className="max-w-md"
          />
          <select
            className="flex h-9 rounded-md border border-input bg-transparent px-3 text-sm"
            value={stateFilter}
            onChange={(e) => setStateFilter(e.target.value)}
            aria-label="Filter by container state"
          >
            {CONTAINER_STATUS_OPTS.map((s) => (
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
            disabled={!selected}
            onClick={() => {
              if (!selected) return
              selectContainer(selected, 'connect')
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
              <DropdownMenuItem disabled title="Start/stop no portal via /me — use admin se necessário">
                Start / Stop (admin)
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                disabled={!selected || !canTerminate(selected.status)}
                onClick={() => {
                  if (!selected) return
                  if (!confirm(`Terminate ${selected.name}?`)) return
                  void runAction(`term-${selected.id}`, () => api.deleteMyXContainer(selected.name))
                }}
              >
                Terminate container
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>

          {allowLaunch && canManage ? (
            <Button
              type="button"
              className="bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black"
              onClick={() => setLaunchOpen(true)}
            >
              Launch container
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
                <TableHead>Image</TableHead>
                <TableHead>Network</TableHead>
                <TableHead>URL / FQDN</TableHead>
                <TableHead>CPU / Mem</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((row) => {
                const selectedRow = selectedId === row.id && detailsOpen
                const cid = formatContainerId(row.id)
                return (
                  <TableRow
                    key={row.id}
                    data-state={selectedRow ? 'selected' : undefined}
                    className="cursor-pointer"
                    onClick={() => selectContainer(row)}
                  >
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <Checkbox
                        checked={selectedRow}
                        onCheckedChange={(v) => {
                          if (v) selectContainer(row)
                          else {
                            setDetailsOpen(false)
                            setSelectedId(null)
                          }
                        }}
                        aria-label={`Select ${row.name}`}
                      />
                    </TableCell>
                    <TableCell className="font-medium">{row.name}</TableCell>
                    <TableCell>
                      <button
                        type="button"
                        className="font-mono text-xs text-primary hover:underline"
                        onClick={(e) => {
                          e.stopPropagation()
                          selectContainer(row)
                        }}
                      >
                        {cid}
                      </button>
                    </TableCell>
                    <TableCell>
                      <XContainerStatusBadge status={row.status} />
                    </TableCell>
                    <TableCell className="max-w-[10rem] truncate font-mono text-xs">
                      {row.image}
                    </TableCell>
                    <TableCell className="text-xs">{row.network || '—'}</TableCell>
                    <TableCell onClick={(e) => e.stopPropagation()}>
                      <CopyInline
                        value={row.fqdn || row.url || ''}
                        label="FQDN"
                        href={row.status === 'running' && row.url ? row.url : undefined}
                      />
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">
                      {row.cpu_limit || '—'} / {row.mem_limit || '—'}
                    </TableCell>
                  </TableRow>
                )
              })}
              {filtered.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={8} className="h-24 text-center text-muted-foreground">
                    {allItems.length === 0
                      ? 'Nenhum XContainer.'
                      : 'Nenhum resultado para o filtro.'}
                  </TableCell>
                </TableRow>
              ) : null}
            </TableBody>
          </Table>
        )}

        {detailsOpen && selected ? (
          <ContainerDetailsPanel
            key={selected.id}
            container={selected}
            initialTab={detailsTab}
            onClose={() => setDetailsOpen(false)}
          />
        ) : null}
      </div>

      {allowLaunch && canManage ? (
        <LaunchContainerDialog
          open={launchOpen}
          onOpenChange={setLaunchOpen}
          busy={busy === 'create'}
          onSubmit={onLaunch}
        />
      ) : null}
    </div>
  )
}
