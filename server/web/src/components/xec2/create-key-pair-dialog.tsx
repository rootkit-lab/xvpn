import { useEffect, useState } from 'react'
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

export function CreateKeyPairDialog({
  open,
  onOpenChange,
  onCreated,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (keyId: number) => void
}) {
  const [name, setName] = useState('')
  const [publicKey, setPublicKey] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!open) return
    setName('')
    setPublicKey('')
    setError('')
  }, [open])

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    if (!name.trim()) {
      setError('Nome obrigatório')
      return
    }
    if (!publicKey.trim()) {
      setError('Chave pública SSH obrigatória')
      return
    }
    setBusy(true)
    try {
      const kp = await api.createXEC2KeyPair({
        name: name.trim(),
        public_key: publicKey.trim(),
      })
      toast.success('Key pair criado')
      onCreated(kp.id)
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Falha ao criar key pair')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Create key pair</DialogTitle>
          <DialogDescription>
            Importe uma chave pública SSH existente. Geração de par no browser chega em{' '}
            <span className="font-mono text-xs">#137</span> (P3).
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={(e) => void handleSubmit(e)} className="grid gap-4">
          <div className="space-y-1">
            <Label htmlFor="kp-name">Key pair name</Label>
            <Input
              id="kp-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="my-key"
              required
              autoFocus
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="kp-pub">Public key</Label>
            <Textarea
              id="kp-pub"
              value={publicKey}
              onChange={(e) => setPublicKey(e.target.value)}
              rows={4}
              placeholder="ssh-ed25519 AAAA… user@host"
              className="font-mono text-xs"
              required
            />
          </div>
          {error ? <p className="text-sm text-destructive">{error}</p> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy}>
              {busy ? 'Creating…' : 'Create key pair'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
