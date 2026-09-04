import { useCallback, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { ChevronDown, RefreshCw, Search } from 'lucide-react'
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
import { ConsoleSplitPane } from '@/components/console-split-pane'
import { cn } from '@/lib/utils'
import { ContainerDetailsPanel } from './container-details-panel'
import { XContainerStatusBadge } from './status-badge'
import {
  CONTAINER_STATUS_OPTS,
  canTerminate,
  filterContainers,
  formatContainerId,
  formatExtraPorts,
} from './helpers'

export type XContainersConsoleProps = {
  allowLaunch?: boolean
  canManage?: boolean
  entitled?: boolean
  entitledFallback?: React.ReactNode
}

const DENSE_HEAD = 'h-8 px-2 text-xs font-semibold text-muted-foreground'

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
  const [detailsTab, setDetailsTab] = useState('details')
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

  if (!entitled) {
    return <>{entitledFallback}</>
  }

  return (
    <div className="flex h-full min-h-[calc(100svh-11rem)] flex-col gap-3">
      {error ? <p className="shrink-0 text-sm text-destructive">{error}</p> : null}

      <div className="flex shrink-0 flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="size-8"
          title="Refresh"
          disabled={!!busy}
          onClick={() => void reload()}
        >
          <RefreshCw className={cn('size-4', loading && 'animate-spin')} />
        </Button>

        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-8"
          disabled={!selected}
          onClick={() => selected && selectContainer(selected, 'connect')}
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
              Actions
              <ChevronDown className="size-4 opacity-60" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem disabled>Start / Stop (admin)</DropdownMenuItem>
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
          <Button asChild size="sm" variant="flat" className="h-8">
            <Link to="/xcontainers/launch">Launch container</Link>
          </Button>
        ) : null}
      </div>

      <div className="flex shrink-0 flex-col gap-2 sm:flex-row sm:items-center">
        <div className="relative min-w-0 flex-1">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Find container by name or attribute"
            className="h-8 pl-8 text-xs"
          />
        </div>
        <select
          className="flex h-8 rounded-md border border-input bg-transparent px-2 text-xs"
          value={stateFilter}
          onChange={(e) => setStateFilter(e.target.value)}
          aria-label="Filter by container state"
        >
          {CONTAINER_STATUS_OPTS.map((s) => (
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

      <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded border border-border/80 bg-background">
        <ConsoleSplitPane
          storageKey="xportal.xcontainers.containers.splitPct"
          list={
            loading && !data ? (
              <p className="p-4 text-sm text-muted-foreground">A carregar…</p>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow className="hover:bg-transparent">
                    <TableHead className={cn(DENSE_HEAD, 'w-8')} />
                    <TableHead className={DENSE_HEAD}>Name</TableHead>
                    <TableHead className={DENSE_HEAD}>Container ID</TableHead>
                    <TableHead className={DENSE_HEAD}>State</TableHead>
                    <TableHead className={DENSE_HEAD}>Image</TableHead>
                    <TableHead className={DENSE_HEAD}>Ports</TableHead>
                    <TableHead className={DENSE_HEAD}>Network</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filtered.map((row) => {
                    const selectedRow = selectedId === row.id
                    const cid = formatContainerId(row.id)
                    return (
                      <TableRow
                        key={row.id}
                        data-state={selectedRow ? 'selected' : undefined}
                        className="cursor-pointer hover:bg-muted/40"
                        onClick={() => selectContainer(row)}
                      >
                        <TableCell onClick={(e) => e.stopPropagation()}>
                          <Checkbox
                            checked={selectedRow}
                            onCheckedChange={(v) => {
                              if (v) selectContainer(row)
                              else setSelectedId(null)
                            }}
                            aria-label={`Select ${row.name}`}
                          />
                        </TableCell>
                        <TableCell className="text-sm font-medium">{row.name}</TableCell>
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
                          <XContainerStatusBadge status={row.status} className="text-xs" />
                        </TableCell>
                        <TableCell className="max-w-[10rem] truncate font-mono text-xs">
                          {row.image}
                        </TableCell>
                        <TableCell className="font-mono text-xs text-muted-foreground">
                          {formatExtraPorts(row)}
                        </TableCell>
                        <TableCell className="text-xs capitalize">{row.network || '—'}</TableCell>
                      </TableRow>
                    )
                  })}
                  {filtered.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={7} className="h-24 text-center">
                        {allItems.length === 0 ? (
                          <div className="flex flex-col items-center gap-2 text-muted-foreground">
                            <p className="text-sm">Nenhum container ainda.</p>
                            {allowLaunch && canManage ? (
                              <Button asChild size="sm" variant="flat">
                                <Link to="/xcontainers/launch">Launch container</Link>
                              </Button>
                            ) : null}
                          </div>
                        ) : (
                          <span className="text-muted-foreground">Nenhum resultado para o filtro.</span>
                        )}
                      </TableCell>
                    </TableRow>
                  ) : null}
                </TableBody>
              </Table>
            )
          }
          details={
            selected ? (
              <ContainerDetailsPanel
                key={selected.id}
                container={selected}
                initialTab={detailsTab}
                onClose={() => setSelectedId(null)}
              />
            ) : (
              <div className="flex h-full min-h-[8rem] items-center justify-center px-4 py-10 text-center text-sm text-muted-foreground">
                Select a container
              </div>
            )
          }
        />
      </div>
    </div>
  )
}
