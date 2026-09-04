import { useEffect, useRef, useState } from 'react'
import { fetchWsToken } from '@/lib/api'
import { serialConsoleWsBase } from '@/lib/product-host'
import { ConsoleChrome } from './console-chrome'

/** Browser serial console over authenticated WebSocket → virsh console. */
export function SerialConsolePanel({
  instanceId,
  instanceName,
  open,
  onClose,
  layout = 'inline',
  vncAvailable = false,
}: {
  instanceId: number
  instanceName: string
  open: boolean
  onClose: () => void
  layout?: 'inline' | 'page'
  /** When true, chrome shows Serial|VNC toggle (page layout). */
  vncAvailable?: boolean
}) {
  const [log, setLog] = useState('')
  const [status, setStatus] = useState<'idle' | 'connecting' | 'ready' | 'error'>('idle')
  const [error, setError] = useState('')
  const preRef = useRef<HTMLPreElement>(null)
  const wsRef = useRef<WebSocket | null>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const page = layout === 'page'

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
    <div
      className={
        page
          ? 'flex h-full min-h-0 flex-col bg-zinc-950 text-foreground'
          : 'space-y-0 overflow-hidden rounded-lg border border-white/10 bg-zinc-950/80'
      }
    >
      <ConsoleChrome
        kind="console"
        instanceId={instanceId}
        instanceName={instanceName}
        status={status}
        vncAvailable={page ? vncAvailable : false}
        onClose={onClose}
      />
      <div className={page ? 'flex min-h-0 flex-1 flex-col gap-3 p-4' : 'space-y-3 p-3'}>
        {error ? <p className="shrink-0 text-sm text-destructive">{error}</p> : null}
        <pre
          ref={preRef}
          className={
            page
              ? 'min-h-0 flex-1 overflow-auto whitespace-pre-wrap break-all rounded-md border border-white/8 bg-black px-3 py-3 font-mono text-[13px] leading-6 text-emerald-400/90'
              : 'max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-md border border-white/8 bg-black px-3 py-2 font-mono text-[12px] leading-5 text-emerald-400/90'
          }
        >
          {log || (status === 'connecting' ? 'Connecting…' : '')}
        </pre>
        <textarea
          ref={inputRef}
          className="field-glass min-h-[72px] w-full shrink-0 rounded-[12px] px-3 py-2 font-mono text-xs outline-none placeholder:text-muted-foreground disabled:opacity-50"
          placeholder={
            status === 'ready'
              ? 'Type and press Enter to send (Ctrl+Enter = newline)'
              : 'Aguardando ligação…'
          }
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
        {!page ? (
          <p className="text-[11px] text-muted-foreground">
            Só via VPN/portal corp. Credenciais do guest (login getty) dependem da imagem — Alpine cloud
            costuma usar user <code className="text-foreground">alpine</code> se cloud-init configurou
            chave; sem chave, inject ou login local.
          </p>
        ) : null}
      </div>
    </div>
  )
}
