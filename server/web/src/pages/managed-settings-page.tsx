import { Link } from 'react-router-dom'
import { ArrowLeft } from 'lucide-react'
import type { ServiceKind } from '@/lib/api'

const LABELS: Record<string, { kicker: string; instancesTo: string }> = {
  mongo: { kicker: 'XMONGODB', instancesTo: '/admin/xmongodb/instances' },
  redis: { kicker: 'XREDIS', instancesTo: '/admin/xredis/instances' },
  rabbitmq: { kicker: 'XMQ', instancesTo: '/admin/xmq/instances' },
  lb: { kicker: 'XLB', instancesTo: '/admin/xlb/instances' },
  postgres: { kicker: 'XPOSTGRES', instancesTo: '/admin/xpostgres/instances' },
}

export function ManagedSettingsPage({ kind }: { kind: ServiceKind }) {
  const meta = LABELS[kind]
  return (
    <div className="mx-auto flex w-full max-w-xl flex-col gap-6">
      <Link
        to={meta.instancesTo}
        className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-4" />
        Instâncias
      </Link>
      <div>
        <p className="hud-label text-muted-foreground/70">{meta.kicker}</p>
        <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">Configurações</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          Política do produto fica aqui. Bind, credenciais e runtime ficam no detalhe de cada instância
          (<code className="font-mono text-xs">/admin/services/:slug</code>).
        </p>
      </div>
      <section className="watch-complication rounded-[18px] p-5">
        <p className="text-sm text-muted-foreground">
          Sem overrides globais nesta versão — use o detalhe da instância para host, bind wg0/loopback e
          project slug. Backup/métricas por instância entram em issues filhas.
        </p>
      </section>
    </div>
  )
}
