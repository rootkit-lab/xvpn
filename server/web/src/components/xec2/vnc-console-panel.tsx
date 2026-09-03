import { useEffect, useRef, useState } from 'react'
import RFB from '@novnc/novnc'
import { fetchWsToken } from '@/lib/api'
import { serialConsoleWsBase } from '@/lib/product-host'
import { Button } from '@/components/ui/button'

export type VncPreset = 'quality' | 'balanced' | 'fast'

type PresetConfig = {
  qualityLevel: number
  compressionLevel: number
  resizeSession: boolean
  clipViewport: boolean
}

/** Defaults tuned for corp VPN / high-latency links (Fast). */
export const VNC_PRESETS: Record<VncPreset, PresetConfig> = {
  quality: { qualityLevel: 8, compressionLevel: 2, resizeSession: true, clipViewport: false },
  balanced: { qualityLevel: 5, compressionLevel: 4, resizeSession: true, clipViewport: false },
  fast: { qualityLevel: 2, compressionLevel: 7, resizeSession: false, clipViewport: true },
}

const PRESET_LABELS: Record<VncPreset, string> = {
  quality: 'Quality',
  balanced: 'Balanced',
  fast: 'Fast (VPN)',
}

function applyVncPreset(rfb: RFB, preset: VncPreset) {
  const cfg = VNC_PRESETS[preset]
  rfb.viewOnly = false
  rfb.scaleViewport = true
  rfb.focusOnClick = true
  rfb.qualityLevel = cfg.qualityLevel
  rfb.compressionLevel = cfg.compressionLevel
  rfb.resizeSession = cfg.resizeSession
  rfb.clipViewport = cfg.clipViewport
}

export function VncConsolePanel({
  instanceId,
  instanceName,
  open,
  onClose,
  layout = 'inline',
}: {
  instanceId: number
  instanceName: string
  open: boolean
  onClose: () => void
  layout?: 'inline' | 'page'
}) {
  const [status, setStatus] = useState<'idle' | 'connecting' | 'ready' | 'error'>('idle')
  const [error, setError] = useState('')
  const [preset, setPreset] = useState<VncPreset>('fast')
  const screenRef = useRef<HTMLDivElement>(null)
  const rfbRef = useRef<RFB | null>(null)
  const presetRef = useRef<VncPreset>(preset)
  const page = layout === 'page'

  useEffect(() => {
    presetRef.current = preset
    if (rfbRef.current) {
      applyVncPreset(rfbRef.current, preset)
    }
  }, [preset])

  useEffect(() => {
    if (!open) {
      rfbRef.current?.disconnect()
      rfbRef.current = null
      setStatus('idle')
      setError('')
      return
    }
    let cancelled = false
    setStatus('connecting')
    setError('')
    void (async () => {
      const token = await fetchWsToken()
      if (cancelled) return
      if (!token) {
        setStatus('error')
        setError('Sessão expirada — faça login de novo')
        return
      }
      const base = serialConsoleWsBase()
      const wsProto = base.startsWith('https:') ? 'wss:' : 'ws:'
      const wsHost = base.replace(/^https?:\/\//, '')
      const ws = new WebSocket(`${wsProto}//${wsHost}/api/v1/xec2/instances/${instanceId}/vnc/ws`)
      ws.binaryType = 'arraybuffer'
      ws.onopen = () => ws.send(JSON.stringify({ type: 'auth', token }))
      ws.onmessage = (ev) => {
        if (typeof ev.data !== 'string') return
        try {
          const msg = JSON.parse(ev.data) as { type?: string; payload?: string }
          if (msg.type === 'ready') {
            ws.send(JSON.stringify({ type: 'go' }))
            if (screenRef.current && !rfbRef.current) {
              const rfb = new RFB(screenRef.current, ws, { wsProtocols: [] })
              applyVncPreset(rfb, presetRef.current)
              rfbRef.current = rfb
              setStatus('ready')
            }
            return
          }
          if (msg.type === 'error') {
            setStatus('error')
            setError(msg.payload || 'erro')
          }
        } catch {
          /* ignore */
        }
      }
      ws.onerror = () => {
        if (!cancelled) {
          setStatus('error')
          setError('WebSocket falhou — VPN + *.corp.ihuull.com')
        }
      }
    })()
    return () => {
      cancelled = true
      rfbRef.current?.disconnect()
      rfbRef.current = null
    }
  }, [open, instanceId])

  if (!open) return null
  return (
    <div
      className={
        page
          ? 'flex h-full min-h-0 flex-col gap-2 bg-black p-3'
          : 'space-y-2 rounded-lg border border-white/10 bg-black/60 p-3'
      }
    >
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-2">
        <p className="font-mono text-xs text-muted-foreground">
          VNC · {instanceName} · {status}
        </p>
        <div className="flex flex-wrap items-center gap-1">
          {(Object.keys(PRESET_LABELS) as VncPreset[]).map((key) => (
            <Button
              key={key}
              type="button"
              size="sm"
              variant={preset === key ? 'default' : 'outline'}
              className={preset === key ? 'bg-[#ff9900] text-black hover:bg-[#e88b00]' : undefined}
              onClick={() => setPreset(key)}
            >
              {PRESET_LABELS[key]}
            </Button>
          ))}
          <Button type="button" size="sm" variant="outline" onClick={onClose}>
            Close
          </Button>
        </div>
      </div>
      {preset === 'fast' ? (
        <p className="shrink-0 text-xs text-muted-foreground">
          VPN: Fast reduz qualidade JPEG. Para uso diário, preferir RDP após definir a password
          Administrator.
        </p>
      ) : null}
      {error ? <p className="shrink-0 text-sm text-destructive">{error}</p> : null}
      <div
        ref={screenRef}
        className={
          page
            ? 'relative min-h-0 flex-1 overflow-hidden rounded border border-white/10 bg-black'
            : 'relative flex h-64 w-full items-center justify-center rounded border border-white/10 bg-black'
        }
      >
        {status === 'connecting' ? (
          <span className="absolute inset-0 flex items-center justify-center text-xs text-muted-foreground">
            Connecting…
          </span>
        ) : null}
      </div>
    </div>
  )
}
