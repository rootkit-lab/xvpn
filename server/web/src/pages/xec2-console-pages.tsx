import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'
import { api } from '@/lib/api'
import { SerialConsolePanel } from '@/components/xec2/serial-console-panel'
import { VncConsolePanel } from '@/components/xec2/vnc-console-panel'

function useConsoleInstance() {
  const { id } = useParams()
  const instanceId = Number(id)
  const [name, setName] = useState(Number.isFinite(instanceId) ? `i-${instanceId}` : 'instance')

  useEffect(() => {
    if (!Number.isFinite(instanceId) || instanceId <= 0) return
    let cancelled = false
    void (async () => {
      try {
        const inst = await api.getXEC2Instance(instanceId)
        if (!cancelled && inst.name) setName(inst.name)
      } catch {
        /* keep fallback name */
      }
    })()
    return () => {
      cancelled = true
    }
  }, [instanceId])

  return { instanceId, name, valid: Number.isFinite(instanceId) && instanceId > 0 }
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
  const { instanceId, name, valid } = useConsoleInstance()
  useEffect(() => {
    document.title = `Serial · ${name}`
  }, [name])
  if (!valid) {
    return <p className="p-4 text-sm text-destructive">Instância inválida</p>
  }
  return (
    <div className="h-screen w-screen overflow-hidden bg-black text-foreground">
      <SerialConsolePanel
        instanceId={instanceId}
        instanceName={name}
        open
        layout="page"
        onClose={closeOrBack}
      />
    </div>
  )
}

/** Full-viewport noVNC popout (no portal chrome). */
export function XEC2VncConsolePage() {
  const { instanceId, name, valid } = useConsoleInstance()
  useEffect(() => {
    document.title = `VNC · ${name}`
  }, [name])
  if (!valid) {
    return <p className="p-4 text-sm text-destructive">Instância inválida</p>
  }
  return (
    <div className="h-screen w-screen overflow-hidden bg-black text-foreground">
      <VncConsolePanel
        instanceId={instanceId}
        instanceName={name}
        open
        layout="page"
        onClose={closeOrBack}
      />
    </div>
  )
}
