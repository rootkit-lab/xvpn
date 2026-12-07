import { NavLink, Navigate, Outlet, useParams } from 'react-router-dom'
import {
  BookOpen,
  GitBranch,
  KeyRound,
  Lock,
  Settings2,
  Shield,
  Users,
  Webhook,
  Workflow,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { xgitRepoPath } from '@/lib/xgit'

type NavItem = {
  to: string
  label: string
  end?: boolean
}

type NavGroup = {
  title: string
  items: NavItem[]
}

function settingsNav(org: string, slug: string): NavGroup[] {
  const base = xgitRepoPath(org, slug, 'settings')
  return [
    {
      title: 'General',
      items: [{ to: `${base}/general`, label: 'General', end: true }],
    },
    {
      title: 'Access',
      items: [
        { to: `${base}/collaborators`, label: 'Collaborators' },
        { to: `${base}/deploy-keys`, label: 'Deploy keys' },
      ],
    },
    {
      title: 'Code and automation',
      items: [
        { to: `${base}/branches`, label: 'Branches' },
        { to: `${base}/actions`, label: 'Actions' },
        { to: `${base}/pages`, label: 'Pages' },
        { to: `${base}/webhooks`, label: 'Webhooks' },
        { to: `${base}/environments`, label: 'Environments' },
      ],
    },
    {
      title: 'Security',
      items: [
        { to: `${base}/security`, label: 'Code security' },
        { to: `${base}/secrets`, label: 'Secrets and variables' },
      ],
    },
  ]
}

const ICONS: Record<string, typeof Settings2> = {
  General: Settings2,
  Collaborators: Users,
  'Deploy keys': KeyRound,
  Branches: GitBranch,
  Actions: Workflow,
  Pages: BookOpen,
  Webhooks: Webhook,
  Environments: Lock,
  'Code security': Shield,
  'Secrets and variables': KeyRound,
}

export function XgitRepoSettingsLayout() {
  const { org = '', slug = '' } = useParams()
  const groups = settingsNav(org, slug)

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-8 lg:flex-row">
      <aside className="w-full shrink-0 lg:w-56">
        <div className="mb-4 px-2">
          <p className="text-sm font-semibold">Settings</p>
          <p className="truncate text-xs text-muted-foreground">
            {org}/{slug}
          </p>
        </div>
        <nav className="flex flex-col gap-4">
          {groups.map((g) => (
            <div key={g.title}>
              <p className="mb-1 px-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                {g.title}
              </p>
              <div className="flex flex-col gap-0.5">
                {g.items.map((item) => {
                  const Icon = ICONS[item.label] ?? Settings2
                  return (
                    <NavLink
                      key={item.to}
                      to={item.to}
                      end={item.end}
                      className={({ isActive }) =>
                        cn(
                          'flex items-center gap-2 rounded-md px-2 py-1.5 text-sm',
                          isActive
                            ? 'bg-accent font-medium text-accent-foreground'
                            : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground',
                        )
                      }
                    >
                      <Icon className="size-4 shrink-0" />
                      {item.label}
                    </NavLink>
                  )
                })}
              </div>
            </div>
          ))}
        </nav>
      </aside>
      <div className="min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}

export function XgitRepoSettingsIndex() {
  const { org = '', slug = '' } = useParams()
  return <Navigate to={xgitRepoPath(org, slug, 'settings/general')} replace />
}
