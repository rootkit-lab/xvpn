import { useEffect, useRef, useState } from 'react'
import { Loader2, Upload } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { cn } from '@/lib/utils'
import { downloadPrivateKeyFile } from './helpers'
import { parseOpenSSHPublicKey, readPublicKeyFile, suggestKeyPairName } from './ssh-key-import'

type KeyMode = 'generate' | 'import'
type KeyAlgorithm = 'rsa' | 'ed25519'
type KeyFormat = 'pem' | 'ppk'

const CREATE_BTN = 'bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black disabled:opacity-60'

export function CreateKeyPairDialog({
  open,
  onOpenChange,
  onCreated,
  windowsTarget = false,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (keyId: number) => void
  windowsTarget?: boolean
}) {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [mode, setMode] = useState<KeyMode>('generate')
  const [name, setName] = useState('')
  const [keyType, setKeyType] = useState<KeyAlgorithm>('ed25519')
  const [format, setFormat] = useState<KeyFormat>(windowsTarget ? 'ppk' : 'pem')
  const [publicKey, setPublicKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [downloadError, setDownloadError] = useState('')

  useEffect(() => {
    if (!open) return
    setMode('generate')
    setName('')
    setKeyType('ed25519')
    setFormat(windowsTarget ? 'ppk' : 'pem')
    setPublicKey('')
    setError('')
    setDownloadError('')
  }, [open, windowsTarget])

  useEffect(() => {
    if (keyType === 'ed25519' && format === 'ppk') setFormat('pem')
  }, [format, keyType])

  async function handleGenerate(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    setDownloadError('')
    const trimmedName = name.trim()
    if (!trimmedName) {
      setError('Nome obrigatório')
      return
    }
    setBusy(true)
    try {
      const kp = await api.createXEC2KeyPair({
        name: trimmedName,
        key_type: keyType,
        format: keyType === 'rsa' ? format : 'pem',
      })
      if (kp.private_key) {
        try {
          downloadPrivateKeyFile(kp.name, kp.private_key, kp.private_key_file_ext || 'pem')
        } catch {
          setDownloadError('Key pair criado, mas o download automático falhou — guarde a chave manualmente.')
        }
      } else {
        setDownloadError('Key pair criado sem chave privada na resposta — contacte suporte.')
      }
      toast.success('Key pair criado — guarde a chave privada agora (download único)')
      onCreated(kp.id)
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Falha ao gerar key pair')
    } finally {
      setBusy(false)
    }
  }

  async function handleImport(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    const parsed = parseOpenSSHPublicKey(publicKey)
    if (!parsed) {
      setError('Cole ou carregue uma chave pública OpenSSH válida')
      return
    }
    const trimmedName = name.trim() || suggestKeyPairName({ comment: parsed.comment })
    setBusy(true)
    try {
      const kp = await api.createXEC2KeyPair({
        name: trimmedName,
        public_key: parsed.publicKey,
      })
      toast.success('Key pair importado')
      onCreated(kp.id)
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Falha ao importar key pair')
    } finally {
      setBusy(false)
    }
  }

  function handleFileUpload(file: File) {
    void readPublicKeyFile(file)
      .then(({ text, filename }) => {
        const parsed = parseOpenSSHPublicKey(text)
        if (!parsed) {
          setError('Ficheiro .pub inválido')
          return
        }
        setError('')
        setPublicKey(parsed.publicKey)
        if (!name.trim()) setName(suggestKeyPairName({ comment: parsed.comment, filename }))
        toast.success(`Lido ${filename}`)
      })
      .catch((err) => setError(err instanceof Error ? err.message : 'Erro ao ler ficheiro'))
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Create key pair</DialogTitle>
          <DialogDescription>
            Gere um par novo (download único da privada) ou importe uma chave pública existente.
          </DialogDescription>
        </DialogHeader>

        <div className="flex gap-2 border-b border-border pb-3">
          {(['generate', 'import'] as const).map((m) => (
            <button
              key={m}
              type="button"
              className={cn(
                'rounded px-3 py-1.5 text-sm font-medium transition-colors',
                mode === m ? 'bg-muted text-foreground' : 'text-muted-foreground hover:text-foreground',
              )}
              onClick={() => {
                setMode(m)
                setError('')
                setDownloadError('')
              }}
            >
              {m === 'generate' ? 'Create new' : 'Import public key'}
            </button>
          ))}
        </div>

        {mode === 'generate' ? (
          <form onSubmit={(e) => void handleGenerate(e)} className="grid gap-4">
            <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
              A chave privada só é devolvida uma vez. Guarde o ficheiro .pem ou .ppk antes de fechar.
            </div>
            <div className="space-y-1">
              <Label htmlFor="kp-gen-name">Key pair name</Label>
              <Input
                id="kp-gen-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="wiz-pop-os-ed25519"
                required
              />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="kp-type">Key pair type</Label>
                <select
                  id="kp-type"
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 text-sm"
                  value={keyType}
                  onChange={(e) => setKeyType(e.target.value as KeyAlgorithm)}
                >
                  <option value="ed25519">ED25519</option>
                  <option value="rsa">RSA</option>
                </select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="kp-format">Private key file format</Label>
                <select
                  id="kp-format"
                  className="flex h-9 w-full rounded-md border border-input bg-background px-3 text-sm disabled:opacity-50"
                  value={format}
                  disabled={keyType === 'ed25519'}
                  onChange={(e) => setFormat(e.target.value as KeyFormat)}
                >
                  <option value="pem">.pem (OpenSSH)</option>
                  <option value="ppk">.ppk (PuTTY, RSA only)</option>
                </select>
              </div>
            </div>
            {error ? <p className="text-sm text-destructive">{error}</p> : null}
            {downloadError ? <p className="text-sm text-amber-400">{downloadError}</p> : null}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
                Cancel
              </Button>
              <Button type="submit" className={CREATE_BTN} disabled={busy}>
                {busy ? (
                  <>
                    <Loader2 className="size-4 animate-spin" /> Creating…
                  </>
                ) : (
                  'Create key pair'
                )}
              </Button>
            </DialogFooter>
          </form>
        ) : (
          <form onSubmit={(e) => void handleImport(e)} className="grid gap-4">
            <div className="flex flex-wrap items-center gap-2">
              <input
                ref={fileInputRef}
                type="file"
                accept=".pub,text/plain"
                className="sr-only"
                onChange={(e) => {
                  const file = e.target.files?.[0]
                  e.target.value = ''
                  if (file) handleFileUpload(file)
                }}
              />
              <Button type="button" variant="outline" size="sm" onClick={() => fileInputRef.current?.click()}>
                <Upload className="size-4" /> Upload .pub
              </Button>
            </div>
            <div className="space-y-1">
              <Label htmlFor="kp-imp-name">Key pair name</Label>
              <Input
                id="kp-imp-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="wiz-pop-os-ed25519"
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="kp-pub">Public key</Label>
              <Textarea
                id="kp-pub"
                value={publicKey}
                onChange={(e) => setPublicKey(e.target.value)}
                rows={4}
                className="font-mono text-xs"
                required
              />
            </div>
            {error ? <p className="text-sm text-destructive">{error}</p> : null}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
                Cancel
              </Button>
              <Button type="submit" className={CREATE_BTN} disabled={busy || !publicKey.trim()}>
                {busy ? 'Importing…' : 'Import key pair'}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
