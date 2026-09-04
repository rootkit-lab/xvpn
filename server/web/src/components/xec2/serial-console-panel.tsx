import { useEffect, useRef, useState } from 'react'
import { fetchWsToken } from '@/lib/api'
import { serialConsoleWsBase } from '@/lib/product-host'
import { ConsoleChrome } from './console-chrome'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'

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
  const [status, setStatus] = useState<'idle' | 'connecting' | 'ready' | 'error'>('idle')
  const [error, setError] = useState('')
  const terminalRef = useRef<HTMLDivElement>(null)
  const wsRef = useRef<WebSocket | null>(null)
  const termInstanceRef = useRef<Terminal | null>(null)
  const fitAddonRef = useRef<FitAddon | null>(null)
  const page = layout === 'page'

  useEffect(() => {
    if (!open || !terminalRef.current) return

    const term = new Terminal({
      cursorBlink: true,
      theme: {
        background: '#000000',
        foreground: '#34d399', // emerald-400 equivalent for that retro look
        cursor: '#34d399',
      },
      fontFamily: 'monospace',
      fontSize: page ? 13 : 12,
      lineHeight: 1.2,
      scrollback: 5000,
    })
    
    const fitAddon = new FitAddon()
    term.loadAddon(fitAddon)
    
    term.open(terminalRef.current)
    
    // Fit needs to run after rendering, using a small timeout or resize observer
    requestAnimationFrame(() => {
      try {
        fitAddon.fit()
      } catch {
        // ignore if terminal is hidden
      }
    })

    termInstanceRef.current = term
    fitAddonRef.current = fitAddon

    const resizeObserver = new ResizeObserver(() => {
      requestAnimationFrame(() => {
        try {
          fitAddon.fit()
        } catch {
          // ignore resize errors when hidden
        }
      })
    })
    resizeObserver.observe(terminalRef.current)

    return () => {
      resizeObserver.disconnect()
      term.dispose()
      termInstanceRef.current = null
      fitAddonRef.current = null
    }
  }, [open, page])

  useEffect(() => {
    if (!open) {
      wsRef.current?.close()
      wsRef.current = null
      setStatus('idle')
      setError('')
      termInstanceRef.current?.clear()
      return
    }

    let cancelled = false
    setStatus('connecting')
    setError('')
    termInstanceRef.current?.clear()
    termInstanceRef.current?.write('Connecting…\r\n')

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
        const term = termInstanceRef.current
        if (typeof ev.data === 'string') {
          try {
            const msg = JSON.parse(ev.data) as { type?: string; payload?: string }
            if (msg.type === 'ready') {
              setStatus('ready')
              term?.clear()
              term?.writeln(`\r\n[serial console connected: ${msg.payload || instanceName}]\r\n`)
              return
            }
            if (msg.type === 'error') {
              setStatus('error')
              setError(msg.payload || 'erro')
              return
            }
          } catch {
            term?.write(ev.data)
          }
          return
        }
        
        // binary data is the PTY stream
        if (ev.data instanceof ArrayBuffer) {
          term?.write(new Uint8Array(ev.data))
        }
      }
      ws.onerror = () => {
        if (cancelled) return
        setStatus('error')
        setError('WebSocket falhou — ligue a XVPN e aceda via *.corp.ihuull.com')
      }
      ws.onclose = () => {
        if (cancelled) return
        setStatus((s) => (s === 'ready' ? 'idle' : s))
        termInstanceRef.current?.writeln('\r\n[serial console disconnected]')
      }
    })()

    return () => {
      cancelled = true
      wsRef.current?.close()
      wsRef.current = null
    }
  }, [open, instanceId, instanceName])

  // Hook terminal input -> WebSocket
  useEffect(() => {
    const term = termInstanceRef.current
    if (!term) return
    const disposable = term.onData((data) => {
      const ws = wsRef.current
      if (ws && ws.readyState === WebSocket.OPEN && status === 'ready') {
        // Send raw input to WebSocket
        ws.send(data)
      }
    })
    return () => disposable.dispose()
  }, [status])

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
        
        <div 
          ref={terminalRef} 
          className={
            page
              ? 'min-h-0 flex-1 overflow-hidden rounded-md border border-white/8 bg-black p-2'
              : 'h-[300px] overflow-hidden rounded-md border border-white/8 bg-black p-2'
          }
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