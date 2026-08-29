import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'
import { api, ApiError, type CodespaceLLMProvider, type ConfigResponse } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ProgressBar } from '@/components/ui/progress-bar'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ModelsPage } from '@/pages/models-page'
import { BackupsPage } from '@/pages/backups-page'

const CORE_TABS = ['gerais', 'models', 'backups', 'assistente'] as const
type CoreTab = (typeof CORE_TABS)[number]

function parseTab(raw: string | null): CoreTab {
  if (raw && (CORE_TABS as readonly string[]).includes(raw)) return raw as CoreTab
  return 'gerais'
}

export function SettingsPage() {
  const { user: caller } = useAuth()
  const canEdit = isAdminRole(caller?.role) && canWriteAdminProduct(caller?.role, caller?.products, 'core')
  const isSuper = caller?.role === 'super_admin'
  const [params, setParams] = useSearchParams()
  const tab = useMemo(() => parseTab(params.get('tab')), [params])

  function setTab(next: string) {
    const t = parseTab(next)
    if (t === 'backups' && !isSuper) {
      setParams({}, { replace: true })
      return
    }
    setParams(t === 'gerais' ? {} : { tab: t }, { replace: true })
  }

  return (
    <div className="flex flex-col gap-6">
      <div>
        <p className="hud-label text-muted-foreground/70">XVPN</p>
        <h2 className="font-display text-2xl font-semibold tracking-tight">Configurações</h2>
        <p className="mt-1 text-sm text-muted-foreground">
          Política do produto core: rede, catálogo LLM
          {isSuper ? ', backups' : ''} e assistente XCODESPACES.
        </p>
      </div>

      <Tabs value={tab === 'backups' && !isSuper ? 'gerais' : tab} onValueChange={setTab} className="gap-4">
        <TabsList variant="line">
          <TabsTrigger value="gerais">Gerais</TabsTrigger>
          <TabsTrigger value="models">Models</TabsTrigger>
          {isSuper ? <TabsTrigger value="backups">Backups</TabsTrigger> : null}
          <TabsTrigger value="assistente">Assistente</TabsTrigger>
        </TabsList>
        <TabsContent value="gerais">
          <GeraisPanel canEdit={canEdit} />
        </TabsContent>
        <TabsContent value="models">
          <ModelsPage />
        </TabsContent>
        {isSuper ? (
          <TabsContent value="backups">
            <BackupsPage />
          </TabsContent>
        ) : null}
        <TabsContent value="assistente">
          <CodespaceLLMCard canEdit={canEdit} />
        </TabsContent>
      </Tabs>
    </div>
  )
}

function GeraisPanel({ canEdit }: { canEdit: boolean }) {
  const fetchConfig = useCallback(() => api.getConfig(), [])
  const { data: config, loading, error, reload } = usePollingData(fetchConfig, 60_000)

  return (
    <div className="flex flex-col gap-6">
      {error && <p className="text-sm text-destructive">{error}</p>}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Rede WireGuard</CardTitle>
          <CardDescription>
            Alterar sub-rede, porta ou endpoint em runtime quebraria peers e firewall — continue via
            variáveis de ambiente do servidor (ver <code>server/README.md</code>) e reinicie o serviço.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {loading || !config ? (
            <Skeleton className="h-40 w-full" />
          ) : (
            <dl className="grid gap-4 sm:grid-cols-2">
              <SettingItem label="Interface" value={config.wireguard_interface} />
              <SettingItem label="Endereço da interface" value={config.wireguard_address} />
              <SettingItem label="Sub-rede de peers" value={config.wireguard_allowed_subnet} />
              <SettingItem label="Porta de escuta (UDP)" value={String(config.wireguard_listen_port)} />
              <SettingItem label="Endpoint público" value={config.wireguard_endpoint} />
              <SettingItem label="Chave pública do servidor" value={config.server_public_key} mono />
            </dl>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">DNS da intranet</CardTitle>
          <CardDescription>
            A zona <code>*.corp.ihuull.com</code> não se edita aqui. Use{' '}
            <Link to="/admin/dns" className="underline underline-offset-4">
              /admin/dns
            </Link>{' '}
            (forwarders, registros A, apply no dnsmasq). Bind fixo em <code>10.66.66.1:53</code>.
          </CardDescription>
        </CardHeader>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">Validades</CardTitle>
          <CardDescription>
            Persistidas no banco (sobrevivem a restart). Sessões JWT já emitidas mantêm a expiração
            original até renovar o login.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {loading || !config ? (
            <Skeleton className="h-28 w-full" />
          ) : canEdit ? (
            <TTLEditForm config={config} onSaved={reload} />
          ) : (
            <dl className="grid gap-4 sm:grid-cols-2">
              <SettingItem label="Validade do convite" value={`${config.invite_token_ttl_minutes} min`} />
              <SettingItem label="Validade da sessão do painel" value={`${config.jwt_token_ttl_minutes} min`} />
            </dl>
          )}
        </CardContent>
      </Card>
    </div>
  )
}

function TTLEditForm({ config, onSaved }: { config: ConfigResponse; onSaved: () => void }) {
  const [inviteTTL, setInviteTTL] = useState(String(config.invite_token_ttl_minutes))
  const [jwtTTL, setJwtTTL] = useState(String(config.jwt_token_ttl_minutes))
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError(null)
    const invite = Number(inviteTTL)
    const jwt = Number(jwtTTL)
    if (!Number.isFinite(invite) || !Number.isFinite(jwt)) {
      setError('Informe números válidos')
      return
    }
    setSubmitting(true)
    try {
      await api.updateConfig({
        invite_token_ttl_minutes: invite,
        jwt_token_ttl_minutes: jwt,
      })
      toast.success('Validades atualizadas')
      onSaved()
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : 'Falha ao salvar'
      setError(msg)
      toast.error(msg)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="flex max-w-md flex-col gap-4">
      <div className="flex flex-col gap-2">
        <Label htmlFor="invite-ttl">Validade do convite (minutos)</Label>
        <Input
          id="invite-ttl"
          type="number"
          min={1}
          max={10080}
          value={inviteTTL}
          onChange={(e) => setInviteTTL(e.target.value)}
          disabled={submitting}
        />
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="jwt-ttl">Validade da sessão do painel (minutos)</Label>
        <Input
          id="jwt-ttl"
          type="number"
          min={5}
          max={10080}
          value={jwtTTL}
          onChange={(e) => setJwtTTL(e.target.value)}
          disabled={submitting}
        />
      </div>
      {submitting && <ProgressBar label="Salvando…" />}
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button type="submit" disabled={submitting}>
        {submitting ? 'Salvando…' : 'Salvar'}
      </Button>
    </form>
  )
}

const LLM_CUSTOM = '__custom__'
const selectClass = 'border-input bg-background h-9 rounded-md border px-3 text-sm'

function CodespaceLLMCard({ canEdit }: { canEdit: boolean }) {
  const fetchLLM = useCallback(() => api.getCodespaceLLMSettings(), [])
  const { data, loading, reload } = usePollingData(fetchLLM, 60_000)
  const [provider, setProvider] = useState<CodespaceLLMProvider>('glm')
  const [baseURL, setBaseURL] = useState('')
  const [model, setModel] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [busy, setBusy] = useState<'save' | 'test' | null>(null)

  useEffect(() => {
    if (!data) return
    setProvider(data.provider)
    setBaseURL(data.base_url)
    setModel(data.model)
  }, [data])

  const catalog = data?.catalog?.[provider] ?? []
  const known = catalog.some((opt) => opt.id === model)
  const modelSelect = catalog.length === 0 ? LLM_CUSTOM : known ? model : LLM_CUSTOM

  function draft() {
    return {
      provider,
      base_url: baseURL,
      model,
      ...(apiKey.trim() ? { api_key: apiKey } : {}),
    }
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    setBusy('save')
    try {
      await api.updateCodespaceLLMSettings(draft())
      setApiKey('')
      toast.success('Assistente XCODESPACES salvo')
      await reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao salvar o assistente')
    } finally {
      setBusy(null)
    }
  }

  async function test() {
    setBusy('test')
    try {
      const got = await api.testCodespaceLLM(draft())
      toast.success(`Modelo ${got.model} ok: ${got.text || 'respondeu'}`)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no teste do assistente')
    } finally {
      setBusy(null)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Assistente XCODESPACES</CardTitle>
        <CardDescription>
          Legado (singleton). Preferir o catálogo em{' '}
          <Link to="/admin/settings?tab=models" className="underline underline-offset-4">
            Models
          </Link>
          . Keys só no VPS — GET nunca devolve plaintext. Service token de containers vive em{' '}
          <Link to="/admin/xcontainers/settings" className="underline underline-offset-4">
            XCONTAINERS → Configurações
          </Link>
          .
        </CardDescription>
      </CardHeader>
      <CardContent>
        {loading || !data ? (
          <Skeleton className="h-40 w-full" />
        ) : canEdit ? (
          <form onSubmit={save} className="flex max-w-lg flex-col gap-4">
            <div className="flex flex-col gap-2">
              <Label htmlFor="llm-provider">Provedor</Label>
              <select
                id="llm-provider"
                className={selectClass}
                value={provider}
                onChange={(e) => {
                  const next = e.target.value as CodespaceLLMProvider
                  setProvider(next)
                  const first = data.catalog?.[next]?.[0]
                  if (first) setModel(first.id)
                }}
                disabled={busy !== null}
              >
                <option value="glm">GLM (Zhipu)</option>
                <option value="openai">OpenAI</option>
                <option value="anthropic">Anthropic</option>
                <option value="compatible">OpenAI-compatível</option>
              </select>
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="llm-base">Base URL</Label>
              <Input
                id="llm-base"
                value={baseURL}
                onChange={(e) => setBaseURL(e.target.value)}
                placeholder="https://open.bigmodel.cn/api/paas/v4"
                disabled={busy !== null}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="llm-model">Modelo</Label>
              {catalog.length > 0 ? (
                <select
                  id="llm-model"
                  className={selectClass}
                  value={modelSelect}
                  onChange={(e) => {
                    const v = e.target.value
                    if (v === LLM_CUSTOM) {
                      if (known) setModel('')
                      return
                    }
                    setModel(v)
                  }}
                  disabled={busy !== null}
                >
                  {catalog.map((opt) => (
                    <option key={opt.id} value={opt.id}>
                      {opt.label}
                    </option>
                  ))}
                  <option value={LLM_CUSTOM}>Outro…</option>
                </select>
              ) : null}
              {(catalog.length === 0 || modelSelect === LLM_CUSTOM) && (
                <Input
                  id="llm-model-custom"
                  value={model}
                  onChange={(e) => setModel(e.target.value)}
                  placeholder="id do modelo"
                  disabled={busy !== null}
                />
              )}
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="llm-key">API key {data.has_key ? '(•••• gravada — vazio mantém)' : ''}</Label>
              <Input
                id="llm-key"
                type="password"
                autoComplete="off"
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                placeholder={data.has_key ? '••••' : ''}
                disabled={busy !== null}
              />
            </div>
            {busy && <ProgressBar label={busy === 'test' ? 'Testando…' : 'Salvando…'} />}
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" disabled={busy !== null} onClick={() => void test()}>
                {busy === 'test' ? 'Testando…' : 'Testar'}
              </Button>
              <Button type="submit" disabled={busy !== null}>
                {busy === 'save' ? 'Salvando…' : 'Salvar assistente'}
              </Button>
            </div>
          </form>
        ) : (
          <dl className="grid gap-4 sm:grid-cols-2">
            <SettingItem label="Provedor" value={data.provider} />
            <SettingItem label="Modelo" value={data.model} />
            <SettingItem label="Base URL" value={data.base_url} mono />
            <SettingItem label="Key" value={data.has_key ? '••••' : 'não configurada'} />
          </dl>
        )}
      </CardContent>
    </Card>
  )
}

function SettingItem({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className={mono ? 'break-all font-mono text-sm' : 'font-medium'}>{value}</dd>
    </div>
  )
}
