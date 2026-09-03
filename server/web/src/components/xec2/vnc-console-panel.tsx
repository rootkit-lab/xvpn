import { useEffect, useRef, useState } from 'react'
import RFB from '@novnc/novnc'
import { ensureAccessToken } from '@/lib/api'
import { serialConsoleWsBase } from '@/lib/product-host'
import { Button } from '@/components/ui/button'

export function VncConsolePanel({
  instanceId,
  instanceName,
  open,
  onClose,
}: {
  instanceId: number
  instanceName: string
  open: boolean
  onClose: () => void
}) {
  const [status, setStatus] = useState<'idle' | 'connecting' | 'ready' | 'error'>('idle')
  const [error, setError] = useState('')
  const screenRef = useRef<HTMLDivElement>(null)
  const rfbRef = useRef<RFB | null>(null)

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
      const token = await ensureAccessToken()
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
              rfb.scaleViewport = true
              rfb.resizeSession = true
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
    }
  }, [open, instanceId])

  if (!open) return null
  return (
    <div className="space-y-2 rounded-lg border border-white/10 bg-black/60 p-3">
      <div className="flex justify-between gap-2">
        <p className="font-mono text-xs text-muted-foreground">
          VNC · {instanceName} · {status}
        </p>
        <Button type="button" size="sm" variant="outline" onClick={onClose}>
          Close
        </Button>
      </div>
      {error ? <p className="text-sm text-destructive">{error}</p> : null}
      <div ref={screenRef} className="flex h-64 w-full items-center justify-center rounded border border-white/10 bg-black">
        {status === 'connecting' ? <span className="text-xs text-muted-foreground">Connecting…</span> : null}
      </div>
    </div>
  )
}
