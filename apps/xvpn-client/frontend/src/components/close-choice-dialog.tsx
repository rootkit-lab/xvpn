import { useState } from 'react'
import { AnimatePresence, motion } from 'framer-motion'
import { LogOut, PanelBottom, Shield, X } from 'lucide-react'

import type { CloseBehavior } from '@/lib/close-behavior'
import { applyCloseChoice } from '@/lib/close-behavior'

interface CloseChoiceDialogProps {
  open: boolean
  onDismiss: () => void
}

const OPTIONS: {
  id: Exclude<CloseBehavior, 'ask'>
  title: string
  description: string
  icon: typeof PanelBottom
}[] = [
  {
    id: 'tray',
    title: 'Continuar na bandeja',
    description: 'Esconde a janela. Ícone no menu do sistema (Windows / Pop!_OS). A VPN fica ligada.',
    icon: PanelBottom,
  },
  {
    id: 'quit_keep',
    title: 'Fechar o app (VPN continua)',
    description: 'Sai da interface. O serviço mantém o túnel até desligares noutro sítio.',
    icon: Shield,
  },
  {
    id: 'quit_disconnect',
    title: 'Desligar a VPN e sair',
    description: 'Corta o túnel e encerra o XVPN por completo.',
    icon: LogOut,
  },
]

export function CloseChoiceDialog({ open, onDismiss }: CloseChoiceDialogProps) {
  const [remember, setRemember] = useState(false)
  const [busy, setBusy] = useState<CloseBehavior | null>(null)

  function choose(behavior: Exclude<CloseBehavior, 'ask'>) {
    if (busy) return
    setBusy(behavior)
    applyCloseChoice(behavior, remember)
    onDismiss()
    setBusy(null)
  }

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          key="close-choice-overlay"
          className="absolute inset-0 z-[60] flex items-center justify-center p-4"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          transition={{ duration: 0.2 }}
        >
          <motion.button
            type="button"
            aria-label="Cancelar"
            className="absolute inset-0 bg-[oklch(0.11_0.012_260/0.92)] backdrop-blur-md"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            onClick={onDismiss}
          />

          <motion.div
            role="dialog"
            aria-modal="true"
            aria-labelledby="xvpn-close-title"
            initial={{ opacity: 0, y: 24, scale: 0.95 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 10, scale: 0.97 }}
            transition={{ type: 'spring', stiffness: 380, damping: 30 }}
            className="relative z-10 w-full max-w-sm rounded-[22px] border border-white/10 bg-[oklch(0.17_0.014_260)] p-4 shadow-[0_24px_64px_-16px_oklch(0_0_0/0.75)]"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="mb-3 flex items-start justify-between gap-2">
              <div>
                <h2 id="xvpn-close-title" className="font-display text-[17px] font-semibold tracking-tight">
                  Fechar o XVPN?
                </h2>
                <p className="mt-1 font-display text-[12px] leading-snug text-muted-foreground">
                  Escolhe o que acontece ao túnel e à bandeja.
                </p>
              </div>
              <button
                type="button"
                onClick={onDismiss}
                aria-label="Cancelar"
                className="flex size-8 shrink-0 items-center justify-center rounded-full text-muted-foreground transition-colors hover:bg-white/10 hover:text-foreground"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex flex-col gap-2">
              {OPTIONS.map((opt) => {
                const Icon = opt.icon
                return (
                  <button
                    key={opt.id}
                    type="button"
                    disabled={busy !== null}
                    onClick={() => choose(opt.id)}
                    className="group flex items-start gap-3 rounded-[16px] border border-white/8 bg-black/25 px-3 py-2.5 text-left transition-colors hover:border-white/16 hover:bg-white/6 disabled:opacity-50"
                  >
                    <span className="mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-xl bg-white/8 text-foreground/90 group-hover:bg-primary/20 group-hover:text-primary">
                      <Icon className="h-4 w-4" />
                    </span>
                    <span className="min-w-0">
                      <span className="block font-display text-[13px] font-semibold tracking-tight">
                        {opt.title}
                      </span>
                      <span className="mt-0.5 block font-display text-[11px] leading-snug text-muted-foreground">
                        {opt.description}
                      </span>
                    </span>
                  </button>
                )
              })}
            </div>

            <label className="mt-3 flex cursor-pointer items-center gap-2 px-0.5 font-display text-[12px] text-muted-foreground">
              <input
                type="checkbox"
                checked={remember}
                onChange={(e) => setRemember(e.target.checked)}
                className="size-3.5 rounded border-white/20 bg-black/40 accent-primary"
              />
              Lembrar esta escolha
            </label>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  )
}
