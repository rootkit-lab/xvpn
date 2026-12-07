import { Events } from '@wailsio/runtime'

/** Preferência do botão X / «Sair…» da bandeja. */
export type CloseBehavior = 'ask' | 'tray' | 'quit_keep' | 'quit_disconnect'

export const CLOSE_PREF_KEY = 'xvpn.closeBehavior'
export const REQUEST_CLOSE_CHOICE_EVENT = 'xvpn:request-close-choice'
export const CLOSE_CHOICE_EVENT = 'xvpn:close-choice'
export const SET_CLOSE_PREF_EVENT = 'xvpn:set-close-pref'

export function loadCloseBehavior(): CloseBehavior {
  try {
    const v = localStorage.getItem(CLOSE_PREF_KEY)
    if (v === 'tray' || v === 'quit_keep' || v === 'quit_disconnect' || v === 'ask') {
      return v
    }
  } catch {
    // ignore
  }
  return 'ask'
}

export function saveCloseBehavior(behavior: CloseBehavior) {
  try {
    localStorage.setItem(CLOSE_PREF_KEY, behavior)
  } catch {
    // ignore
  }
  void Events.Emit(SET_CLOSE_PREF_EVENT, { behavior, remember: true })
}

/** Aplica a escolha: Go esconde, sai com VPN, ou desliga+sai. */
export function applyCloseChoice(behavior: CloseBehavior, remember: boolean) {
  if (remember) {
    saveCloseBehavior(behavior === 'ask' ? 'ask' : behavior)
  }
  void Events.Emit(CLOSE_CHOICE_EVENT, { behavior, remember })
}

/** Sincroniza localStorage → ficheiro GUI no arranque. */
export function syncCloseBehaviorToGo() {
  const behavior = loadCloseBehavior()
  void Events.Emit(SET_CLOSE_PREF_EVENT, { behavior, remember: true })
}
