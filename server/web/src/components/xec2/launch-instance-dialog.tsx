import { useEffect, useMemo, useState } from 'react'
import type { XEC2Image, XEC2KeyPair, XEC2Plan } from '@/lib/api'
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
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import {
  isWindowsOs,
  pickWindowsSafePlan,
  planMemoryMb,
  planSupportsWindows,
  userDataPlaceholder,
} from './helpers'

export type LaunchInstancePayload = {
  name: string
  plan_name: string
  os_type: string
  hostname?: string
  image_id?: string
  user_data?: string
  ssh_key_id?: number
}

export function LaunchInstanceDialog({
  open,
  onOpenChange,
  plans,
  images,
  keys,
  busy,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  plans: XEC2Plan[]
  images: XEC2Image[]
  keys: XEC2KeyPair[]
  busy?: boolean
  onSubmit: (payload: LaunchInstancePayload) => Promise<void>
}) {
  const [name, setName] = useState('')
  const [planName, setPlanName] = useState('ec2.micro')
  const [imageId, setImageId] = useState('')
  const [hostname, setHostname] = useState('')
  const [userData, setUserData] = useState('')
  const [sshKeyId, setSshKeyId] = useState('')
  const [error, setError] = useState('')

  const selectedImage = images.find((img) => img.image_id === imageId)
  const osType = selectedImage?.os_type || 'linux'
  const windows = isWindowsOs(osType)

  useEffect(() => {
    if (!open) return
    setName('')
    setPlanName(plans[0]?.name || 'ec2.micro')
    setImageId(images[0]?.image_id || '')
    setHostname('')
    setUserData('')
    setSshKeyId('')
    setError('')
  }, [open, plans, images])

  useEffect(() => {
    if (!windows) return
    setPlanName((cur) => pickWindowsSafePlan(plans, cur))
  }, [windows, plans])

  const placeholder = useMemo(() => userDataPlaceholder(osType), [osType])

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setError('')
    if (!name.trim()) {
      setError('Nome obrigatório')
      return
    }
    if (windows && !planSupportsWindows(plans.find((p) => p.name === planName))) {
      setError('Windows requer plano com ≥ 4 GB RAM (ec2.small+)')
      return
    }
    try {
      await onSubmit({
        name: name.trim(),
        plan_name: planName,
        os_type: osType,
        hostname: hostname.trim() || undefined,
        image_id: imageId || undefined,
        user_data: userData.trim() || undefined,
        ssh_key_id: sshKeyId ? Number(sshKeyId) : undefined,
      })
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Launch instance</DialogTitle>
          <DialogDescription>
            Nome, imagem (AMI), tipo de instância, chave SSH e user-data — fluxo estilo AWS EC2.
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={(e) => void handleSubmit(e)} className="grid gap-4">
          <div className="space-y-1">
            <Label htmlFor="launch-name">Name</Label>
            <Input
              id="launch-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="my-instance"
              required
              autoFocus
            />
          </div>

          <div className="space-y-2">
            <Label>Application and OS Images (AMI)</Label>
            <div className="grid gap-2 sm:grid-cols-3">
              {images.length === 0 ? (
                <p className="text-sm text-muted-foreground sm:col-span-3">Nenhuma imagem disponível.</p>
              ) : (
                images.map((img) => {
                  const active = imageId === img.image_id
                  const win = isWindowsOs(img.os_type)
                  return (
                    <button
                      key={img.image_id}
                      type="button"
                      onClick={() => setImageId(img.image_id)}
                      className={cn(
                        'rounded-lg border px-3 py-3 text-left transition-colors',
                        active
                          ? 'border-primary bg-primary/10'
                          : 'border-white/10 hover:border-white/25 hover:bg-white/5',
                      )}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <span className="text-sm font-medium leading-tight">{img.name}</span>
                        {win ? <Badge variant="outline">Windows</Badge> : <Badge variant="secondary">Linux</Badge>}
                      </div>
                      <p className="mt-1 font-mono text-[11px] text-muted-foreground">
                        {img.os_type}
                        {img.version ? ` · ${img.version}` : ''}
                      </p>
                    </button>
                  )
                })
              )}
            </div>
          </div>

          <div className="space-y-1">
            <Label htmlFor="launch-plan">Instance type</Label>
            <select
              id="launch-plan"
              className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
              value={planName}
              onChange={(e) => setPlanName(e.target.value)}
            >
              {(plans.length ? plans : [{ name: 'ec2.micro', vcpu: 1, memory_mb: 2048, disk_gb: 40, os_types: [] }]).map(
                (p) => {
                  const blocked = windows && !planSupportsWindows(p)
                  return (
                    <option key={p.name} value={p.name} disabled={blocked}>
                      {p.name} · {p.vcpu} vCPU · {planMemoryMb(p)} MB · {p.disk_gb} GB
                      {blocked ? ' (Requer ≥ 4 GB para Windows)' : ''}
                    </option>
                  )
                },
              )}
            </select>
            {windows ? (
              <p className="text-xs text-amber-400">
                Windows Server exige ≥ 4 GB RAM — planos nano/micro ficam desabilitados; plano mínimo sugerido:{' '}
                <span className="font-mono">ec2.small</span>.
              </p>
            ) : null}
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <Label htmlFor="launch-host">Hostname (opcional)</Label>
              <Input
                id="launch-host"
                value={hostname}
                onChange={(e) => setHostname(e.target.value)}
                placeholder="opcional"
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="launch-key">Key pair (SSH)</Label>
              <select
                id="launch-key"
                className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                value={sshKeyId}
                onChange={(e) => setSshKeyId(e.target.value)}
              >
                <option value="">(nenhuma)</option>
                {keys.map((k) => (
                  <option key={k.id} value={String(k.id)}>
                    {k.name} · {k.fingerprint}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="space-y-1">
            <Label htmlFor="launch-ud">User data — optional</Label>
            <Textarea
              id="launch-ud"
              value={userData}
              onChange={(e) => setUserData(e.target.value)}
              rows={5}
              placeholder={placeholder}
              className="font-mono text-xs"
            />
          </div>

          {error ? <p className="text-sm text-destructive">{error}</p> : null}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={!!busy || !name.trim()}
              className="bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black"
            >
              {busy ? 'Launching…' : 'Launch instance'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
