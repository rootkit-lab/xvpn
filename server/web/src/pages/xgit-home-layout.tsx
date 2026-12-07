import { useCallback } from 'react'
import { NavLink, Outlet } from 'react-router-dom'
import { Package, Star, Trophy, UserRound } from 'lucide-react'
import { api, type XgitAchievements } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { PANEL_ORIGIN, productKind } from '@/lib/product-host'
import { cn } from '@/lib/utils'

const TABS: { to: string; label: string; end?: boolean; count?: 'repos' | 'stars' }[] = [
  { to: '/', label: 'Overview', end: true },
  { to: '/repositories', label: 'Repositórios', count: 'repos' },
  { to: '/projects', label: 'Projects' },
  { to: '/packages', label: 'Packages' },
  { to: '/stars', label: 'Stars', count: 'stars' },
]

export function XgitHomeLayout() {
  const { user } = useAuth()
  const fetchOverview = useCallback(() => api.getXgitOverview(), [])
  const { data: overview } = usePollingData(fetchOverview, 30_000)
  const display = user?.username || ''
  const onPanel = productKind() === 'xvpn'
  const profileHref = onPanel ? '/my/profile' : `${PANEL_ORIGIN}/my/profile`

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6">
      <nav className="flex flex-wrap gap-1 border-b border-border/60">
        {TABS.map((tab) => (
          <NavLink
            key={tab.to}
            to={tab.to}
            end={tab.end}
            className={({ isActive }) =>
              cn(
                'border-b-2 px-3 py-2 text-sm',
                isActive
                  ? 'border-primary text-foreground'
                  : 'border-transparent text-muted-foreground hover:text-foreground',
              )
            }
          >
            {tab.label}
            {tab.count === 'repos' && overview ? (
              <span className="ml-1.5 text-xs text-muted-foreground">{overview.repo_count}</span>
            ) : null}
            {tab.count === 'stars' && overview ? (
              <span className="ml-1.5 text-xs text-muted-foreground">{overview.star_count}</span>
            ) : null}
          </NavLink>
        ))}
      </nav>

      <div className="grid gap-8 lg:grid-cols-[16rem_minmax(0,1fr)]">
        <aside className="flex flex-col items-start gap-3">
          <div className="flex size-40 items-center justify-center rounded-full bg-white/8 text-4xl font-semibold">
            {(display || '?').slice(0, 1).toUpperCase()}
          </div>
          <div>
            <h1 className="font-display text-2xl font-semibold tracking-tight">{display}</h1>
            <p className="text-sm text-muted-foreground">{user?.username}</p>
          </div>
          <div className="flex flex-col gap-1.5 text-sm text-muted-foreground">
            {onPanel ? (
              <NavLink to="/my/profile" className="inline-flex items-center gap-2 hover:text-foreground">
                <UserRound className="size-3.5" />
                Perfil
              </NavLink>
            ) : (
              <a href={profileHref} className="inline-flex items-center gap-2 hover:text-foreground">
                <UserRound className="size-3.5" />
                Perfil
              </a>
            )}
            <NavLink to="/packages" className="inline-flex items-center gap-2 hover:text-foreground">
              <Package className="size-3.5" />
              Packages
            </NavLink>
            <span className="inline-flex items-center gap-2">
              <Star className="size-3.5" />
              {overview?.star_count ?? 0} stars
            </span>
          </div>
          {overview?.achievements ? <AchievementsPanel data={overview.achievements} /> : null}
        </aside>
        <div className="min-w-0">
          <Outlet />
        </div>
      </div>
    </div>
  )
}

function AchievementsPanel({ data }: { data: XgitAchievements }) {
  const unlocked = data.items.filter((i) => i.unlocked)
  const next = data.items.find((i) => !i.unlocked)
  return (
    <div className="mt-2 w-full border-t border-border/60 pt-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <h2 className="inline-flex items-center gap-1.5 text-sm font-semibold">
          <Trophy className="size-3.5 text-muted-foreground" aria-hidden />
          Achievements
        </h2>
        <span className="text-xs text-muted-foreground">
          {data.unlocked_count}/{data.items.length}
        </span>
      </div>
      <ul className="flex flex-col gap-2">
        {unlocked.slice(0, 4).map((item) => (
          <li key={item.id} className="rounded-md border border-white/10 bg-white/5 px-2 py-1.5">
            <p className="text-xs font-medium">{item.title}</p>
            <p className="text-[10px] text-muted-foreground">{item.description}</p>
          </li>
        ))}
        {next ? (
          <li className="rounded-md border border-dashed border-white/10 px-2 py-1.5 opacity-80">
            <p className="text-xs font-medium text-muted-foreground">{next.title}</p>
            <p className="text-[10px] text-muted-foreground">{next.description}</p>
            <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-white/10">
              <div
                className="h-full rounded-full bg-primary/70"
                style={{ width: `${Math.min(100, (next.progress / Math.max(1, next.target)) * 100)}%` }}
              />
            </div>
            <p className="mt-1 text-[10px] tabular-nums text-muted-foreground">
              {next.progress}/{next.target}
            </p>
          </li>
        ) : null}
        {unlocked.length === 0 && !next ? (
          <li className="text-xs text-muted-foreground">Sem conquistas ainda.</li>
        ) : null}
      </ul>
    </div>
  )
}
