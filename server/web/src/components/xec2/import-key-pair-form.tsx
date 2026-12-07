import { useRef, useState } from 'react'
import { Upload } from 'lucide-react'
import { toast } from 'sonner'
import { api, type XEC2KeyPair } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { parseOpenSSHPublicKey, readPublicKeyFile, suggestKeyPairName } from './ssh-key-import'

export function ImportKeyPairForm({ onCreated, submitLabel = 'Import key pair', compact = false }: { onCreated: (kp: XEC2KeyPair) => void | Promise<void>; submitLabel?: string; compact?: boolean }) {
  const fileRef = useRef<HTMLInputElement>(null)
  const [name, setName] = useState('')
  const [publicKey, setPublicKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  function applyParsed(text: string, filename?: string) {
    const parsed = parseOpenSSHPublicKey(text)
    if (!parsed) { setError('Linha OpenSSH inválida'); return }
    setError(''); setPublicKey(parsed.publicKey)
    if (!name.trim()) setName(suggestKeyPairName({ comment: parsed.comment, filename }))
  }
  return (
    <form onSubmit={(e) => { e.preventDefault(); setError(''); const parsed = parseOpenSSHPublicKey(publicKey); if (!parsed) { setError('Cole ou carregue uma chave pública válida'); return }; const keyName = name.trim() || suggestKeyPairName({ comment: parsed.comment }); setBusy(true); void api.createXEC2KeyPair({ name: keyName, public_key: parsed.publicKey }).then(async (kp) => { toast.success(`Key pair «${kp.name}» registado`); setName(''); setPublicKey(''); await onCreated(kp) }).catch((err) => setError(err instanceof Error ? err.message : 'Falha ao importar')).finally(() => setBusy(false)) }} className={compact ? 'grid gap-3' : 'grid gap-4'}>
      <div className="flex flex-wrap items-center gap-2">
        <input ref={fileRef} type="file" accept=".pub,text/plain" className="sr-only" onChange={(e) => { const file = e.target.files?.[0]; e.target.value = ''; if (!file) return; void readPublicKeyFile(file).then(({ text, filename }) => { applyParsed(text, filename); toast.success(`Lido ${filename}`) }).catch((err) => setError(err instanceof Error ? err.message : 'Falha ao ler ficheiro')) }} />
        <Button type="button" variant="outline" size="sm" onClick={() => fileRef.current?.click()}><Upload className="size-4" /> Upload .pub</Button>
      </div>
      <div className="space-y-1"><Label htmlFor="import-kp-name">Key pair name</Label><Input id="import-kp-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="wiz-pop-os-ed25519" /></div>
      <div className="space-y-1"><Label htmlFor="import-kp-pub">Public key</Label><Textarea id="import-kp-pub" value={publicKey} onChange={(e) => setPublicKey(e.target.value)} rows={4} className="font-mono text-xs" /></div>
      {error ? <p className="text-sm text-destructive">{error}</p> : null}
      <Button type="submit" disabled={busy}>{busy ? 'Importing…' : submitLabel}</Button>
    </form>
  )
}
