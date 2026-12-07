import { Link } from 'react-router-dom'
import { ArrowRight } from 'lucide-react'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export type AdminDashLink = {
  to: string
  label: string
  description: string
}

export type AdminDashStat = {
  label: string
  value: string
}

export function AdminProductDashboard({
  kicker,
  title,
  description,
  links,
  stats,
}: {
  kicker: string
  title: string
  description: string
  links: AdminDashLink[]
  stats?: AdminDashStat[]
}) {
  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">{kicker}</p>
        <h1 className="font-display mt-1 text-2xl font-semibold tracking-tight">{title}</h1>
        <p className="mt-2 max-w-2xl text-sm text-muted-foreground">{description}</p>
      </div>

      {stats && stats.length > 0 ? (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {stats.map((s) => (
            <Card key={s.label} className="border-white/5 bg-card/60">
              <CardHeader className="pb-2">
                <CardDescription className="hud-label">{s.label}</CardDescription>
                <CardTitle className="font-mono text-2xl">{s.value}</CardTitle>
              </CardHeader>
            </Card>
          ))}
        </div>
      ) : null}

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {links.map((l) => (
          <Link key={l.to} to={l.to} className="group">
            <Card className="h-full border-white/5 bg-card/60 transition-colors group-hover:border-primary/30">
              <CardHeader>
                <CardTitle className="flex items-center justify-between text-base">
                  {l.label}
                  <ArrowRight className="size-4 text-muted-foreground transition-transform group-hover:translate-x-0.5 group-hover:text-primary" />
                </CardTitle>
                <CardDescription>{l.description}</CardDescription>
              </CardHeader>
              <CardContent />
            </Card>
          </Link>
        ))}
      </div>
    </div>
  )
}
