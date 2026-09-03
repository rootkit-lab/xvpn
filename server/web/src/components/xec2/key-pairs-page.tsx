import { useCallback, useState } from 'react'
import { Plus, RefreshCw } from 'lucide-react'
import { api, type XEC2KeyPair } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { CreateKeyPairDialog } from './create-key-pair-dialog'
import { CopyInline } from './copy-inline'
import { ImportKeyPairForm } from './import-key-pair-form'
export function KeyPairsPage() {
  const fetchKeys = useCallback(() => api.listXEC2KeyPairs(), [])
  const { data, error, loading, reload } = usePollingData(fetchKeys, 30_000)
  const keys: XEC2KeyPair[] = data?.items ?? []
  const [createOpen, setCreateOpen] = useState(false)
  return (<div className="flex flex-col gap-6">
    <div className="flex flex-wrap items-center justify-between gap-3"><p className="text-sm text-muted-foreground">Registe chaves públicas — privada fica no cliente.</p>
    <div className="flex gap-2"><Button type="button" variant="outline" size="sm" onClick={() => void reload()}><RefreshCw className="size-4" /> Refresh</Button>
    <Button type="button" size="sm" className="bg-[#ff9900] text-black hover:bg-[#e88b00]" onClick={() => setCreateOpen(true)}><Plus className="size-4" /> Create key pair</Button></div></div>
    {error ? <p className="text-sm text-destructive">{error}</p> : null}
    <section className="rounded-lg border border-border/80 bg-muted/10 p-4"><h2 className="text-sm font-semibold">Import from this device</h2><div className="mt-4"><ImportKeyPairForm onCreated={() => reload()} /></div></section>
    <div className="overflow-x-auto rounded-md border"><Table><TableHeader><TableRow><TableHead>Name</TableHead><TableHead>Fingerprint</TableHead><TableHead>Type</TableHead><TableHead>Created</TableHead></TableRow></TableHeader>
    <TableBody>{loading && !keys.length ? <TableRow><TableCell colSpan={4}>A carregar…</TableCell></TableRow> : !keys.length ? <TableRow><TableCell colSpan={4}>Nenhum key pair.</TableCell></TableRow> : keys.map(k => <TableRow key={k.id}><TableCell className="font-mono text-xs">{k.name}</TableCell><TableCell><CopyInline value={k.fingerprint} label="Fingerprint" /></TableCell><TableCell className="font-mono text-[10px]">{k.public_key.split(/\s+/)[0]}</TableCell><TableCell className="text-xs text-muted-foreground">{k.created_at||'—'}</TableCell></TableRow>)}</TableBody></Table></div>
    <CreateKeyPairDialog open={createOpen} onOpenChange={setCreateOpen} onCreated={() => void reload()} /></div>)
}
