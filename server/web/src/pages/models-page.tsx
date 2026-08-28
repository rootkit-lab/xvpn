import { useCallback, useState } from 'react'
import { toast } from 'sonner'
import { api, ApiError, type LLMProviderAdmin } from '@/lib/api'
import { usePollingData } from '@/hooks/use-polling-data'
import { useAuth } from '@/lib/auth-context'
import { canWriteAdminProduct, isAdminRole } from '@/lib/roles'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export function ModelsPage() {
  const { user } = useAuth()
  const canEdit = isAdminRole(user?.role) && canWriteAdminProduct(user?.role, user?.products, 'core')
  const fetchProviders = useCallback(() => api.listLLMProviders(), [])
  const { data, loading, error, reload } = usePollingData(fetchProviders, 30_000)
  const items = data?.items ?? []
  const [busy, setBusy] = useState(false)
  const [showForm, setShowForm] = useState(false)
  const [slug, setSlug] = useState('')
  const [name, setName] = useState('')
  const [baseURL, setBaseURL] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [modelID, setModelID] = useState('')
  const [modelLabel, setModelLabel] = useState('')
  const [expand, setExpand] = useState<number | null>(null)

  async function createProvider() {
    setBusy(true)
    try {
      await api.createLLMProvider({
        slug: slug.trim(),
        display_name: name.trim() || slug.trim(),
        protocol: 'openai_compat',
        base_url: baseURL.trim(),
        api_key: apiKey.trim() || undefined,
      })
      setSlug('')
      setName('')
      setBaseURL('')
      setApiKey('')
      setShowForm(false)
      toast.success('Provider criado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar')
    } finally {
      setBusy(false)
    }
  }

  async function testProvider(p: LLMProviderAdmin) {
    setBusy(true)
    try {
      const got = await api.testLLMProvider(p.id)
      toast.success(`${got.model}: ${got.text || 'ok'}`)
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha no teste')
    } finally {
      setBusy(false)
    }
  }

  async function saveKey(p: LLMProviderAdmin, key: string) {
    if (!key.trim()) return
    setBusy(true)
    try {
      await api.patchLLMProvider(p.id, { api_key: key.trim() })
      toast.success('Key atualizada')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao gravar key')
    } finally {
      setBusy(false)
    }
  }

  async function addModel(providerId: number) {
    if (!modelID.trim()) return
    setBusy(true)
    try {
      await api.createLLMModel(providerId, {
        external_id: modelID.trim(),
        label: modelLabel.trim() || modelID.trim(),
        is_default: true,
      })
      setModelID('')
      setModelLabel('')
      toast.success('Model adicionado')
      reload()
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : 'Falha ao criar model')
    } finally {
      setBusy(false)
    }
  }

  if (loading && !data) {
    return error ? <p className="text-sm text-destructive">{error}</p> : <Skeleton className="h-48 w-full" />
  }

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Models (LLM APIs)</CardTitle>
          <CardDescription>
            Catálogo multi-provedor para XCODESPACES e swarms. Keys só no VPS — o GET nunca devolve plaintext.
          </CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {canEdit ? (
            <div className="flex gap-2">
              <Button size="sm" variant="outline" onClick={() => setShowForm((v) => !v)}>
                {showForm ? 'Cancelar' : 'Novo provider'}
              </Button>
            </div>
          ) : null}
          {showForm ? (
            <div className="grid max-w-xl gap-3 rounded-md border border-border/60 p-4">
              <div className="grid gap-2">
                <Label>Slug</Label>
                <Input value={slug} onChange={(e) => setSlug(e.target.value)} placeholder="openrouter" />
              </div>
              <div className="grid gap-2">
                <Label>Nome</Label>
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="OpenRouter" />
              </div>
              <div className="grid gap-2">
                <Label>Base URL</Label>
                <Input value={baseURL} onChange={(e) => setBaseURL(e.target.value)} placeholder="https://openrouter.ai/api/v1" />
              </div>
              <div className="grid gap-2">
                <Label>API key</Label>
                <Input type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} autoComplete="off" />
              </div>
              <Button size="sm" disabled={busy || !slug.trim()} onClick={() => void createProvider()}>
                Criar
              </Button>
            </div>
          ) : null}

          <ul className="flex flex-col gap-3">
            {items.map((p) => (
              <li key={p.id} className="rounded-md border border-border/60 p-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <p className="font-medium">
                      {p.display_name} <span className="text-muted-foreground">({p.slug})</span>
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {p.protocol} · {p.base_url || 'sem base URL'} · {p.models?.length ?? 0} models
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge variant={p.enabled ? 'default' : 'outline'}>{p.enabled ? 'enabled' : 'off'}</Badge>
                    <Badge variant="outline">{p.has_key ? 'key ok' : 'sem key'}</Badge>
                  </div>
                </div>
                {canEdit ? (
                  <div className="mt-3 flex flex-wrap gap-2">
                    <Button size="sm" variant="outline" disabled={busy || !p.has_key} onClick={() => void testProvider(p)}>
                      Testar
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setExpand(expand === p.id ? null : p.id)}>
                      {expand === p.id ? 'Ocultar' : 'Gerir'}
                    </Button>
                  </div>
                ) : null}
                {expand === p.id && canEdit ? (
                  <div className="mt-3 flex flex-col gap-3 border-t border-border/40 pt-3">
                    <div className="flex flex-wrap items-end gap-2">
                      <div className="grid min-w-48 flex-1 gap-1">
                        <Label className="text-xs">Nova API key</Label>
                        <Input
                          type="password"
                          placeholder="colar key…"
                          autoComplete="off"
                          onKeyDown={(e) => {
                            if (e.key === 'Enter') void saveKey(p, (e.target as HTMLInputElement).value)
                          }}
                        />
                      </div>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={busy}
                        onClick={(e) => {
                          const input = (e.currentTarget.parentElement?.querySelector('input') as HTMLInputElement | null)
                          if (input) void saveKey(p, input.value)
                        }}
                      >
                        Gravar key
                      </Button>
                    </div>
                    <ul className="text-sm text-muted-foreground">
                      {(p.models ?? []).map((m) => (
                        <li key={m.id}>
                          {m.external_id} — {m.label}
                          {m.is_default ? ' · default' : ''}
                          {!m.enabled ? ' · off' : ''}
                        </li>
                      ))}
                    </ul>
                    <div className="flex flex-wrap gap-2">
                      <Input
                        className="max-w-48"
                        value={modelID}
                        onChange={(e) => setModelID(e.target.value)}
                        placeholder="external_id"
                      />
                      <Input
                        className="max-w-48"
                        value={modelLabel}
                        onChange={(e) => setModelLabel(e.target.value)}
                        placeholder="label"
                      />
                      <Button size="sm" disabled={busy || !modelID.trim()} onClick={() => void addModel(p.id)}>
                        + Model
                      </Button>
                    </div>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>
    </div>
  )
}
