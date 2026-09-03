import { useState } from 'react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import type { LaunchContainerPayload } from './launch-types'
import { CONTAINER_IMAGES } from './helpers'

const IMAGES = CONTAINER_IMAGES.map((img) => img.id)
const NETWORKS = [
  { value: 'vpn', label: 'VPN only' },
  { value: 'public', label: 'Public + VPN' },
] as const

export function LaunchContainerDialog({
  open,
  onOpenChange,
  busy,
  onSubmit,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  busy?: boolean
  onSubmit: (payload: LaunchContainerPayload) => Promise<void>
}) {
  const [name, setName] = useState('')
  const [image, setImage] = useState<string>(IMAGES[0])
  const [network, setNetwork] = useState<'vpn' | 'public'>('vpn')
  const [err, setErr] = useState('')

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setErr('')
    const trimmed = name.trim().toLowerCase()
    if (!trimmed) {
      setErr('Nome obrigatório')
      return
    }
    try {
      await onSubmit({
        name: trimmed,
        image: image || undefined,
        network: network || undefined,
      })
      setName('')
      onOpenChange(false)
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : String(ex))
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Launch container</DialogTitle>
          <DialogDescription>
            Cria um XContainer no cliente (FQDN nome.container.ihuull.com).
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={(e) => void handleSubmit(e)} className="flex flex-col gap-4">
          <div className="space-y-1.5">
            <Label htmlFor="xc-launch-name">Name</Label>
            <Input
              id="xc-launch-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="my-app"
              autoFocus
              required
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="xc-launch-image">Image</Label>
            <select
              id="xc-launch-image"
              className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
              value={image}
              onChange={(e) => setImage(e.target.value)}
            >
              {IMAGES.map((img) => (
                <option key={img} value={img}>
                  {img}
                </option>
              ))}
            </select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="xc-launch-net">Network</Label>
            <select
              id="xc-launch-net"
              className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
              value={network}
              onChange={(e) => setNetwork(e.target.value as 'vpn' | 'public')}
            >
              {NETWORKS.map((n) => (
                <option key={n.value} value={n.value}>
                  {n.label}
                </option>
              ))}
            </select>
          </div>
          {err ? <p className="text-sm text-destructive">{err}</p> : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={busy || !name.trim()}
              className="bg-[#ff9900] text-black hover:bg-[#e88b00] hover:text-black"
            >
              {busy ? 'Launching…' : 'Launch'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
