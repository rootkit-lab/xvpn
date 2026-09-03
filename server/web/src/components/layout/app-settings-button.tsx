import { useNavigate } from 'react-router-dom'
import { Settings } from 'lucide-react'
import { IconButton } from '@xvpn/ui/react/icon-button'
import { PANEL_ORIGIN, productKind } from '@/lib/product-host'

export type AppSettingsKind = 'user' | 'admin' | 'marketplace' | 'xdriver' | 'xgit'

/** Prefs do app atual — não é a conta (isso fica no AccountMenu). */
export function AppSettingsButton({ kind }: { kind: AppSettingsKind }) {
  const navigate = useNavigate()
  const to = kind === 'admin' ? '/admin/settings' : kind === 'user' ? '/my/account' : '/settings'
  const offPanel = productKind() !== 'xvpn' && (kind === 'admin' || kind === 'user')
  if (kind === 'xgit') {
    return (
      <IconButton
        label="Configurações"
        filled
        onClick={() => {
          navigate('/settings/ssh')
        }}
      >
        <Settings className="size-4" strokeWidth={2} />
      </IconButton>
    )
  }
  return (
    <IconButton
      label="Configurações"
      filled
      onClick={() => {
        if (offPanel) {
          window.location.assign(`${PANEL_ORIGIN}${to}`)
          return
        }
        navigate(to)
      }}
    >
      <Settings className="size-4" strokeWidth={2} />
    </IconButton>
  )
}
