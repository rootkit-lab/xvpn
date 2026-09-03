import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { Info } from 'lucide-react'
import { toast } from 'sonner'
import {
  api,
  type XEC2Image,
  type XEC2KeyPair,
  type XEC2Plan,
  type XEC2SecurityGroup,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'
import { CreateKeyPairDialog } from './create-key-pair-dialog'
import { LaunchSummaryPanel } from './launch-summary-panel'
import { LaunchWizardSection } from './launch-wizard-section'
import type { LaunchInstancePayload } from './launch-types'
import {
  buildLaunchSummaryLines,
  isWindowsOs,
  pickWindowsSafePlan,
  planMemoryMb,
  planSupportsWindows,
  userDataPlaceholder,
} from './helpers'

const SECTION_IDS = [
  'name',
  'ami',
  'type',
  'key',
  'network',
  'storage',
  'advanced',
] as const

type SectionId = (typeof SECTION_IDS)[number]

const DEFAULT_OPEN: Record<SectionId, boolean> = {
  name: true,
  ami: true,
  type: true,
  key: true,
  network: false,
  storage: false,
  advanced: false,
}

function LoadingSkeleton() {
  return (
    <div className="space-y-4" aria-busy="true" aria-label="Loading launch wizard">
      {Array.from({ length: 4 }).map((_, i) => (
        <div key={i} className="h-24 animate-pulse rounded border border-border/60 bg-muted/30" />
      ))}
    </div>
  )
}

export function LaunchInstancePage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()

  const fetchPlans = useCallback(() => api.listXEC2Plans(), [])
  const { data: plansData, error: plansError, loading: plansLoading, reload: reloadPlans } =
    usePollingData(fetchPlans, 60_000)
  const fetchImages = useCallback(() => api.listXEC2Images(), [])
  const { data: imagesData, error: imagesError, loading: imagesLoading, reload: reloadImages } =
    usePollingData(fetchImages, 60_000)
  const fetchKeys = useCallback(() => api.listXEC2KeyPairs(), [])
  const { data: keysData, error: keysError, loading: keysLoading, reload: reloadKeys } =
    usePollingData(fetchKeys, 60_000)
  const fetchSgs = useCallback(() => api.listXEC2SecurityGroups(), [])
  const { data: sgData, error: sgError, loading: sgLoading, reload: reloadSgs } =
    usePollingData(fetchSgs, 60_000)

  const plans: XEC2Plan[] = plansData?.items ?? []
  const images: XEC2Image[] = imagesData?.items ?? []
  const keys: XEC2KeyPair[] = keysData?.items ?? []
  const securityGroups: XEC2SecurityGroup[] = sgData?.items ?? []

  const loading = plansLoading || imagesLoading || keysLoading || sgLoading
  const loadError = plansError || imagesError || keysError || sgError

  const [openSections, setOpenSections] = useState(DEFAULT_OPEN)
  const [name, setName] = useState('')
  const [planName, setPlanName] = useState('')
  const [imageId, setImageId] = useState('')
  const [hostname, setHostname] = useState('')
  const [userData, setUserData] = useState('')
  const [sshKeyId, setSshKeyId] = useState('')
  const [sgId, setSgId] = useState('')
  const [instanceCount] = useState(1)
  const [submitError, setSubmitError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [createKeyOpen, setCreateKeyOpen] = useState(false)
  const [initialized, setInitialized] = useState(false)

  const selectedImage = images.find((img) => img.image_id === imageId)
  const osType = selectedImage?.os_type || 'linux'
  const windows = isWindowsOs(osType)
  const selectedPlan = plans.find((p) => p.name === planName)
  const selectedKey = keys.find((k) => String(k.id) === sshKeyId)
  const selectedSg = securityGroups.find((sg) => String(sg.id) === sgId)

  useEffect(() => {
    if (initialized || loading) return
    const planParam = searchParams.get('plan')?.trim()
    const defaultPlan =
      planParam && plans.some((p) => p.name === planParam)
        ? planParam
        : plans[0]?.name || 'ec2.micro'
    setPlanName(defaultPlan)
    setImageId(images[0]?.image_id || '')
    setInitialized(true)
  }, [initialized, loading, plans, images, searchParams])

  useEffect(() => {
    if (!windows) return
    setPlanName((cur) => pickWindowsSafePlan(plans, cur))
  }, [windows, plans])

  const placeholder = useMemo(() => userDataPlaceholder(osType), [osType])

  const summaryLines = useMemo(
    () =>
      buildLaunchSummaryLines({
        imageLabel: selectedImage
          ? `${selectedImage.name}${selectedImage.version ? ` (${selectedImage.version})` : ''}`
          : undefined,
        planLabel: selectedPlan
          ? `${selectedPlan.name} (${selectedPlan.vcpu} vCPU, ${planMemoryMb(selectedPlan)} MB)`
          : planName || undefined,
        keyLabel: selectedKey ? selectedKey.name : undefined,
        sgLabel: selectedSg ? selectedSg.name : securityGroups[0]?.name,
        storageLabel: selectedPlan
          ? `1 volume(s) — ${selectedPlan.disk_gb} GiB root (gp3-style, from plan)`
          : undefined,
      }),
    [selectedImage, selectedPlan, selectedKey, selectedSg, securityGroups, planName],
  )

  function toggleSection(id: SectionId) {
    setOpenSections((prev) => ({ ...prev, [id]: !prev[id] }))
  }

  async function reloadAll() {
    await Promise.all([reloadPlans(), reloadImages(), reloadKeys(), reloadSgs()])
  }

  async function handleLaunch() {
    setSubmitError('')
    if (!name.trim()) {
      setSubmitError('Nome obrigatório')
      setOpenSections((p) => ({ ...p, name: true }))
      return
    }
    if (windows && !planSupportsWindows(selectedPlan)) {
      setSubmitError('Windows requer plano com ≥ 4 GB RAM (ec2.small+)')
      setOpenSections((p) => ({ ...p, type: true }))
      return
    }
    const payload: LaunchInstancePayload = {
      name: name.trim(),
      plan_name: planName,
      os_type: osType,
      hostname: hostname.trim() || undefined,
      image_id: imageId || undefined,
      user_data: userData.trim() || undefined,
      ssh_key_id: sshKeyId ? Number(sshKeyId) : undefined,
    }
    setSubmitting(true)
    try {
      await api.createXEC2Instance(payload)
      toast.success('Instância lançada')
      navigate('/xec2')
    } catch (err) {
      setSubmitError(err instanceof Error ? err.message : String(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="mx-auto max-w-6xl">
      <div className="mb-4 flex items-start gap-2">
        <h1 className="text-xl font-semibold">Launch an instance</h1>
        <span
          className="mt-1 text-muted-foreground"
          title="Wizard estilo AWS EC2 — KVM na plataforma ihuull."
        >
          <Info className="size-4" aria-hidden />
        </span>
      </div>

      {loadError ? (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          <span>{loadError}</span>
          <Button type="button" variant="outline" size="sm" onClick={() => void reloadAll()}>
            Retry
          </Button>
        </div>
      ) : null}

      {submitError ? (
        <div className="mb-4 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {submitError}
        </div>
      ) : null}

      <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
        <div className="min-w-0 flex-1 space-y-3">
          {loading && !initialized ? (
            <LoadingSkeleton />
          ) : (
            <>
              <LaunchWizardSection
                id="launch-name"
                title="Name and tags"
                infoTitle="Nome da instância; tags adicionais chegam em P3 (#137)."
                open={openSections.name}
                onToggle={() => toggleSection('name')}
              >
                <div className="space-y-1">
                  <Label htmlFor="launch-name">Name</Label>
                  <Input
                    id="launch-name"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="my-instance"
                    required
                    autoFocus
                  />
                </div>
                <p className="text-xs text-muted-foreground">
                  <button type="button" className="text-primary hover:underline" disabled>
                    Add additional tags
                  </button>{' '}
                  — P3 (#137)
                </p>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-ami"
                title="Application and OS Images (Amazon Machine Image)"
                infoTitle="AMI / imagem base do SO."
                open={openSections.ami}
                onToggle={() => toggleSection('ami')}
              >
                <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                  {images.length === 0 ? (
                    <p className="text-sm text-muted-foreground sm:col-span-3">
                      Nenhuma imagem disponível.
                    </p>
                  ) : (
                    images.map((img) => {
                      const active = imageId === img.image_id
                      const win = isWindowsOs(img.os_type)
                      return (
                        <button
                          key={img.image_id}
                          type="button"
                          onClick={() => setImageId(img.image_id)}
                          className={cn(
                            'rounded-lg border px-3 py-3 text-left transition-colors',
                            active
                              ? 'border-primary bg-primary/10'
                              : 'border-white/10 hover:border-white/25 hover:bg-white/5',
                          )}
                        >
                          <div className="flex items-start justify-between gap-2">
                            <span className="text-sm font-medium leading-tight">{img.name}</span>
                            {win ? (
                              <Badge variant="outline">Windows</Badge>
                            ) : (
                              <Badge variant="secondary">Linux</Badge>
                            )}
                          </div>
                          <p className="mt-1 font-mono text-[11px] text-muted-foreground">
                            {img.image_id}
                            {img.version ? ` · ${img.version}` : ''}
                          </p>
                        </button>
                      )
                    })
                  )}
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-type"
                title="Instance type"
                infoTitle="SKU ec2.* — vCPU, RAM e disco root do plano."
                open={openSections.type}
                onToggle={() => toggleSection('type')}
              >
                <div className="space-y-1">
                  <Label htmlFor="launch-plan">Instance type</Label>
                  <select
                    id="launch-plan"
                    className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                    value={planName}
                    onChange={(e) => setPlanName(e.target.value)}
                  >
                    {(plans.length
                      ? plans
                      : [{ name: 'ec2.micro', vcpu: 1, memory_mb: 2048, disk_gb: 40, os_types: [] }]
                    ).map((p) => {
                      const blocked = windows && !planSupportsWindows(p)
                      return (
                        <option key={p.name} value={p.name} disabled={blocked}>
                          {p.name} · {p.vcpu} vCPU · {planMemoryMb(p)} MB · {p.disk_gb} GB
                          {blocked ? ' (Requer ≥ 4 GB para Windows)' : ''}
                        </option>
                      )
                    })}
                  </select>
                  {windows ? (
                    <p className="text-xs text-amber-400">
                      Windows Server exige ≥ 4 GB RAM — plano mínimo sugerido:{' '}
                      <span className="font-mono">ec2.small</span>.
                    </p>
                  ) : null}
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-key"
                title="Key pair (login)"
                infoTitle="Chave SSH para Linux; RDP password separado no Windows."
                open={openSections.key}
                onToggle={() => toggleSection('key')}
              >
                <div className="flex flex-col gap-3 sm:flex-row sm:items-end">
                  <div className="min-w-0 flex-1 space-y-1">
                    <Label htmlFor="launch-key">Key pair name</Label>
                    <select
                      id="launch-key"
                      className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                      value={sshKeyId}
                      onChange={(e) => setSshKeyId(e.target.value)}
                    >
                      <option value="">Proceed without a key pair</option>
                      {keys.map((k) => (
                        <option key={k.id} value={String(k.id)}>
                          {k.name} · {k.fingerprint}
                        </option>
                      ))}
                    </select>
                  </div>
                  <Button type="button" variant="outline" onClick={() => setCreateKeyOpen(true)}>
                    Create new key pair
                  </Button>
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-network"
                title="Network settings"
                infoTitle="VPC/subnet stub; SG aplicado pós-create até API aceitar no launch (#137)."
                open={openSections.network}
                onToggle={() => toggleSection('network')}
              >
                <div className="space-y-3 text-sm">
                  <p className="text-muted-foreground">
                    VPC: <span className="font-mono text-foreground">default (overlay XEC2)</span> ·
                    Subnet: auto · Public IP: via XDNS quando aplicável
                  </p>
                  <div className="space-y-1">
                    <Label htmlFor="launch-sg">Firewall (security group)</Label>
                    <select
                      id="launch-sg"
                      className="flex h-9 w-full rounded-md border border-input bg-transparent px-3 text-sm"
                      value={sgId}
                      onChange={(e) => setSgId(e.target.value)}
                    >
                      <option value="">Default platform group</option>
                      {securityGroups.map((sg) => (
                        <option key={sg.id} value={String(sg.id)}>
                          {sg.name}
                          {sg.description ? ` — ${sg.description}` : ''}
                        </option>
                      ))}
                    </select>
                    <p className="text-xs text-muted-foreground">
                      Selecção visual no launch será ligada à API em P3 (#137). Regras SSH/HTTP/HTTPS
                      na consola Security groups.
                    </p>
                  </div>
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-storage"
                title="Configure storage"
                infoTitle="Disco root derivado do instance type."
                open={openSections.storage}
                onToggle={() => toggleSection('storage')}
              >
                <div className="rounded border border-border/60 bg-muted/10 px-3 py-2 text-sm">
                  <p className="font-medium">Volume 1 (Root)</p>
                  <p className="mt-1 text-muted-foreground">
                    {selectedPlan
                      ? `${selectedPlan.disk_gb} GiB · gp3 (from plan ${selectedPlan.name})`
                      : 'Escolha um instance type'}
                  </p>
                  <p className="mt-2 text-xs text-muted-foreground">
                    Volumes adicionais e tipo editável — P3 (#137).
                  </p>
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-advanced"
                title="Advanced details"
                infoTitle="Cloud-init / user-data para bootstrap."
                open={openSections.advanced}
                onToggle={() => toggleSection('advanced')}
              >
                <div className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-1">
                    <Label htmlFor="launch-host">Hostname (optional)</Label>
                    <Input
                      id="launch-host"
                      value={hostname}
                      onChange={(e) => setHostname(e.target.value)}
                      placeholder="opcional"
                    />
                  </div>
                </div>
                <div className="space-y-1">
                  <Label htmlFor="launch-ud">User data — optional</Label>
                  <Textarea
                    id="launch-ud"
                    value={userData}
                    onChange={(e) => setUserData(e.target.value)}
                    rows={6}
                    placeholder={placeholder}
                    className="font-mono text-xs"
                  />
                </div>
              </LaunchWizardSection>
            </>
          )}
        </div>

        <LaunchSummaryPanel
          className="w-full lg:w-72 xl:w-80"
          lines={summaryLines}
          instanceCount={instanceCount}
          onInstanceCountChange={() => {}}
          loading={loading && !initialized}
          submitting={submitting}
          canLaunch={!!name.trim() && !loading}
          onLaunch={() => void handleLaunch()}
        />
      </div>

      <CreateKeyPairDialog
        open={createKeyOpen}
        onOpenChange={setCreateKeyOpen}
        onCreated={(id) => {
          void reloadKeys()
          setSshKeyId(String(id))
        }}
      />
    </div>
  )
}
