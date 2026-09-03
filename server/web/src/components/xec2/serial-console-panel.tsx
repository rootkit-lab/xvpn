import { useEffect, useRef, useState } from 'react'
import { ensureAccessToken } from '@/lib/api'
import { serialConsoleWsBase } from '@/lib/product-host'
import { Button } from '@/components/ui/button'

/** Browser serial console over authenticated WebSocket → virsh console. */
export function SerialConsolePanel({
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
  const [log, setLog] = useState('')
  const [status, setStatus] = useState<'idle' | 'connecting' | 'ready' | 'error'>('idle')
  const [error, setError] = useState('')
  const preRef = useRef<HTMLPreElement>(null)
  const wsRef = useRef<WebSocket | null>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    if (!open) {
      wsRef.current?.close()
      wsRef.current = null
      setStatus('idle')
      setLog('')
      setError('')
      return
    }

    let cancelled = false
    setStatus('connecting')
    setLog('')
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
      const ws = new WebSocket(
        `${wsProto}//${wsHost}/api/v1/xec2/instances/${instanceId}/console/ws`,
      )
      ws.binaryType = 'arraybuffer'
      wsRef.current = ws

      ws.onopen = () => {
        ws.send(JSON.stringify({ type: 'auth', token }))
      }
      ws.onmessage = (ev) => {
        if (typeof ev.data === 'string') {
          try {
            const msg = JSON.parse(ev.data) as { type?: string; payload?: string }
            if (msg.type === 'ready') {
              setStatus('ready')
              setLog((prev) => prev + `\r\n[serial console connected: ${msg.payload || instanceName}]\r\n`)
              return
            }
            if (msg.type === 'error') {
              setStatus('error')
              setError(msg.payload || 'erro')
              return
            }
          } catch {
            setLog((prev) => prev + ev.data)
          }
          return
        }
        const text = new TextDecoder().decode(ev.data as ArrayBuffer)
        setLog((prev) => prev + text)
      }
      ws.onerror = () => {
        if (cancelled) return
        setStatus('error')
        setError('WebSocket falhou — ligue a XVPN e aceda via *.corp.ihuull.com')
      }
      ws.onclose = () => {
        if (cancelled) return
        setStatus((s) => (s === 'ready' ? 'idle' : s))
      }
    })()

    return () => {
      cancelled = true
      wsRef.current?.close()
      wsRef.current = null
    }
  }, [open, instanceId, instanceName])

  useEffect(() => {
    preRef.current?.scrollTo({ top: preRef.current.scrollHeight })
  }, [log])

  function sendInput(raw: string) {
    const ws = wsRef.current
    if (!ws || ws.readyState !== WebSocket.OPEN || status !== 'ready') return
    ws.send(raw)
  }

  if (!open) return null

  return (
    <div className="space-y-2 rounded-lg border border-white/10 bg-black/60 p-3">
      <div className="flex items-center justify-between gap-2">
        <p className="font-mono text-xs text-muted-foreground">
          Serial console · {instanceName} · {status}
        </p>
        <Button type="button" size="sm" variant="outline" onClick={onClose}>
          Close
        </Button>
      </div>
      {error ? <p className="text-sm text-destructive">{error}</p> : null}
      <pre
        ref={preRef}
        className="max-h-64 overflow-auto whitespace-pre-wrap break-all font-mono text-[12px] leading-5 text-emerald-400/90"
      >
        {log || (status === 'connecting' ? 'Connecting…' : '')}
      </pre>
      <textarea
        ref={inputRef}
        className="min-h-[64px] w-full rounded-md border border-input bg-transparent px-2 py-1 font-mono text-xs"
        placeholder={status === 'ready' ? 'Type and press Enter to send (Ctrl+Enter = newline)' : 'Aguardando ligação…'}
        disabled={status !== 'ready'}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.ctrlKey && !e.shiftKey) {
            e.preventDefault()
            const v = e.currentTarget.value
            sendInput(v + '\n')
            e.currentTarget.value = ''
          }
        }}
      />
      <p className="text-[11px] text-muted-foreground">
        Só via VPN/portal corp. Credenciais do guest (login getty) dependem da imagem — Alpine cloud costuma usar user{' '}
        <code className="text-foreground">alpine</code> se cloud-init configurou chave; sem chave, inject ou login local.
      </p>
    </div>
  )
}
