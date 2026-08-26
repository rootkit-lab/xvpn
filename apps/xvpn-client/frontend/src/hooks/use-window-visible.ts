import { useEffect, useState } from 'react'
import { Events } from '@wailsio/runtime'

/** Emitido pelo Go quando a janela GTK muda de visível (ver main.go). */
export const UI_VISIBILITY_EVENT = 'xvpn:ui-visibility'

/** true quando a janela Wails está visível (não só na bandeja). */
export function useWindowVisible(): boolean {
  const [visible, setVisible] = useState(() =>
    typeof document === 'undefined' ? true : document.visibilityState === 'visible',
  )

  useEffect(() => {
    const onDocChange = () => setVisible(document.visibilityState === 'visible')
    document.addEventListener('visibilitychange', onDocChange)

    const off = Events.On(UI_VISIBILITY_EVENT, (ev) => {
      const data = ev.data as { visible?: boolean } | undefined
      if (typeof data?.visible === 'boolean') {
        setVisible(data.visible)
      }
    })

    return () => {
      document.removeEventListener('visibilitychange', onDocChange)
      off()
    }
  }, [])

  useEffect(() => {
    document.documentElement.classList.toggle('xvpn-ui-hidden', !visible)
    return () => document.documentElement.classList.remove('xvpn-ui-hidden')
  }, [visible])

  return visible
}
