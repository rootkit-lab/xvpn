import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { AlertTriangle, Info } from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { LaunchWizardSection } from '@/components/xec2/launch-wizard-section'
import { LaunchContainerSummaryPanel } from './launch-summary-panel'
import type { LaunchContainerPayload } from './launch-types'
import {
  CONTAINER_IMAGES,
  buildLaunchSummaryLines,
  containerFqdn,
  isValidContainerSlug,
  parseEnvText,
} from './helpers'

const SECTION_IDS = ['name', 'image', 'compute', 'network', 'storage', 'env'] as const
type SectionId = (typeof SECTION_IDS)[number]

const DEFAULT_OPEN: Record<SectionId, boolean> = {
  name: true,
  image: true,
  compute: true,
  network: true,
  storage: false,
  env: false,
}

const NETWORKS = [
  { value: 'vpn' as const, label: 'VPN only', hint: 'Console ttyd em xc-nome.corp (overlay).' },
  {
    value: 'public' as const,
    label: 'Public + VPN',
    hint: 'HTTPS em nome.container.ihuull.com (loopback no host).',
  },
]

const CPU_OPTS = ['0.25', '0.5', '1', '2'] as const
const MEM_OPTS = ['256m', '512m', '1g', '2g'] as const

export function LaunchContainerPage() {
  const navigate = useNavigate()

  const [openSections, setOpenSections] = useState(DEFAULT_OPEN)
  const [name, setName] = useState('')
  const [image, setImage] = useState<string>(CONTAINER_IMAGES[0].id)
  const [cpuLimit, setCpuLimit] = useState('1')
  const [memLimit, setMemLimit] = useState('512m')
  const [network, setNetwork] = useState<'public' | 'vpn'>('vpn')
  const [envText, setEnvText] = useState('')
  const [submitError, setSubmitError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const slug = name.trim().toLowerCase()
  const slugValid = !slug || isValidContainerSlug(slug)
  const selectedImage = CONTAINER_IMAGES.find((img) => img.id === image)

  const summaryLines = useMemo(
    () =>
      buildLaunchSummaryLines({
        name: slug || undefined,
        fqdn: slug ? containerFqdn(slug) : undefined,
        image: selectedImage?.label ?? image,
        network: network === 'public' ? 'Public + VPN' : 'VPN only',
        cpu: cpuLimit,
        mem: memLimit,
        ports: network === 'public' ? ':80 → host loopback' : '— (VPN console only)',
        envCount: envText.trim() ? Object.keys(parseEnvText(envText).keys).length : 0,
      }),
    [slug, selectedImage, image, network, cpuLimit, memLimit, envText],
  )

  function toggleSection(id: SectionId) {
    setOpenSections((prev) => ({ ...prev, [id]: !prev[id] }))
  }

  async function handleLaunch() {
    setSubmitError('')
    if (!slug) {
      setSubmitError('Nome obrigatório')
      setOpenSections((p) => ({ ...p, name: true }))
      return
    }
    if (!isValidContainerSlug(slug)) {
      setSubmitError('Slug inválido — use [a-z][a-z0-9-]{1,30}[a-z0-9]')
      setOpenSections((p) => ({ ...p, name: true }))
      return
    }

    const parsed = parseEnvText(envText)
    if (parsed.error) {
      setSubmitError(parsed.error)
      setOpenSections((p) => ({ ...p, env: true }))
      return
    }
    const env = Object.keys(parsed.keys).length > 0 ? parsed.keys : undefined

    const payload: LaunchContainerPayload = {
      name: slug,
      image,
      network,
      cpu_limit: cpuLimit,
      mem_limit: memLimit,
      env,
    }

    setSubmitting(true)
    try {
      await api.createMyXContainer(payload)
      toast.success('Container lançado')
      navigate('/xcontainers')
    } catch (err) {
      setSubmitError(err instanceof Error ? err.message : String(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="mx-auto max-w-6xl h-full overflow-y-auto">
      <div className="mb-4 flex items-start gap-2">
        <h1 className="text-xl font-semibold">Launch a container</h1>
        <span className="mt-1 text-muted-foreground" title="Wizard estilo AWS — Docker no host ihuull.">
          <Info className="size-4" aria-hidden />
        </span>
      </div>

      {submitError ? (
        <div className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {submitError}
        </div>
      ) : null}

      <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
        <div className="min-w-0 flex-1 space-y-3">
          <LaunchWizardSection
            id="xc-launch-name"
            title="Name and tags"
            infoTitle="Slug → FQDN nome.container.ihuull.com"
            open={openSections.name}
            onToggle={() => toggleSection('name')}
          >
            <div className="space-y-1">
              <Label htmlFor="xc-launch-name">Name</Label>
              <Input
                id="xc-launch-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="my-app"
                autoFocus
              />
              {!slugValid ? (
                <p className="text-xs text-destructive">Slug inválido — minúsculas, hífen permitido.</p>
              ) : slug ? (
                <p className="font-mono text-xs text-muted-foreground">
                  FQDN: <span className="text-foreground">{containerFqdn(slug)}</span>
                </p>
              ) : null}
            </div>
          </LaunchWizardSection>

          <LaunchWizardSection
            id="xc-launch-image"
            title="Container image — Quick Start"
            infoTitle="Allowlist fixa no MVP."
            open={openSections.image}
            onToggle={() => toggleSection('image')}
          >
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {CONTAINER_IMAGES.map((img) => {
                const active = image === img.id
                return (
                  <button
                    key={img.id}
                    type="button"
                    onClick={() => setImage(img.id)}
                    className={cn(
                      'rounded-lg border px-3 py-3 text-left transition-colors',
                      active
                        ? 'border-primary bg-primary/10'
                        : 'border-white/10 hover:border-white/25 hover:bg-white/5',
                    )}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <span className="text-sm font-medium leading-tight">{img.label}</span>
                      <Badge variant="secondary">{img.kind}</Badge>
                    </div>
                    <p className="mt-1 font-mono text-[11px] text-muted-foreground">{img.id}</p>
                    <p className="mt-1 text-[11px] text-muted-foreground">{img.description}</p>
                  </button>
                )
              })}
            </div>
          </LaunchWizardSection>

          <LaunchWizardSection
            id="xc-launch-compute"
            title="Compute resources"
            infoTitle="CPU e memória Docker."
            open={openSections.compute}
            onToggle={() => toggleSection('compute')}
          >
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="xc-cpu">vCPU limit</Label>
                <select
                  id="xc-cpu"
                  className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                  value={cpuLimit}
                  onChange={(e) => setCpuLimit(e.target.value)}
                >
                  {CPU_OPTS.map((c) => (
                    <option key={c} value={c}>
                      {c} vCPU
                    </option>
                  ))}
                </select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="xc-mem">Memory limit</Label>
                <select
                  id="xc-mem"
                  className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                  value={memLimit}
                  onChange={(e) => setMemLimit(e.target.value)}
                >
                  {MEM_OPTS.map((m) => (
                    <option key={m} value={m}>
                      {m}
                    </option>
                  ))}
                </select>
              </div>
            </div>
          </LaunchWizardSection>

          <LaunchWizardSection
            id="xc-launch-network"
            title="Network settings"
            infoTitle="Public expõe HTTPS via loopback."
            open={openSections.network}
            onToggle={() => toggleSection('network')}
          >
            <div className="space-y-3">
              {NETWORKS.map((n) => {
                const active = network === n.value
                return (
                  <label
                    key={n.value}
                    className={cn(
                      'flex cursor-pointer gap-3 rounded-lg border px-3 py-3 transition-colors',
                      active
                        ? 'border-primary bg-primary/10'
                        : 'border-white/10 hover:border-white/25',
                    )}
                  >
                    <input
                      type="radio"
                      name="xc-network"
                      value={n.value}
                      checked={active}
                      onChange={() => setNetwork(n.value)}
                      className="mt-1"
                    />
                    <span>
                      <span className="text-sm font-medium">{n.label}</span>
                      <p className="mt-0.5 text-xs text-muted-foreground">{n.hint}</p>
                    </span>
                  </label>
                )
              })}
              {network === 'public' ? (
                <div className="flex items-start gap-2 rounded border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-200/90">
                  <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
                  <p>
                    Modo público publica em <span className="font-mono">127.0.0.1</span> no host. Nginx
                    escuta só em <span className="font-mono">66.29.147.100</span>.
                  </p>
                </div>
              ) : null}
            </div>
          </LaunchWizardSection>

          <LaunchWizardSection
            id="xc-launch-storage"
            title="Configure storage"
            infoTitle="Volume efémero no MVP."
            open={openSections.storage}
            onToggle={() => toggleSection('storage')}
          >
            <div className="rounded border border-border/60 bg-muted/10 px-3 py-2 text-sm">
              <p className="font-medium">Root filesystem (container layer)</p>
              <p className="mt-1 text-muted-foreground">
                Sem volume persistente — portas extra após launch na consola.
              </p>
            </div>
          </LaunchWizardSection>

          <LaunchWizardSection
            id="xc-launch-env"
            title="Environment & deploy"
            infoTitle="Variáveis docker run -e."
            open={openSections.env}
            onToggle={() => toggleSection('env')}
          >
            <div className="space-y-1">
              <Label htmlFor="xc-env">Environment variables — optional</Label>
              <Textarea
                id="xc-env"
                value={envText}
                onChange={(e) => setEnvText(e.target.value)}
                rows={6}
                placeholder={'KEY=value\nPORT=80'}
                className="font-mono text-xs"
                spellCheck={false}
              />
            </div>
          </LaunchWizardSection>
        </div>

        <LaunchContainerSummaryPanel
          className="w-full lg:w-72 xl:w-80"
          lines={summaryLines}
          submitting={submitting}
          canLaunch={!!slug && slugValid}
          onLaunch={() => void handleLaunch()}
        />
      </div>
    </div>
  )
}
