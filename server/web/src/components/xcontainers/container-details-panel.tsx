import { useEffect, useState } from 'react'
import { X } from 'lucide-react'
import type { XContainer } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { CopyInline } from '@/components/xec2/copy-inline'
import { formatContainerId } from './helpers'
import { XContainerStatusBadge } from './status-badge'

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

export function ContainerDetailsPanel({
  container,
  onClose,
  initialTab = 'details',
}: {
  container: XContainer
  onClose: () => void
  initialTab?: string
}) {
  const [tab, setTab] = useState(initialTab)
  const cid = formatContainerId(container.id)

  useEffect(() => {
    setTab(initialTab)
  }, [container.id, initialTab])

  return (
    <div className="flex h-full min-h-0 flex-col bg-card/40">
      <div className="flex items-center justify-between gap-2 border-b border-white/5 px-4 py-2">
        <div className="min-w-0">
          <p className="truncate font-medium">{container.name}</p>
          <p className="font-mono text-xs text-muted-foreground">{cid}</p>
        </div>
        <Button type="button" variant="ghost" size="icon" onClick={onClose} aria-label="Close details">
          <X className="size-4" />
        </Button>
      </div>

      <Tabs value={tab} onValueChange={setTab} className="px-4 py-3">
        <TabsList variant="line" className="mb-3 w-full justify-start">
          <TabsTrigger value="details">Details</TabsTrigger>
          <TabsTrigger value="connect">Connect</TabsTrigger>
          <TabsTrigger value="networking">Networking</TabsTrigger>
        </TabsList>

        <TabsContent value="details" className="mt-0">
          <dl className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <SummaryField label="Instance state">
              <XContainerStatusBadge status={container.status} />
            </SummaryField>
            <SummaryField label="Image">
              <span className="font-mono text-xs">{container.image}</span>
            </SummaryField>
            <SummaryField label="CPU / Memory">
              <span className="font-mono text-xs">
                {container.cpu_limit || '—'} / {container.mem_limit || '—'}
              </span>
            </SummaryField>
            <SummaryField label="Network">{container.network || '—'}</SummaryField>
            <SummaryField label="Owner">{container.owner || '—'}</SummaryField>
            <SummaryField label="Created">
              {container.created_at ? new Date(container.created_at).toLocaleString() : '—'}
            </SummaryField>
            {container.error ? (
              <SummaryField label="Error">
                <span className="text-destructive">{container.error}</span>
              </SummaryField>
            ) : null}
          </dl>
        </TabsContent>

        <TabsContent value="connect" className="mt-0 space-y-3">
          <SummaryField label="App URL">
            <CopyInline
              value={container.url || ''}
              label="URL"
              href={container.status === 'running' && container.url ? container.url : undefined}
            />
          </SummaryField>
          <SummaryField label="FQDN">
            <CopyInline value={container.fqdn || ''} label="FQDN" />
          </SummaryField>
          {container.console_url ? (
            <SummaryField label="Console (VPN)">
              <CopyInline value={container.console_url} label="Console" href={container.console_url} />
            </SummaryField>
          ) : (
            <p className="text-xs text-muted-foreground">Sem console ttyd neste container.</p>
          )}
        </TabsContent>

        <TabsContent value="networking" className="mt-0 space-y-3">
          <SummaryField label="Host port">
            <span className="font-mono text-xs">{container.host_port || '—'}</span>
          </SummaryField>
          <SummaryField label="Network mode">{container.network || '—'}</SummaryField>
          <div>
            <p className="mb-1 text-xs text-muted-foreground">Extra ports</p>
            {(container.extra_ports ?? []).length === 0 ? (
              <p className="text-sm text-muted-foreground">Nenhuma porta extra.</p>
            ) : (
              <ul className="space-y-1">
                {(container.extra_ports ?? []).map((ep) => (
                  <li key={ep.container_port} className="font-mono text-xs">
                    <CopyInline value={ep.url || ep.fqdn} label={`port ${ep.container_port}`} href={ep.url} />
                    <span className="ml-2 text-muted-foreground">
                      :{ep.container_port} → :{ep.host_port}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </TabsContent>
      </Tabs>
    </div>
  )
}
