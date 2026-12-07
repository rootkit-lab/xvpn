import { useEffect, useState } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { api } from '@/lib/api'
import { SerialConsolePanel } from '@/components/xec2/serial-console-panel'
import { VncConsolePanel } from '@/components/xec2/vnc-console-panel'

function useConsoleInstance() {
  const { id } = useParams()
  const instanceId = Number(id)
  const [name, setName] = useState(Number.isFinite(instanceId) ? `i-${instanceId}` : 'instance')
  const [vncAvailable, setVncAvailable] = useState(false)
  const [guestStatus, setGuestStatus] = useState<string | null>(null)

  useEffect(() => {
    if (!Number.isFinite(instanceId) || instanceId <= 0) return
    let cancelled = false
    let timer: ReturnType<typeof setTimeout> | undefined

    async function tick() {
      try {
        const inst = await api.getXEC2Instance(instanceId)
        if (cancelled) return
        if (inst.name) setName(inst.name)
        setGuestStatus(inst.status || null)
      } catch {
        if (!cancelled) setGuestStatus(null)
      }
      try {
        const info = await api.getXEC2Console(instanceId)
        if (!cancelled) setVncAvailable(!!info.vnc?.available)
      } catch {
        if (!cancelled) setVncAvailable(false)
      }
    }

    void (async () => {
      await tick()
      const poll = () => {
        timer = setTimeout(() => {
          void tick().then(() => {
            if (!cancelled) poll()
          })
        }, 3000)
      }
      poll()
    })()

    return () => {
      cancelled = true
      if (timer) clearTimeout(timer)
    }
  }, [instanceId])

  return {
    instanceId,
    name,
    vncAvailable,
    guestStatus,
    valid: Number.isFinite(instanceId) && instanceId > 0,
  }
}

function closeOrBack() {
  if (window.history.length > 1) {
    window.history.back()
    return
  }
  window.close()
}

/** Full-viewport serial console popout (no portal chrome). */
export function XEC2SerialConsolePage() {
  const { instanceId, name, vncAvailable, valid } = useConsoleInstance()
  useEffect(() => {
    document.title = `Serial · ${name}`
  }, [name])
  if (!valid) {
    return <p className="p-4 text-sm text-destructive">Instância inválida</p>
  }
  return (
    <div className="h-screen w-screen overflow-hidden bg-zinc-950 text-foreground">
      <SerialConsolePanel
        instanceId={instanceId}
        instanceName={name}
        open
        layout="page"
        vncAvailable={vncAvailable}
        onClose={closeOrBack}
      />
    </div>
  )
}

/** Full-viewport noVNC popout (no portal chrome). Supports ?wait=1 / pending → Booting… */
export function XEC2VncConsolePage() {
  const { instanceId, name, valid, guestStatus } = useConsoleInstance()
  const [search] = useSearchParams()
  const waitBoot = search.get('wait') === '1'

  useEffect(() => {
    document.title = `VNC · ${name}`
  }, [name])

  if (!valid) {
    return <p className="p-4 text-sm text-destructive">Instância inválida</p>
  }

  const ready = guestStatus === 'running'
  const loading = guestStatus === null
  const booting = guestStatus === 'pending' || (waitBoot && loading)
  const blocked =
    guestStatus !== null &&
    guestStatus !== 'pending' &&
    guestStatus !== 'running'

  return (
    <div className="h-screen w-screen overflow-hidden bg-zinc-950 text-foreground">
      {loading && !waitBoot && !ready ? (
        <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
          A carregar estado da instância…
        </div>
      ) : null}
      {booting && !ready ? (
        <div
          className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center"
          data-testid="xvdi-vnc-booting"
        >
          <p className="hud-label text-muted-foreground/70">XVDI</p>
          <h1 className="font-display text-xl font-semibold tracking-tight">Booting…</h1>
          <p className="max-w-md text-sm text-muted-foreground">
            A estação <span className="font-mono text-foreground">{name}</span> ainda está a
            iniciar (status: {guestStatus ?? '…'}). A consola VNC liga automaticamente quando
            estiver <span className="font-mono">running</span>.
          </p>
        </div>
      ) : null}
      {blocked ? (
        <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
          <h1 className="font-display text-xl font-semibold tracking-tight">Consola indisponível</h1>
          <p className="text-sm text-muted-foreground">
            Status actual: <span className="font-mono">{guestStatus}</span>. Inicie a estação e
            tente de novo.
          </p>
          <button
            type="button"
            className="text-sm underline"
            onClick={closeOrBack}
          >
            Fechar
          </button>
        </div>
      ) : null}
      {ready ? (
        <VncConsolePanel
          instanceId={instanceId}
          instanceName={name}
          open
          layout="page"
          vncAvailable
          onClose={closeOrBack}
        />
      ) : null}
    </div>
  )
}
