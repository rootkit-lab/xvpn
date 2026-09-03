import { useState } from 'react'
import { Download } from 'lucide-react'
import { toast } from 'sonner'
import { api, type XEC2Instance } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { CopyInline } from './copy-inline'
import { VncConsolePanel } from './vnc-console-panel'
import { downloadRdpFile, type ConnectHostInfo } from './helpers'

export function WindowsConnectPanel({
  instance,
  host,
  connect,
  canManage,
  busy,
  setBusy,
  onReload,
}: {
  instance: XEC2Instance
  host: string
  connect: ConnectHostInfo
  canManage: boolean
  busy: string
  setBusy: (v: string) => void
  onReload: () => void | Promise<void>
}) {
  const [vncOpen, setVncOpen] = useState(false)
  const [shownPassword, setShownPassword] = useState('')

  async function setPassword() {
    setBusy('win-password')
    setShownPassword('')
    try {
      const res = await api.setXEC2WindowsPassword(instance.id, {
        generate: true,
        stop_if_running: instance.status === 'running',
        start_after: true,
      })
      setShownPassword(res.password)
      toast.success('Password Administrator definida')
      await onReload()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Falha ao definir password')
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="space-y-4">
      <div className="space-y-2 rounded-lg border border-white/10 p-3">
        <h4 className="text-sm font-semibold">VNC console</h4>
        <p className="text-xs text-muted-foreground">OOBE / primeiro boot — Windows não tem serial console.</p>
        <Button
          type="button"
          className="bg-[#ff9900] text-black hover:bg-[#e88b00]"
          disabled={instance.status !== 'running' || !canManage}
          onClick={() => setVncOpen(true)}
        >
          Open VNC console
        </Button>
        <VncConsolePanel
          instanceId={instance.id}
          instanceName={instance.name}
          open={vncOpen}
          onClose={() => setVncOpen(false)}
        />
      </div>
      <div className="space-y-2 rounded-lg border border-white/10 p-3">
        <h4 className="text-sm font-semibold">Set Administrator password</h4>
        <p className="text-xs text-muted-foreground">Offline virt-customize — password mostrada uma vez.</p>
        <Button type="button" variant="outline" disabled={!!busy || !canManage} onClick={() => void setPassword()}>
          {busy === 'win-password' ? '…' : 'Generate & set Administrator password'}
        </Button>
        {shownPassword ? (
          <p className="text-sm">
            Password: <CopyInline value={shownPassword} label="password" className="text-foreground" />
          </p>
        ) : null}
      </div>
      <div className="space-y-3">
        <h3 className="text-sm font-semibold">Remote Desktop (RDP)</h3>
        <p className="text-sm text-muted-foreground">
          Host: <CopyInline value={host ? `${host}:3389` : ''} label="RDP" className="text-foreground" /> · Administrator
        </p>
        {connect.warning ? <p className="text-xs text-amber-400">{connect.warning}</p> : null}
        <Button
          type="button"
          className="bg-[#ff9900] text-black hover:bg-[#e88b00]"
          disabled={!host}
          onClick={() => {
            if (!host) return
            downloadRdpFile(instance.name || String(instance.id), host)
            toast.success('.rdp descarregado')
          }}
        >
          <Download className="size-4" />
          Download Remote Desktop file
        </Button>
      </div>
    </div>
  )
}
