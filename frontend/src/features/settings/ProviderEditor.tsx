import {
  CheckCircle2,
  ChevronDown,
  ExternalLink,
  KeyRound,
  ListRestart,
  PlugZap,
  XCircle,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Field, Input, Textarea } from '@/components/ui/input'
import { Select } from '@/components/ui/menu'
import { Badge, Spinner } from '@/components/ui/misc'
import { api, type ProviderProbe, toApiError } from '@/lib/api'
import { errorText, useT } from '@/lib/i18n'
import { openExternal } from '@/lib/platform'
import type { ModelInfo, Preset, Provider, ProviderKind } from '@/lib/types'
import { cn } from '@/lib/utils'
import { useApp } from '@/stores/app'

export function ProviderMark({ name, className }: { name: string; className?: string }) {
  const letter = Array.from(name.trim())[0]?.toUpperCase() ?? '?'
  return (
    <span
      className={cn(
        'flex size-9 shrink-0 items-center justify-center rounded-xl bg-muted text-sm font-semibold text-foreground/80',
        className,
      )}
    >
      {letter}
    </span>
  )
}

/** Grid of provider presets grouped by region. */
export function PresetGallery({ presets, onPick }: { presets: Preset[]; onPick: (preset: Preset) => void }) {
  const t = useT()
  const regions: Preset['region'][] = ['global', 'cn', 'local']
  return (
    <div className="space-y-4">
      {regions.map((region) => {
        const items = presets.filter((p) => p.region === region && p.id !== 'custom')
        if (!items.length) return null
        return (
          <div key={region}>
            <div className="mb-2 text-xs font-semibold text-muted-foreground">
              {t(`settings.models.regions.${region}`)}
            </div>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              {items.map((preset) => (
                <button
                  key={preset.id}
                  type="button"
                  onClick={() => onPick(preset)}
                  className="flex items-center gap-2.5 rounded-xl border bg-card px-3 py-2.5 text-left text-[13px] font-medium transition-all hover:-translate-y-0.5 hover:border-primary/40 hover:shadow-soft"
                >
                  <ProviderMark name={preset.name} className="size-7 rounded-lg text-xs" />
                  <span className="truncate">{preset.name}</span>
                </button>
              ))}
            </div>
          </div>
        )
      })}
      <button
        type="button"
        onClick={() => onPick(presets.find((p) => p.id === 'custom')!)}
        className="flex w-full items-center gap-2.5 rounded-xl border border-dashed px-3 py-2.5 text-left text-[13px] text-muted-foreground hover:border-primary/40 hover:text-foreground"
      >
        <PlugZap className="size-4" />
        {t('settings.models.customProvider')}
      </button>
    </div>
  )
}

interface FormState {
  id?: string
  name: string
  preset: string
  kind: ProviderKind
  baseURL: string
  model: string
  apiKey: string
  temperature: string
  maxTokens: string
  headers: string
}

function toForm(provider: Partial<Provider> | undefined, preset: Preset | undefined): FormState {
  return {
    id: provider?.id,
    name: provider?.name ?? (preset && preset.id !== 'custom' ? preset.name : ''),
    preset: provider?.preset ?? preset?.id ?? 'custom',
    kind: provider?.kind ?? preset?.kind ?? 'openai',
    baseURL: provider?.baseURL ?? preset?.baseURL ?? '',
    model: provider?.model ?? preset?.suggestedModels?.[0] ?? '',
    apiKey: '',
    temperature: provider?.temperature === undefined ? '' : String(provider.temperature),
    maxTokens: provider?.maxTokens ? String(provider.maxTokens) : '',
    headers: Object.entries(provider?.headers ?? {})
      .map(([key, value]) => `${key}: ${value}`)
      .join('\n'),
  }
}

function parseHeaders(text: string) {
  const headers: Record<string, string> = {}
  for (const line of text.split('\n')) {
    const index = line.indexOf(':')
    if (index > 0) headers[line.slice(0, index).trim()] = line.slice(index + 1).trim()
  }
  return headers
}

function payload(form: FormState): Partial<Provider> & { apiKey?: string } {
  const temperature = form.temperature.trim() === '' ? undefined : Number(form.temperature)
  return {
    id: form.id,
    name: form.name.trim(),
    preset: form.preset,
    kind: form.kind,
    baseURL: form.baseURL.trim(),
    model: form.model.trim(),
    temperature: Number.isFinite(temperature) ? temperature : undefined,
    maxTokens: Number(form.maxTokens) || 0,
    headers: parseHeaders(form.headers),
    apiKey: form.apiKey.trim() || undefined,
  }
}

interface ProviderFormProps {
  provider?: Provider
  preset?: Preset
  onSaved: (provider: Provider) => void
  onCancel?: () => void
  submitLabel?: string
}

/** ProviderForm edits a provider with model discovery and connection test. */
export function ProviderForm({ provider, preset, onSaved, onCancel, submitLabel }: ProviderFormProps) {
  const t = useT()
  const presets = useApp((s) => s.boot?.presets ?? [])
  const upsert = useApp((s) => s.upsertProvider)
  const activePreset = presets.find((p) => p.id === (provider?.preset ?? preset?.id))
  const [form, setForm] = useState<FormState>(() => toForm(provider, preset))
  const [models, setModels] = useState<ModelInfo[]>([])
  const [loadingModels, setLoadingModels] = useState(false)
  const [testing, setTesting] = useState(false)
  const [test, setTest] = useState<{ ok: boolean; text: string }>()
  const [saving, setSaving] = useState(false)
  const [advanced, setAdvanced] = useState(false)
  const [error, setError] = useState<{ field?: string; message: string }>()

  useEffect(() => {
    setForm(toForm(provider, preset))
    setModels([])
    setTest(undefined)
    setError(undefined)
  }, [provider, preset])

  const set = <K extends keyof FormState>(key: K, value: FormState[K]) =>
    setForm((f) => ({ ...f, [key]: value }))
  const probe = (): ProviderProbe => ({
    providerID: form.id,
    draft: payload(form),
    apiKey: form.apiKey.trim() || undefined,
    model: form.model.trim(),
  })
  const custom = form.preset === 'custom'
  const keyRequired = activePreset?.requiresKey ?? false

  async function fetchModels() {
    setLoadingModels(true)
    setError(undefined)
    try {
      const list = await api.listModels(probe())
      setModels(list)
      toast.success(t('settings.models.modelsFound', { n: list.length }))
    } catch (err) {
      const apiError = toApiError(err)
      setError({
        field: apiError.field,
        message: [errorText(t, apiError.code, apiError.message), apiError.detail].filter(Boolean).join(' — '),
      })
    } finally {
      setLoadingModels(false)
    }
  }

  async function runTest() {
    setTesting(true)
    setTest(undefined)
    try {
      const result = await api.testProvider(probe())
      setTest({ ok: true, text: t('settings.models.testOk', { ms: result.latencyMs }) })
    } catch (err) {
      const apiError = toApiError(err)
      setTest({
        ok: false,
        text: [errorText(t, apiError.code, apiError.message), apiError.detail].filter(Boolean).join(' — '),
      })
    } finally {
      setTesting(false)
    }
  }

  async function save(event: React.FormEvent) {
    event.preventDefault()
    setSaving(true)
    setError(undefined)
    try {
      const saved = await api.saveProvider(payload(form))
      upsert(saved)
      toast.success(t('common.saved'))
      onSaved(saved)
    } catch (err) {
      const apiError = toApiError(err)
      setError({
        field: apiError.field,
        message: [errorText(t, apiError.code, apiError.message), apiError.detail].filter(Boolean).join(' — '),
      })
    } finally {
      setSaving(false)
    }
  }

  const suggestions = useMemo(() => {
    const ids = new Set(models.map((m) => m.id))
    return [...models.map((m) => m.id), ...(activePreset?.suggestedModels ?? []).filter((id) => !ids.has(id))]
  }, [models, activePreset])
  const err = (field: string) => (error?.field === field ? error.message : undefined)

  return (
    <form onSubmit={save} className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={t('settings.models.name')} error={err('name')}>
          <Input value={form.name} maxLength={60} onChange={(e) => set('name', e.target.value)} />
        </Field>
        <Field label={t('settings.models.protocol')}>
          <Select
            value={form.kind}
            disabled={!custom}
            onValueChange={(v) => set('kind', v as ProviderKind)}
            options={(['openai', 'anthropic', 'gemini'] as const).map((kind) => ({
              value: kind,
              label: t(`settings.models.kinds.${kind}`),
            }))}
          />
        </Field>
      </div>
      <Field label={t('settings.models.baseURL')} error={err('baseURL')}>
        <Input
          value={form.baseURL}
          placeholder="https://api.example.com/v1"
          spellCheck={false}
          onChange={(e) => set('baseURL', e.target.value)}
        />
      </Field>
      <Field
        label={t('settings.models.apiKey')}
        error={err('apiKey')}
        hint={
          provider?.hasKey
            ? t('settings.models.apiKeySaved', { hint: provider.keyHint ?? '' })
            : !keyRequired
              ? t('settings.models.apiKeyOptional')
              : undefined
        }
        action={
          activePreset?.keyURL ? (
            <Button
              type="button"
              variant="link"
              size="xs"
              className="h-auto text-xs"
              onClick={() => openExternal(activePreset.keyURL!)}
            >
              <KeyRound />
              {t('settings.models.getKey')}
            </Button>
          ) : undefined
        }
      >
        <Input
          type="password"
          autoComplete="off"
          spellCheck={false}
          value={form.apiKey}
          placeholder={provider?.hasKey ? '••••••••' : t('settings.models.apiKeyPlaceholder')}
          onChange={(e) => set('apiKey', e.target.value)}
        />
      </Field>
      <Field
        label={t('settings.models.model')}
        error={err('model')}
        action={
          <Button
            type="button"
            variant="link"
            size="xs"
            className="h-auto text-xs"
            onClick={fetchModels}
            disabled={loadingModels || !form.baseURL}
          >
            {loadingModels ? <Spinner /> : <ListRestart />}
            {t('settings.models.fetchModels')}
          </Button>
        }
      >
        <Input
          value={form.model}
          list="tactly-models"
          spellCheck={false}
          placeholder={t('settings.models.modelPlaceholder')}
          onChange={(e) => set('model', e.target.value)}
        />
      </Field>
      <datalist id="tactly-models">
        {suggestions.map((id) => (
          <option key={id} value={id} />
        ))}
      </datalist>
      {suggestions.length > 0 && (
        <div className="-mt-2 flex flex-wrap gap-1.5">
          {suggestions.slice(0, 12).map((id) => (
            <button
              key={id}
              type="button"
              onClick={() => set('model', id)}
              className={cn(
                'rounded-full border px-2 py-0.5 text-xs transition-colors hover:border-primary/50',
                form.model === id && 'border-primary bg-accent text-accent-foreground',
              )}
            >
              {id}
            </button>
          ))}
        </div>
      )}

      <button
        type="button"
        onClick={() => setAdvanced((v) => !v)}
        className="flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground"
      >
        <ChevronDown className={cn('size-3.5 transition-transform', advanced && 'rotate-180')} />
        {t('settings.models.advanced')}
      </button>
      {advanced && (
        <div className="grid gap-4 rounded-xl bg-muted/50 p-3 sm:grid-cols-2">
          <Field
            label={t('settings.models.temperature')}
            hint={t('settings.models.temperatureHint')}
            error={err('temperature')}
          >
            <Input
              inputMode="decimal"
              value={form.temperature}
              placeholder="0.8"
              onChange={(e) => set('temperature', e.target.value)}
            />
          </Field>
          <Field
            label={t('settings.models.maxTokens')}
            hint={t('settings.models.maxTokensHint')}
            error={err('maxTokens')}
          >
            <Input
              inputMode="numeric"
              value={form.maxTokens}
              placeholder="1024"
              onChange={(e) => set('maxTokens', e.target.value.replace(/\D/g, ''))}
            />
          </Field>
          <Field
            label={t('settings.models.headers')}
            hint={t('settings.models.headersHint')}
            className="sm:col-span-2"
          >
            <Textarea
              rows={2}
              className="min-h-14 font-mono text-xs"
              value={form.headers}
              placeholder="HTTP-Referer: https://example.com"
              onChange={(e) => set('headers', e.target.value)}
            />
          </Field>
        </div>
      )}

      {error && !error.field && (
        <p className="rounded-lg bg-destructive/10 px-3 py-2 text-[13px] break-words text-destructive">
          {error.message}
        </p>
      )}
      {test && (
        <p
          className={cn(
            'flex items-start gap-2 rounded-lg px-3 py-2 text-[13px] break-words',
            test.ok ? 'bg-success/10 text-success' : 'bg-destructive/10 text-destructive',
          )}
        >
          {test.ok ? (
            <CheckCircle2 className="mt-0.5 size-4 shrink-0" />
          ) : (
            <XCircle className="mt-0.5 size-4 shrink-0" />
          )}
          {test.text}
        </p>
      )}

      <div className="flex flex-wrap items-center gap-2 pt-1">
        <Button
          type="button"
          variant="outline"
          onClick={runTest}
          disabled={testing || !form.baseURL || !form.model}
        >
          {testing ? <Spinner /> : <PlugZap />}
          {testing ? t('settings.models.testing') : t('settings.models.test')}
        </Button>
        {activePreset?.docsURL && (
          <Button
            type="button"
            variant="subtle"
            size="sm"
            onClick={() => openExternal(activePreset.docsURL!)}
          >
            <ExternalLink />
            {t('settings.models.docs')}
          </Button>
        )}
        <div className="ml-auto flex gap-2">
          {onCancel && (
            <Button type="button" variant="ghost" onClick={onCancel}>
              {t('common.cancel')}
            </Button>
          )}
          <Button type="submit" disabled={saving || !form.name || !form.baseURL}>
            {saving ? t('common.saving') : (submitLabel ?? t('common.save'))}
          </Button>
        </div>
      </div>
    </form>
  )
}

interface DialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  provider?: Provider
}

/** Dialog that first shows the preset gallery (for new providers) then the form. */
export function ProviderDialog({ open, onOpenChange, provider }: DialogProps) {
  const t = useT()
  const presets = useApp((s) => s.boot?.presets ?? [])
  const [preset, setPreset] = useState<Preset>()

  useEffect(() => {
    if (!open) setPreset(undefined)
  }, [open])

  const showForm = Boolean(provider || preset)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        size="lg"
        title={
          provider
            ? t('settings.models.editTitle')
            : preset
              ? t('settings.models.addTitle', {
                  name: preset.id === 'custom' ? t('settings.models.customName') : preset.name,
                })
              : t('settings.models.choosePreset')
        }
        description={!showForm ? t('settings.models.desc') : undefined}
      >
        {showForm ? (
          <>
            {preset && !provider && (
              <button
                type="button"
                onClick={() => setPreset(undefined)}
                className="mb-3 text-xs text-muted-foreground hover:text-foreground"
              >
                ← {t('settings.models.choosePreset')}
              </button>
            )}
            <ProviderForm
              provider={provider}
              preset={preset}
              onSaved={() => onOpenChange(false)}
              onCancel={() => onOpenChange(false)}
            />
          </>
        ) : (
          <PresetGallery presets={presets} onPick={setPreset} />
        )}
      </DialogContent>
    </Dialog>
  )
}

export function ProviderBadges({ provider, active }: { provider: Provider; active: boolean }) {
  const t = useT()
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {active && <Badge tone="primary">{t('settings.models.active')}</Badge>}
      <Badge tone="outline">{t(`settings.models.kinds.${provider.kind}`)}</Badge>
      {provider.hasKey && <Badge tone="success">{provider.keyHint}</Badge>}
    </div>
  )
}
