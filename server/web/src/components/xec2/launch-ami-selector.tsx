import { useMemo, useState } from 'react'
import type { XEC2Image } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'
import {
  isFreeTierPlan,
  isWindowsOs,
  loadRecentAmiIds,
  quickStartImageIds,
  type AmiTab,
} from './helpers'

function tileLabel(img: XEC2Image): string {
  const n = img.name.toLowerCase()
  if (n.includes('ubuntu')) return 'Ubuntu'
  if (isWindowsOs(img.os_type)) return 'Windows'
  if (n.includes('debian')) return 'Debian'
  if (n.includes('fedora')) return 'Fedora'
  if (n.includes('alpine')) return 'Alpine'
  if (n.includes('kali')) return 'Kali'
  if (n.includes('parrot')) return 'Parrot'
  if (n.includes('pop')) return 'Pop!_OS'
  if (n.includes('router')) return 'RouterOS'
  return img.name.split(' ')[0] || img.image_id
}

export function LaunchAmiSelector({
  images,
  imageId,
  planName,
  onSelect,
}: {
  images: XEC2Image[]
  imageId: string
  planName: string
  onSelect: (id: string) => void
}) {
  const [tab, setTab] = useState<AmiTab>('quick')
  const quickIds = quickStartImageIds()
  const recents = loadRecentAmiIds()

  const quickImages = useMemo(
    () =>
      quickIds
        .map((id) => images.find((img) => img.image_id === id))
        .filter((img): img is XEC2Image => !!img),
    [images, quickIds],
  )

  const recentImages = useMemo(
    () =>
      recents
        .map((id) => images.find((img) => img.image_id === id))
        .filter((img): img is XEC2Image => !!img),
    [images, recents],
  )

  const showFreeTier = isFreeTierPlan(planName)

  function renderTiles(list: XEC2Image[]) {
    if (list.length === 0) {
      return <p className="text-sm text-muted-foreground">Nenhuma imagem recente.</p>
    }
    return (
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
        {list.map((img) => {
          const active = imageId === img.image_id
          const win = isWindowsOs(img.os_type)
          return (
            <button
              key={img.image_id}
              type="button"
              onClick={() => onSelect(img.image_id)}
              className={cn(
                'rounded-lg border px-3 py-3 text-left transition-colors',
                active
                  ? 'border-primary bg-primary/10 ring-1 ring-primary/40'
                  : 'border-white/10 hover:border-white/25 hover:bg-white/5',
              )}
            >
              <div className="flex items-start justify-between gap-2">
                <span className="text-sm font-semibold leading-tight">{tileLabel(img)}</span>
                {showFreeTier && !win ? (
                  <Badge variant="secondary" className="text-[10px]">
                    Free tier
                  </Badge>
                ) : win ? (
                  <Badge variant="outline">Windows</Badge>
                ) : null}
              </div>
              <p className="mt-1 text-[11px] leading-snug text-muted-foreground">{img.name}</p>
              <p className="mt-1 font-mono text-[10px] text-muted-foreground">
                {img.image_id}
                {img.version ? ` · ${img.version}` : ''}
              </p>
            </button>
          )
        })}
      </div>
    )
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap gap-2 text-sm">
        <button
          type="button"
          className={cn(
            'rounded border px-3 py-1',
            tab === 'recents' ? 'border-primary bg-primary/10' : 'border-border',
          )}
          onClick={() => setTab('recents')}
        >
          Recents
        </button>
        <button
          type="button"
          className={cn(
            'rounded border px-3 py-1',
            tab === 'quick' ? 'border-primary bg-primary/10' : 'border-border',
          )}
          onClick={() => setTab('quick')}
        >
          Quick Start
        </button>
      </div>

      {tab === 'quick' ? renderTiles(quickImages) : renderTiles(recentImages)}

      <div className="space-y-1 border-t border-border/60 pt-3">
        <Label htmlFor="launch-ami-select">AMI (all images)</Label>
        <select
          id="launch-ami-select"
          className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
          value={imageId}
          onChange={(e) => onSelect(e.target.value)}
        >
          {images.length === 0 ? (
            <option value="">Nenhuma imagem</option>
          ) : (
            images.map((img) => (
              <option key={img.image_id} value={img.image_id}>
                {img.name}
                {img.version ? ` (${img.version})` : ''} — {img.image_id}
              </option>
            ))
          )}
        </select>
      </div>
    </div>
  )
}
