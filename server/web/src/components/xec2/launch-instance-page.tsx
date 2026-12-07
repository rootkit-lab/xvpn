import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { AlertTriangle, Info } from 'lucide-react'
import { toast } from 'sonner'
import {
  api,
  type XEC2Image,
  type XEC2KeyPair,
  type XEC2Plan,
  type XEC2SecurityGroup,
} from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { CreateKeyPairDialog } from './create-key-pair-dialog'
import { LaunchAmiSelector } from './launch-ami-selector'
import { LaunchSummaryPanel } from './launch-summary-panel'
import { LaunchWizardSection } from './launch-wizard-section'
import type { LaunchNetworkRules, LaunchSgMode, LaunchTagRow } from './launch-types'
import {
  buildLaunchSummaryLines,
  buildLaunchTags,
  clampRootDiskGiB,
  encodeLaunchUserData,
  isWindowsOs,
  pickWindowsSafePlan,
  planMemoryMb,
  planSupportsWindows,
  rememberRecentAmi,
  sgShowsAnywhereWarning,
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

const DEFAULT_RULES: LaunchNetworkRules = {
  ssh: true,
  http: false,
  https: false,
  sshSource: 'anywhere',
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

async function ensureSecurityGroup(
  sgName: string,
  rules: LaunchNetworkRules,
): Promise<number> {
  const name = sgName.trim() || `launch-${Date.now()}`
  const sg = await api.createXEC2SecurityGroup({
    name,
    description: 'Created from launch wizard',
  })
  const cidr = rules.sshSource === 'anywhere' ? '0.0.0.0/0' : '10.66.0.0/16'
  const tasks: Promise<unknown>[] = []
  if (rules.ssh) {
    tasks.push(
      api.addXEC2SecurityRule(sg.id, {
        direction: 'ingress',
        protocol: 'tcp',
        port_range: '22',
        cidr,
        action: 'SSH',
      }),
    )
  }
  if (rules.http) {
    tasks.push(
      api.addXEC2SecurityRule(sg.id, {
        direction: 'ingress',
        protocol: 'tcp',
        port_range: '80',
        cidr: '0.0.0.0/0',
        action: 'HTTP',
      }),
    )
  }
  if (rules.https) {
    tasks.push(
      api.addXEC2SecurityRule(sg.id, {
        direction: 'ingress',
        protocol: 'tcp',
        port_range: '443',
        cidr: '0.0.0.0/0',
        action: 'HTTPS',
      }),
    )
  }
  await Promise.all(tasks)
  return sg.id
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
  const [extraTags, setExtraTags] = useState<LaunchTagRow[]>([])
  const [planName, setPlanName] = useState('')
  const [imageId, setImageId] = useState('')
  const [hostname, setHostname] = useState('')
  const [userData, setUserData] = useState('')
  const [userDataBase64, setUserDataBase64] = useState(false)
  const [sshKeyId, setSshKeyId] = useState('')
  const [sgMode, setSgMode] = useState<LaunchSgMode>('create')
  const [sgId, setSgId] = useState('')
  const [newSgName, setNewSgName] = useState('')
  const [networkRules, setNetworkRules] = useState<LaunchNetworkRules>(DEFAULT_RULES)
  const [rootDiskGiB, setRootDiskGiB] = useState(40)
  const [volumeType, setVolumeType] = useState<'gp2' | 'gp3'>('gp3')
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
  const sgWarning = sgShowsAnywhereWarning(networkRules)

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
    if (!selectedPlan) return
    setRootDiskGiB((cur) =>
      clampRootDiskGiB(cur || selectedPlan.disk_gb, selectedPlan, selectedImage?.min_disk_gb),
    )
  }, [selectedPlan, selectedImage?.min_disk_gb])

  useEffect(() => {
    if (!windows) return
    setPlanName((cur) => pickWindowsSafePlan(plans, cur))
  }, [windows, plans])

  useEffect(() => {
    if (name.trim() && !newSgName.trim()) {
      setNewSgName(`${name.trim()}-sg`)
    }
  }, [name, newSgName])

  const placeholder = useMemo(() => userDataPlaceholder(osType), [osType])

  const sgSummaryLabel = useMemo(() => {
    if (sgMode === 'create') {
      const bits = [
        networkRules.ssh ? `SSH (${networkRules.sshSource === 'anywhere' ? '0.0.0.0/0' : 'VPN'})` : null,
        networkRules.http ? 'HTTP' : null,
        networkRules.https ? 'HTTPS' : null,
      ].filter(Boolean)
      return `New: ${newSgName.trim() || '(auto)'}${bits.length ? ` · ${bits.join(', ')}` : ''}`
    }
    return selectedSg ? selectedSg.name : 'Default platform group'
  }, [sgMode, networkRules, newSgName, selectedSg])

  const tagsSummary = useMemo(() => {
    const tags = buildLaunchTags(name, extraTags)
    if (!tags) return undefined
    return Object.entries(tags)
      .map(([k, v]) => `${k}=${v}`)
      .join(', ')
  }, [name, extraTags])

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
        sgLabel: sgSummaryLabel,
        storageLabel: selectedPlan
          ? `1 volume(s) — ${rootDiskGiB} GiB root (${volumeType})`
          : undefined,
        tagsLabel: tagsSummary,
        userDataLabel: userData.trim()
          ? userDataBase64
            ? 'base64 (as provided)'
            : 'plain text → base64'
          : undefined,
      }),
    [
      selectedImage,
      selectedPlan,
      selectedKey,
      sgSummaryLabel,
      planName,
      rootDiskGiB,
      volumeType,
      tagsSummary,
      userData,
      userDataBase64,
    ],
  )

  function toggleSection(id: SectionId) {
    setOpenSections((prev) => ({ ...prev, [id]: !prev[id] }))
  }

  async function reloadAll() {
    await Promise.all([reloadPlans(), reloadImages(), reloadKeys(), reloadSgs()])
  }

  function addTagRow() {
    setExtraTags((rows) => [...rows, { key: '', value: '' }])
  }

  function updateTagRow(index: number, patch: Partial<LaunchTagRow>) {
    setExtraTags((rows) => rows.map((r, i) => (i === index ? { ...r, ...patch } : r)))
  }

  function removeTagRow(index: number) {
    setExtraTags((rows) => rows.filter((_, i) => i !== index))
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
    const disk = clampRootDiskGiB(rootDiskGiB, selectedPlan, selectedImage?.min_disk_gb)
    if (selectedImage?.min_disk_gb && disk < selectedImage.min_disk_gb) {
      setSubmitError(`Disco root mínimo para esta AMI: ${selectedImage.min_disk_gb} GiB`)
      setOpenSections((p) => ({ ...p, storage: true }))
      return
    }

    setSubmitting(true)
    try {
      let securityGroupId: number | undefined
      if (sgMode === 'select' && sgId) {
        securityGroupId = Number(sgId)
      } else if (sgMode === 'create') {
        securityGroupId = await ensureSecurityGroup(newSgName || `${name.trim()}-sg`, networkRules)
      }

      await api.createXEC2Instance({
        name: name.trim(),
        plan_name: planName,
        os_type: osType,
        hostname: hostname.trim() || undefined,
        image_id: imageId || undefined,
        user_data: encodeLaunchUserData(userData, userDataBase64),
        ssh_key_id: sshKeyId ? Number(sshKeyId) : undefined,
        security_group_id: securityGroupId,
        disk_gb: disk,
        tags: buildLaunchTags(name, extraTags),
      })
      if (imageId) rememberRecentAmi(imageId)
      toast.success('Instância lançada')
      navigate('/xec2')
    } catch (err) {
      setSubmitError(err instanceof Error ? err.message : String(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="mx-auto h-full max-w-6xl overflow-y-auto">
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
                infoTitle="Nome da instância e tags Name/key-value."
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
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <Label>Additional tags</Label>
                    <Button type="button" variant="outline" size="sm" onClick={addTagRow}>
                      Add tag
                    </Button>
                  </div>
                  {extraTags.length === 0 ? (
                    <p className="text-xs text-muted-foreground">Opcional — além da tag Name.</p>
                  ) : (
                    extraTags.map((row, i) => (
                      <div key={i} className="flex flex-wrap gap-2">
                        <Input
                          aria-label={`Tag key ${i + 1}`}
                          placeholder="Key"
                          value={row.key}
                          onChange={(e) => updateTagRow(i, { key: e.target.value })}
                          className="min-w-[8rem] flex-1"
                        />
                        <Input
                          aria-label={`Tag value ${i + 1}`}
                          placeholder="Value"
                          value={row.value}
                          onChange={(e) => updateTagRow(i, { value: e.target.value })}
                          className="min-w-[8rem] flex-[2]"
                        />
                        <Button type="button" variant="ghost" size="sm" onClick={() => removeTagRow(i)}>
                          Remove
                        </Button>
                      </div>
                    ))
                  )}
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-ami"
                title="Application and OS Images (Amazon Machine Image)"
                infoTitle="AMI — Quick Start, recents e dropdown."
                open={openSections.ami}
                onToggle={() => toggleSection('ami')}
              >
                {images.length === 0 ? (
                  <p className="text-sm text-muted-foreground">Nenhuma imagem disponível.</p>
                ) : (
                  <LaunchAmiSelector
                    images={images}
                    imageId={imageId}
                    planName={planName}
                    onSelect={setImageId}
                  />
                )}
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-type"
                title="Instance type"
                infoTitle="SKU ec2.* — vCPU, RAM e disco máximo do plano."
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
                          {p.name} · {p.vcpu} vCPU · {planMemoryMb(p)} MB · {p.disk_gb} GB max
                          {blocked ? ' (Requer ≥ 4 GB para Windows)' : ''}
                        </option>
                      )
                    })}
                  </select>
                  {windows ? (
                    <p className="text-xs text-amber-400">
                      Windows Server exige ≥ 4 GB RAM — plano mínimo:{' '}
                      <span className="font-mono">ec2.small</span>.
                    </p>
                  ) : null}
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-key"
                title="Key pair (login)"
                infoTitle="Gere par novo (download único) ou importe .pub."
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
                    Create key pair
                  </Button>
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-network"
                title="Network settings"
                infoTitle="VPC stub, security group create/select, regras SSH/HTTP/HTTPS."
                open={openSections.network}
                onToggle={() => toggleSection('network')}
              >
                <div className="space-y-4 text-sm">
                  <p className="text-muted-foreground">
                    VPC: <span className="font-mono text-foreground">default (overlay XEC2)</span> ·
                    Subnet: auto · Public IP: via XDNS · Auto-assign public IP: Yes
                  </p>

                  <fieldset className="space-y-2">
                    <legend className="text-sm font-medium">Firewall (security group)</legend>
                    <div className="flex flex-wrap gap-4">
                      <label className="flex items-center gap-2">
                        <input
                          type="radio"
                          name="sg-mode"
                          checked={sgMode === 'create'}
                          onChange={() => setSgMode('create')}
                        />
                        Create security group
                      </label>
                      <label className="flex items-center gap-2">
                        <input
                          type="radio"
                          name="sg-mode"
                          checked={sgMode === 'select'}
                          onChange={() => setSgMode('select')}
                        />
                        Select existing
                      </label>
                    </div>
                  </fieldset>

                  {sgMode === 'create' ? (
                    <div className="space-y-3 rounded border border-border/60 bg-muted/10 p-3">
                      <div className="space-y-1">
                        <Label htmlFor="launch-sg-name">New security group name</Label>
                        <Input
                          id="launch-sg-name"
                          value={newSgName}
                          onChange={(e) => setNewSgName(e.target.value)}
                          placeholder="my-instance-sg"
                        />
                      </div>
                      <div className="space-y-2">
                        <p className="text-xs font-medium text-muted-foreground">Inbound rules</p>
                        <label className="flex flex-wrap items-center gap-2">
                          <input
                            type="checkbox"
                            checked={networkRules.ssh}
                            onChange={(e) =>
                              setNetworkRules((r) => ({ ...r, ssh: e.target.checked }))
                            }
                          />
                          SSH from
                          <select
                            className="h-8 rounded border border-input bg-transparent px-2 text-xs"
                            value={networkRules.sshSource}
                            disabled={!networkRules.ssh}
                            onChange={(e) =>
                              setNetworkRules((r) => ({
                                ...r,
                                sshSource: e.target.value as LaunchNetworkRules['sshSource'],
                              }))
                            }
                          >
                            <option value="anywhere">Anywhere (0.0.0.0/0)</option>
                            <option value="vpn">My IP / VPN (10.66.0.0/16)</option>
                          </select>
                        </label>
                        <label className="flex items-center gap-2">
                          <input
                            type="checkbox"
                            checked={networkRules.http}
                            onChange={(e) =>
                              setNetworkRules((r) => ({ ...r, http: e.target.checked }))
                            }
                          />
                          HTTP (80) from Anywhere
                        </label>
                        <label className="flex items-center gap-2">
                          <input
                            type="checkbox"
                            checked={networkRules.https}
                            onChange={(e) =>
                              setNetworkRules((r) => ({ ...r, https: e.target.checked }))
                            }
                          />
                          HTTPS (443) from Anywhere
                        </label>
                      </div>
                    </div>
                  ) : (
                    <div className="space-y-1">
                      <Label htmlFor="launch-sg">Security group</Label>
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
                    </div>
                  )}

                  {sgWarning ? (
                    <div className="flex gap-2 rounded border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                      <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden />
                      <p>
                        Regra com origem <span className="font-mono">0.0.0.0/0</span> expõe portas
                        à Internet pública. Prefira CIDR VPN ou restrinja SSH.
                      </p>
                    </div>
                  ) : null}
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-storage"
                title="Configure storage"
                infoTitle="Disco root editável dentro do máximo do instance type."
                open={openSections.storage}
                onToggle={() => toggleSection('storage')}
              >
                <div className="space-y-3">
                  <div className="flex flex-wrap items-end gap-3 rounded border border-border/60 bg-muted/10 px-3 py-3">
                    <div className="space-y-1">
                      <p className="text-sm font-medium">Volume 1 (Root)</p>
                      <p className="text-xs text-muted-foreground">
                        Máx. {selectedPlan?.disk_gb ?? '—'} GiB (plano {selectedPlan?.name ?? planName})
                      </p>
                    </div>
                    <div className="flex flex-wrap items-end gap-2">
                      <div className="space-y-1">
                        <Label htmlFor="launch-disk">Size (GiB)</Label>
                        <Input
                          id="launch-disk"
                          type="number"
                          min={selectedImage?.min_disk_gb ?? 8}
                          max={selectedPlan?.disk_gb ?? 320}
                          value={rootDiskGiB}
                          onChange={(e) =>
                            setRootDiskGiB(
                              clampRootDiskGiB(
                                Number(e.target.value) || 8,
                                selectedPlan,
                                selectedImage?.min_disk_gb,
                              ),
                            )
                          }
                          className="h-9 w-24"
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor="launch-vol-type">Type</Label>
                        <select
                          id="launch-vol-type"
                          className="flex h-9 rounded-md border border-input bg-transparent px-2 text-sm"
                          value={volumeType}
                          onChange={(e) => setVolumeType(e.target.value as 'gp2' | 'gp3')}
                        >
                          <option value="gp3">gp3</option>
                          <option value="gp2">gp2</option>
                        </select>
                      </div>
                    </div>
                  </div>
                  <Button type="button" variant="outline" size="sm" disabled title="Volumes extra — P4">
                    Add volume
                  </Button>
                </div>
              </LaunchWizardSection>

              <LaunchWizardSection
                id="launch-advanced"
                title="Advanced details"
                infoTitle="Cloud-init / user-data; marque base64 se já codificado."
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
                  <label className="flex items-center gap-2 text-xs text-muted-foreground">
                    <input
                      type="checkbox"
                      checked={userDataBase64}
                      onChange={(e) => setUserDataBase64(e.target.checked)}
                    />
                    Input is already base64-encoded
                  </label>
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
        windowsTarget={windows}
        onCreated={(id) => {
          void reloadKeys()
          setSshKeyId(String(id))
        }}
      />
    </div>
  )
}
