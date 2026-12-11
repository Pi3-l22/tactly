import {
  Download,
  ExternalLink,
  FolderOpen,
  LogOut,
  MoreHorizontal,
  Pencil,
  Plus,
  RefreshCw,
  Shield,
  Star,
  Trash2,
  Upload,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Segmented, Switch } from '@/components/ui/controls'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Field, Input, Label, Textarea } from '@/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Select,
} from '@/components/ui/menu'
import { Badge, Card, EmptyState, Logo, Spinner } from '@/components/ui/misc'
import { GenderSelect, MBTISelect } from '@/features/contacts/ContactEditor'
import { PageHeader } from '@/features/styles/StylesPage'
import { api, downloadBackup, toApiError } from '@/lib/api'
import { errorText, styleName, useLocale, useT } from '@/lib/i18n'
import { fileToBase64, isDesktop, openExternal } from '@/lib/platform'
import type { BackupPreview, LearningSample, Mode, Profile, Provider, StoreStats } from '@/lib/types'
import { cn, formatBytes, GITHUB_URL } from '@/lib/utils'
import { useApp, useBoot } from '@/stores/app'
import { ProviderBadges, ProviderDialog, ProviderMark } from './ProviderEditor'

function Row({
  label,
  description,
  children,
  htmlFor,
}: {
  label: string
  description?: string
  children: React.ReactNode
  htmlFor?: string
}) {
  return (
    <div className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
      <div className="min-w-0">
        <Label htmlFor={htmlFor} className="text-[14px]">
          {label}
        </Label>
        {description && (
          <p className="mt-0.5 text-[12.5px] leading-relaxed text-muted-foreground">{description}</p>
        )}
      </div>
      <div className="shrink-0 sm:max-w-[60%]">{children}</div>
    </div>
  )
}

function Group({ children, className }: { children: React.ReactNode; className?: string }) {
  return <Card className={cn('divide-y px-5', className)}>{children}</Card>
}

function useSave() {
  const t = useT()
  const updateSettings = useApp((s) => s.updateSettings)
  return (patch: Parameters<typeof updateSettings>[0]) =>
    updateSettings(patch).catch((error) => toast.error(errorText(t, toApiError(error).code)))
}

// Models ------------------------------------------------------------------------

export function ModelsSection() {
  const t = useT()
  const boot = useBoot()
  const save = useSave()
  const removeProvider = useApp((s) => s.removeProvider)
  const [dialog, setDialog] = useState<{ open: boolean; provider?: Provider }>({ open: false })
  const [deleting, setDeleting] = useState<Provider>()
  const { providers, settings } = boot
  const source = boot.info.secretSource as 'keychain' | 'file' | 'env' | undefined

  return (
    <div className="space-y-6">
      <PageHeader
        title={t('settings.models.title')}
        description={t('settings.models.desc')}
        actions={
          <Button size="sm" onClick={() => setDialog({ open: true })}>
            <Plus />
            {t('settings.models.add')}
          </Button>
        }
      />
      {providers.length === 0 ? (
        <Card className="border-dashed">
          <EmptyState
            icon={<Plus />}
            title={t('settings.models.empty')}
            description={t('settings.models.emptyDesc')}
            action={<Button onClick={() => setDialog({ open: true })}>{t('settings.models.add')}</Button>}
          />
        </Card>
      ) : (
        <div className="grid gap-3">
          {providers.map((provider) => {
            const active = provider.id === settings.activeProviderID
            return (
              <Card
                key={provider.id}
                className={cn(
                  'flex items-center gap-3 p-4',
                  active && 'border-primary/50 ring-1 ring-primary/15',
                )}
              >
                <ProviderMark name={provider.name} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{provider.name}</span>
                    <ProviderBadges provider={provider} active={active} />
                  </div>
                  <p className="mt-0.5 truncate font-mono text-xs text-muted-foreground">
                    {provider.model || '—'} · {provider.baseURL}
                  </p>
                </div>
                {!active && (
                  <Button
                    variant="outline"
                    size="sm"
                    className="hidden sm:inline-flex"
                    onClick={() => void save({ activeProviderID: provider.id })}
                  >
                    {t('settings.models.setActive')}
                  </Button>
                )}
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="subtle" size="icon-sm" aria-label={t('common.more')}>
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent>
                    {!active && (
                      <DropdownMenuItem onSelect={() => void save({ activeProviderID: provider.id })}>
                        <Star />
                        {t('settings.models.setActive')}
                      </DropdownMenuItem>
                    )}
                    <DropdownMenuItem onSelect={() => setDialog({ open: true, provider })}>
                      <Pencil />
                      {t('common.edit')}
                    </DropdownMenuItem>
                    <DropdownMenuItem destructive onSelect={() => setDeleting(provider)}>
                      <Trash2 />
                      {t('common.delete')}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </Card>
            )
          })}
        </div>
      )}

      {providers.length > 0 && (
        <section className="space-y-2">
          <h2 className="text-sm font-semibold">{t('settings.models.vision')}</h2>
          <p className="text-[12.5px] text-muted-foreground">{t('settings.models.visionDesc')}</p>
          <Group>
            <Row label={t('settings.models.visionProvider')}>
              <Select
                className="w-56"
                value={settings.visionProviderID}
                onValueChange={(visionProviderID) => void save({ visionProviderID })}
                options={[
                  { value: '', label: t('settings.models.sameAsActive') },
                  ...providers.map((p) => ({ value: p.id, label: p.name })),
                ]}
              />
            </Row>
            <Row label={t('settings.models.visionModel')}>
              <VisionModelInput
                value={settings.visionModel}
                onCommit={(visionModel) => void save({ visionModel })}
              />
            </Row>
          </Group>
        </section>
      )}

      {source && (
        <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Shield className="size-3.5" />
          {t('settings.models.keyStorage', { source: t(`settings.models.sources.${source}`) })}
        </p>
      )}

      <ProviderDialog
        open={dialog.open}
        provider={dialog.provider}
        onOpenChange={(open) => setDialog((d) => ({ ...d, open }))}
      />
      <ConfirmDialog
        open={Boolean(deleting)}
        onOpenChange={(open) => !open && setDeleting(undefined)}
        title={t('settings.models.deleteTitle', { name: deleting?.name ?? '' })}
        description={t('settings.models.deleteDesc')}
        confirmLabel={t('common.delete')}
        destructive
        onConfirm={async () => {
          if (deleting) await removeProvider(deleting.id)
        }}
      />
    </div>
  )
}

function VisionModelInput({ value, onCommit }: { value: string; onCommit: (value: string) => void }) {
  const t = useT()
  const [draft, setDraft] = useState(value)
  useEffect(() => setDraft(value), [value])
  return (
    <Input
      className="w-56 font-mono text-xs"
      value={draft}
      placeholder={t('settings.models.sameAsActive')}
      onChange={(e) => setDraft(e.target.value)}
      onBlur={() => draft !== value && onCommit(draft.trim())}
      onKeyDown={(e) => e.key === 'Enter' && (e.target as HTMLInputElement).blur()}
    />
  )
}

// General -----------------------------------------------------------------------

export function GeneralSection() {
  const t = useT()
  const { settings } = useBoot()
  const save = useSave()
  const [budget, setBudget] = useState(settings.contextBudget)
  useEffect(() => setBudget(settings.contextBudget), [settings.contextBudget])

  return (
    <div className="space-y-6">
      <PageHeader title={t('settings.sections.general')} />
      <Group>
        <Row label={t('settings.general.language')}>
          <Segmented
            size="sm"
            value={settings.language}
            onValueChange={(language) => void save({ language })}
            options={(['system', 'zh-CN', 'en'] as const).map((value) => ({
              value,
              label: t(`settings.general.languages.${value}`),
            }))}
          />
        </Row>
        <Row label={t('settings.general.theme')}>
          <Segmented
            size="sm"
            value={settings.theme}
            onValueChange={(theme) => void save({ theme })}
            options={(['system', 'light', 'dark'] as const).map((value) => ({
              value,
              label: t(`settings.general.themes.${value}`),
            }))}
          />
        </Row>
        <Row
          label={t('settings.general.outputLanguage')}
          description={t('settings.general.outputLanguageDesc')}
        >
          <Segmented
            size="sm"
            value={settings.outputLanguage}
            onValueChange={(outputLanguage) => void save({ outputLanguage })}
            options={(['auto', 'zh', 'en'] as const).map((value) => ({
              value,
              label: t(`settings.general.outputLanguages.${value}`),
            }))}
          />
        </Row>
        <Row label={t('settings.general.sendShortcut')}>
          <Segmented
            size="sm"
            value={settings.sendShortcut}
            onValueChange={(sendShortcut) => void save({ sendShortcut })}
            options={(['enter', 'mod-enter'] as const).map((value) => ({
              value,
              label: t(`settings.general.sendShortcuts.${value}`),
            }))}
          />
        </Row>
      </Group>
      <Group>
        <Row
          label={t('settings.general.autoCopy')}
          description={t('settings.general.autoCopyDesc')}
          htmlFor="auto-copy"
        >
          <Switch
            id="auto-copy"
            checked={settings.autoCopy}
            onCheckedChange={(autoCopy) => void save({ autoCopy })}
          />
        </Row>
        <Row
          label={t('settings.general.allowEmoji')}
          description={t('settings.general.allowEmojiDesc')}
          htmlFor="allow-emoji"
        >
          <Switch
            id="allow-emoji"
            checked={settings.allowEmoji}
            onCheckedChange={(allowEmoji) => void save({ allowEmoji })}
          />
        </Row>
        <Row
          label={t('settings.general.strictGuard')}
          description={t('settings.general.strictGuardDesc')}
          htmlFor="strict-guard"
        >
          <Switch
            id="strict-guard"
            checked={settings.strictGuard}
            onCheckedChange={(strictGuard) => void save({ strictGuard })}
          />
        </Row>
        <Row
          label={t('settings.general.contextBudget')}
          description={t('settings.general.contextBudgetDesc')}
        >
          <div className="flex w-56 items-center gap-3">
            <input
              type="range"
              min={0}
              max={12000}
              step={500}
              value={budget}
              aria-label={t('settings.general.contextBudget')}
              onChange={(e) => setBudget(Number(e.target.value))}
              onPointerUp={() => void save({ contextBudget: budget || 1 })}
              onKeyUp={() => void save({ contextBudget: budget || 1 })}
              className="flex-1 accent-[var(--color-primary)]"
            />
            <span className="w-16 text-right text-xs tabular-nums text-muted-foreground">
              {t('settings.general.contextUnit', { n: budget })}
            </span>
          </div>
        </Row>
      </Group>
    </div>
  )
}

// Generation ----------------------------------------------------------------------

export function GenerationSection() {
  const t = useT()
  const locale = useLocale()
  const { settings, styles } = useBoot()
  const save = useSave()
  const defaults = settings.defaults
  const modes: Mode[] = ['reply', 'polish', 'opener', 'analyze']
  return (
    <div className="space-y-6">
      <PageHeader title={t('settings.generation.title')} description={t('settings.generation.desc')} />
      <Group>
        <Row label={t('settings.generation.defaultMode')}>
          <Select
            className="w-56"
            value={defaults.mode}
            onValueChange={(mode) => void save({ defaults: { ...defaults, mode: mode as Mode } })}
            options={modes.map((mode) => ({ value: mode, label: t(`modes.${mode}.label`) }))}
          />
        </Row>
        <Row label={t('settings.generation.defaultStyle')}>
          <Select
            className="w-56"
            value={defaults.styleID}
            onValueChange={(styleID) => void save({ defaults: { ...defaults, styleID } })}
            options={styles.map((s) => ({ value: s.id, label: `${s.icon} ${styleName(s, locale)}` }))}
          />
        </Row>
        <Row label={t('settings.generation.defaultLength')}>
          <Segmented
            size="sm"
            value={defaults.length === 'custom' ? 'medium' : defaults.length}
            onValueChange={(length) => void save({ defaults: { ...defaults, length } })}
            options={(['short', 'medium', 'long'] as const).map((value) => ({
              value,
              label: t(`chat.lengths.${value}`),
            }))}
          />
        </Row>
        <Row
          label={t('settings.generation.candidates')}
          description={t('settings.generation.candidatesDesc')}
        >
          <Segmented
            size="sm"
            value={String(defaults.candidates) as '1' | '2' | '3'}
            onValueChange={(value) => void save({ defaults: { ...defaults, candidates: Number(value) } })}
            options={(['1', '2', '3'] as const).map((value) => ({ value, label: value }))}
          />
        </Row>
      </Group>
    </div>
  )
}

// Profile -------------------------------------------------------------------------

export function ProfileForm({ onSaved, submitLabel }: { onSaved?: () => void; submitLabel?: string }) {
  const t = useT()
  const boot = useBoot()
  const saveProfile = useApp((s) => s.saveProfile)
  const [form, setForm] = useState<Profile>(boot.profile)
  const [busy, setBusy] = useState(false)
  const set = <K extends keyof Profile>(key: K, value: Profile[K]) => setForm((f) => ({ ...f, [key]: value }))

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setBusy(true)
    try {
      await saveProfile(form)
      toast.success(t('settings.profile.saved'))
      onSaved?.()
    } catch (error) {
      const apiError = toApiError(error)
      toast.error(errorText(t, apiError.code, apiError.message))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={t('settings.profile.nickname')}>
          <Input
            value={form.nickname}
            maxLength={40}
            placeholder={t('settings.profile.nicknamePlaceholder')}
            onChange={(e) => set('nickname', e.target.value)}
          />
        </Field>
        <Field label={t('contacts.fields.gender')}>
          <GenderSelect value={form.gender} onChange={(v) => set('gender', v)} />
        </Field>
        <Field label={t('contacts.fields.birthYear')}>
          <Input
            inputMode="numeric"
            value={form.birthYear || ''}
            placeholder="1998"
            onChange={(e) => set('birthYear', Number(e.target.value.replace(/\D/g, '').slice(0, 4)) || 0)}
          />
        </Field>
        <Field label={t('contacts.fields.mbti')}>
          <MBTISelect value={form.mbti} onChange={(v) => set('mbti', v)} />
        </Field>
        <Field label={t('contacts.fields.occupation')} className="sm:col-span-2">
          <Input
            value={form.occupation}
            maxLength={500}
            placeholder={t('contacts.placeholders.occupation')}
            onChange={(e) => set('occupation', e.target.value)}
          />
        </Field>
      </div>
      <Field label={t('settings.profile.personality')}>
        <Textarea
          rows={2}
          className="min-h-16"
          maxLength={500}
          value={form.personality}
          placeholder={t('settings.profile.personalityPlaceholder')}
          onChange={(e) => set('personality', e.target.value)}
        />
      </Field>
      <Field label={t('settings.profile.interests')}>
        <Input
          value={form.interests}
          maxLength={500}
          placeholder={t('settings.profile.interestsPlaceholder')}
          onChange={(e) => set('interests', e.target.value)}
        />
      </Field>
      <Field label={t('settings.profile.bio')}>
        <Textarea
          rows={2}
          className="min-h-16"
          maxLength={500}
          value={form.bio}
          placeholder={t('settings.profile.bioPlaceholder')}
          onChange={(e) => set('bio', e.target.value)}
        />
      </Field>
      <Field label={t('settings.profile.experiences')}>
        <Textarea
          rows={2}
          className="min-h-16"
          maxLength={500}
          value={form.experiences}
          placeholder={t('settings.profile.experiencesPlaceholder')}
          onChange={(e) => set('experiences', e.target.value)}
        />
      </Field>
      <div className="flex justify-end">
        <Button type="submit" disabled={busy}>
          {busy ? t('common.saving') : (submitLabel ?? t('common.save'))}
        </Button>
      </div>
    </form>
  )
}

export function ProfileSection() {
  const t = useT()
  return (
    <div className="space-y-6">
      <PageHeader title={t('settings.profile.title')} description={t('settings.profile.desc')} />
      <Card className="p-5">
        <ProfileForm />
      </Card>
    </div>
  )
}

// Learning ------------------------------------------------------------------------

export function LearningSection() {
  const t = useT()
  const boot = useBoot()
  const save = useSave()
  const setLearning = useApp((s) => s.setLearning)
  const [samples, setSamples] = useState<LearningSample[]>([])
  const [confirmClear, setConfirmClear] = useState(false)
  const learning = boot.learning
  const profile = learning.globalProfile

  // biome-ignore lint/correctness/useExhaustiveDependencies: refetch when the sample count changes
  useEffect(() => {
    void api
      .samples(50)
      .then(setSamples)
      .catch(() => {})
  }, [learning.sampleCount])

  useEffect(() => {
    if (!learning.distilling) return
    const timer = setInterval(() => void api.learning().then(setLearning), 2000)
    return () => clearInterval(timer)
  }, [learning.distilling, setLearning])

  return (
    <div className="space-y-6">
      <PageHeader title={t('settings.learning.title')} description={t('settings.learning.desc')} />
      <Group>
        <Row
          label={t('settings.learning.enable')}
          description={t('settings.learning.howTo')}
          htmlFor="learning"
        >
          <Switch
            id="learning"
            checked={boot.settings.learningEnabled}
            onCheckedChange={(learningEnabled) => void save({ learningEnabled })}
          />
        </Row>
      </Group>

      <Card className="space-y-4 p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <h2 className="font-semibold">{t('settings.learning.profileTitle')}</h2>
            <Badge>{t('settings.learning.sampleCount', { n: learning.sampleCount })}</Badge>
            {learning.distilling && (
              <Badge tone="primary">
                <Spinner className="size-3" />
                {t('settings.learning.distilling')}
              </Badge>
            )}
          </div>
          <div className="flex gap-2">
            <Button
              size="xs"
              variant="outline"
              disabled={learning.sampleCount < 5 || learning.distilling}
              onClick={() => void api.rebuildLearning().then(setLearning)}
            >
              <RefreshCw />
              {t('settings.learning.rebuild')}
            </Button>
            <Button
              size="xs"
              variant="ghost"
              className="text-destructive"
              disabled={learning.sampleCount === 0}
              onClick={() => setConfirmClear(true)}
            >
              <Trash2 />
              {t('settings.learning.clear')}
            </Button>
          </div>
        </div>
        {learning.lastError && (
          <p className="text-xs text-destructive">
            {t('settings.learning.lastError', { error: learning.lastError })}
          </p>
        )}
        {profile ? (
          <div className="space-y-3 text-[13.5px]">
            <p className="leading-relaxed">{profile.summary}</p>
            <div className="grid gap-3 sm:grid-cols-3">
              {[
                { label: t('settings.learning.preferredWords'), items: profile.preferredWords },
                { label: t('settings.learning.avoidWords'), items: profile.avoidWords },
                { label: t('settings.learning.habits'), items: profile.sentenceHabits },
              ].map((group) => (
                <div key={group.label}>
                  <div className="mb-1.5 text-xs text-muted-foreground">{group.label}</div>
                  <div className="flex flex-wrap gap-1">
                    {group.items?.length ? (
                      group.items.map((item) => <Badge key={item}>{item}</Badge>)
                    ) : (
                      <span className="text-xs text-muted-foreground">—</span>
                    )}
                  </div>
                </div>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              {t('settings.learning.length', { min: profile.preferredMin, max: profile.preferredMax })}
            </p>
          </div>
        ) : (
          <p className="text-[13px] text-muted-foreground">{t('settings.learning.profileEmpty')}</p>
        )}
      </Card>

      <section className="space-y-2">
        <h2 className="text-sm font-semibold">{t('settings.learning.samples')}</h2>
        {samples.length === 0 ? (
          <p className="rounded-xl border border-dashed px-4 py-6 text-center text-sm text-muted-foreground">
            {t('settings.learning.noSamples')}
          </p>
        ) : (
          <div className="grid gap-2">
            {samples.map((sample) => (
              <Card key={sample.id} className="group flex items-start gap-3 p-3.5 text-[13px]">
                <div className="grid min-w-0 flex-1 gap-1.5 sm:grid-cols-2">
                  <div>
                    <div className="text-[11px] text-muted-foreground">{t('settings.learning.draft')}</div>
                    <p className="text-muted-foreground line-through decoration-muted-foreground/40">
                      {sample.draftText}
                    </p>
                  </div>
                  <div>
                    <div className="text-[11px] text-primary">{t('settings.learning.final')}</div>
                    <p>{sample.finalText}</p>
                  </div>
                </div>
                <Button
                  variant="subtle"
                  size="icon-xs"
                  aria-label={t('common.delete')}
                  onClick={async () => {
                    setLearning(await api.deleteSample(sample.id))
                    setSamples((list) => list.filter((s) => s.id !== sample.id))
                  }}
                >
                  <Trash2 />
                </Button>
              </Card>
            ))}
          </div>
        )}
      </section>
      <ConfirmDialog
        open={confirmClear}
        onOpenChange={setConfirmClear}
        title={t('settings.learning.clearTitle')}
        description={t('settings.learning.clearDesc')}
        confirmLabel={t('settings.learning.clear')}
        destructive
        onConfirm={async () => {
          setLearning(await api.clearLearning())
          setSamples([])
        }}
      />
    </div>
  )
}

// Data ----------------------------------------------------------------------------

export function DataSection() {
  const t = useT()
  const boot = useBoot()
  const reload = useApp((s) => s.reload)
  const [stats, setStats] = useState<StoreStats>()
  const [password, setPassword] = useState('')
  const [includeKeys, setIncludeKeys] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [file, setFile] = useState<{ name: string; data: string }>()
  const [importPassword, setImportPassword] = useState('')
  const [preview, setPreview] = useState<BackupPreview>()
  const [mode, setMode] = useState<'merge' | 'replace'>('merge')
  const [importing, setImporting] = useState(false)
  const [confirmReset, setConfirmReset] = useState(false)
  const [resetText, setResetText] = useState('')
  const fileInput = useRef<HTMLInputElement>(null)

  useEffect(() => {
    void api.stats().then(setStats)
  }, [])

  async function exportBackup() {
    setExporting(true)
    try {
      if (isDesktop()) {
        const result = await api.saveBackup(password, includeKeys && password.length > 0)
        if (result.saved) toast.success(t('settings.data.exported', { path: result.path }))
      } else {
        await downloadBackup(password, includeKeys && password.length > 0)
        toast.success(t('settings.data.downloaded'))
      }
    } catch (error) {
      const apiError = toApiError(error)
      toast.error(errorText(t, apiError.code, apiError.message))
    } finally {
      setExporting(false)
    }
  }

  async function checkBackup() {
    if (!file) return
    setPreview(undefined)
    try {
      setPreview(await api.previewBackup(file.data, importPassword))
    } catch (error) {
      toast.error(errorText(t, toApiError(error).code))
    }
  }

  async function importBackup() {
    if (!file) return
    setImporting(true)
    try {
      await api.importBackup(file.data, importPassword, mode)
      await reload()
      setStats(await api.stats())
      setFile(undefined)
      setPreview(undefined)
      toast.success(t('settings.data.imported'))
    } catch (error) {
      toast.error(errorText(t, toApiError(error).code))
    } finally {
      setImporting(false)
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title={t('settings.data.title')} description={t('settings.data.desc')} />
      <Card className="flex flex-wrap items-center gap-3 p-5">
        <div className="min-w-0 flex-1">
          <p className="text-[13.5px]">
            {stats
              ? t('settings.data.stats', {
                  contacts: stats.contacts,
                  messages: stats.messages,
                  styles: stats.styles,
                  size: formatBytes(stats.bytes),
                })
              : t('common.loading')}
          </p>
          {boot.info.dataDir && (
            <p className="mt-1 truncate font-mono text-xs text-muted-foreground">{boot.info.dataDir}</p>
          )}
        </div>
        {boot.info.canOpenPaths && (
          <Button size="sm" variant="outline" onClick={() => void api.openDataDir()}>
            <FolderOpen />
            {t('settings.data.openFolder')}
          </Button>
        )}
      </Card>

      <Card className="space-y-4 p-5">
        <div>
          <h2 className="font-semibold">{t('settings.data.export')}</h2>
          <p className="mt-0.5 text-[12.5px] text-muted-foreground">{t('settings.data.exportDesc')}</p>
        </div>
        <Field label={t('settings.data.password')} hint={t('settings.data.passwordHint')}>
          <Input
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </Field>
        <div className="flex items-center gap-2">
          <Switch
            id="include-keys"
            checked={includeKeys && password.length > 0}
            disabled={password.length === 0}
            onCheckedChange={setIncludeKeys}
          />
          <Label htmlFor="include-keys" className="font-normal">
            {t('settings.data.includeKeys')}
          </Label>
        </div>
        <Button onClick={exportBackup} disabled={exporting || (password.length > 0 && password.length < 8)}>
          {exporting ? <Spinner /> : <Download />}
          {t('settings.data.export')}
        </Button>
      </Card>

      <Card className="space-y-4 p-5">
        <div>
          <h2 className="font-semibold">{t('settings.data.import')}</h2>
          <p className="mt-0.5 text-[12.5px] text-muted-foreground">{t('settings.data.importDesc')}</p>
        </div>
        <input
          ref={fileInput}
          type="file"
          accept=".tactly,application/json"
          hidden
          onChange={async (e) => {
            const chosen = e.target.files?.[0]
            e.target.value = ''
            if (!chosen) return
            setPreview(undefined)
            setFile({ name: chosen.name, data: await fileToBase64(chosen) })
          }}
        />
        <Button variant="outline" onClick={() => fileInput.current?.click()}>
          <Upload />
          {file ? file.name : t('settings.data.chooseFile')}
        </Button>
        {file && (
          <>
            <Field label={t('settings.data.importPassword')}>
              <Input
                type="password"
                value={importPassword}
                onChange={(e) => setImportPassword(e.target.value)}
              />
            </Field>
            {preview && (
              <div className="space-y-3 rounded-xl bg-muted/60 p-3 text-[13px]">
                <p>
                  {t('settings.data.preview', {
                    contacts: preview.summary.contacts,
                    messages: preview.summary.messages,
                    styles: preview.summary.styles,
                    providers: preview.summary.providers,
                  })}
                </p>
                {preview.summary.includesKeys && (
                  <Badge tone="warning">{t('settings.data.includesKeys')}</Badge>
                )}
                <Segmented
                  value={mode}
                  onValueChange={setMode}
                  className="w-full"
                  options={[
                    { value: 'merge', label: t('settings.data.merge') },
                    { value: 'replace', label: t('settings.data.replace') },
                  ]}
                />
                <p className="text-xs text-muted-foreground">
                  {mode === 'merge' ? t('settings.data.mergeDesc') : t('settings.data.replaceDesc')}
                </p>
              </div>
            )}
            <div className="flex gap-2">
              <Button variant="outline" onClick={checkBackup}>
                {t('settings.data.check')}
              </Button>
              <Button
                onClick={importBackup}
                disabled={!preview || importing}
                variant={mode === 'replace' ? 'destructive' : 'primary'}
              >
                {importing && <Spinner />}
                {t('common.import')}
              </Button>
            </div>
          </>
        )}
      </Card>

      <Card className="flex flex-wrap items-center gap-3 border-destructive/30 p-5">
        <div className="min-w-0 flex-1">
          <h2 className="font-semibold text-destructive">{t('settings.data.reset')}</h2>
          <p className="mt-0.5 text-[12.5px] text-muted-foreground">{t('settings.data.resetDesc')}</p>
        </div>
        <Button variant="destructive" onClick={() => setConfirmReset(true)}>
          <Trash2 />
          {t('settings.data.reset')}
        </Button>
      </Card>
      <ConfirmDialog
        open={confirmReset}
        onOpenChange={(open) => {
          setConfirmReset(open)
          setResetText('')
        }}
        title={t('settings.data.resetTitle')}
        description={t('settings.data.resetConfirmHint')}
        confirmLabel={t('settings.data.reset')}
        destructive
        confirmDisabled={resetText !== 'RESET'}
        onConfirm={async () => {
          await api.reset()
          for (const key of Object.keys(localStorage)) {
            if (key.startsWith('tactly:')) localStorage.removeItem(key)
          }
          await reload()
          setStats(await api.stats())
          toast.success(t('settings.data.resetDone'))
        }}
      >
        <Input value={resetText} placeholder="RESET" onChange={(e) => setResetText(e.target.value)} />
      </ConfirmDialog>
    </div>
  )
}

// About ---------------------------------------------------------------------------

export function AboutSection() {
  const t = useT()
  const boot = useBoot()
  const meta = useApp((s) => s.meta)
  const links = [
    { label: t('settings.about.github'), url: GITHUB_URL, icon: <GithubIcon /> },
    { label: t('settings.about.docs'), url: `${GITHUB_URL}#readme`, icon: <ExternalLink /> },
    { label: t('settings.about.issues'), url: `${GITHUB_URL}/issues`, icon: <ExternalLink /> },
  ]
  return (
    <div className="space-y-6">
      <div className="flex flex-col items-center gap-3 py-6 text-center">
        <Logo size={72} />
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t('app.name')} <span className="text-muted-foreground">· {t('app.localName')}</span>
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">{t('app.tagline')}</p>
        </div>
        <p className="max-w-lg text-[13.5px] leading-relaxed text-muted-foreground">
          {t('settings.about.desc')}
        </p>
      </div>
      <Group>
        <Row label={t('settings.about.version')}>
          <span className="font-mono text-sm">{boot.info.version}</span>
        </Row>
        <Row label={t('settings.about.runtime')}>
          <span className="text-sm text-muted-foreground">
            {boot.info.mode === 'desktop' ? t('settings.about.modeDesktop') : t('settings.about.modeServer')}{' '}
            · {boot.info.os}/{boot.info.arch}
          </span>
        </Row>
        <Row label={t('settings.about.license')}>
          <Badge tone="outline">MIT</Badge>
        </Row>
      </Group>
      <div className="grid gap-2 sm:grid-cols-3">
        {links.map((link) => (
          <Button key={link.url} variant="outline" onClick={() => openExternal(link.url)}>
            {link.icon}
            {link.label}
          </Button>
        ))}
      </div>
      <Card className="space-y-2 p-5 text-[13px] leading-relaxed">
        <h2 className="flex items-center gap-2 font-semibold">
          <Shield className="size-4 text-success" />
          {t('settings.about.privacyTitle')}
        </h2>
        <p className="text-muted-foreground">{t('settings.about.privacy')}</p>
        <p className="text-muted-foreground">{t('settings.about.credits')}</p>
      </Card>
      {meta?.authRequired && (
        <Button
          variant="outline"
          className="w-full"
          onClick={async () => {
            await api.logout()
            useApp.getState().requireLogin()
          }}
        >
          <LogOut />
          {t('settings.about.logout')}
        </Button>
      )}
    </div>
  )
}

function GithubIcon() {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden>
      <path d="M12 .5a12 12 0 0 0-3.8 23.4c.6.1.8-.3.8-.6v-2.1c-3.3.7-4-1.6-4-1.6-.6-1.4-1.4-1.8-1.4-1.8-1.1-.7.1-.7.1-.7 1.2.1 1.9 1.3 1.9 1.3 1.1 1.8 2.8 1.3 3.5 1 .1-.8.4-1.3.8-1.6-2.7-.3-5.5-1.3-5.5-5.9 0-1.3.5-2.4 1.2-3.2-.1-.3-.5-1.5.1-3.2 0 0 1-.3 3.3 1.2a11.5 11.5 0 0 1 6 0C17.3 4.6 18.3 5 18.3 5c.7 1.7.3 2.9.1 3.2.8.8 1.2 1.9 1.2 3.2 0 4.6-2.8 5.6-5.5 5.9.4.4.8 1.1.8 2.2v3.3c0 .3.2.7.8.6A12 12 0 0 0 12 .5Z" />
    </svg>
  )
}
