import { Download, MoreHorizontal, Pencil, Plus, Star, Trash2, Upload } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ConfirmDialog, Dialog, DialogContent } from '@/components/ui/dialog'
import { Field, Input, Textarea } from '@/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/menu'
import { Badge, EmptyState } from '@/components/ui/misc'
import { api, toApiError } from '@/lib/api'
import { errorText, styleName, styleSummary, useLocale, useT } from '@/lib/i18n'
import type { Style, StyleCategory, StylePack } from '@/lib/types'
import { cn } from '@/lib/utils'
import { useApp, useBoot } from '@/stores/app'

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string
  description?: string
  actions?: React.ReactNode
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3 pb-5">
      <div className="min-w-0">
        <h1 className="text-xl font-semibold tracking-tight md:text-2xl">{title}</h1>
        {description && (
          <p className="mt-1 max-w-2xl text-[13px] leading-relaxed text-muted-foreground">{description}</p>
        )}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  )
}

const EMPTY_STYLE: Partial<Style> = { name: '', summary: '', icon: '✨', prompt: '' }

function StyleEditor({
  style,
  open,
  onOpenChange,
}: {
  style?: Partial<Style>
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const t = useT()
  const refresh = useApp((s) => s.refreshStyles)
  const [form, setForm] = useState<Partial<Style>>(EMPTY_STYLE)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ field?: string; message: string }>()

  useEffect(() => {
    if (open) {
      setForm(style ? { ...style } : { ...EMPTY_STYLE })
      setError(undefined)
    }
  }, [open, style])

  async function save() {
    setBusy(true)
    try {
      await api.saveStyle(form)
      await refresh()
      toast.success(t('common.saved'))
      onOpenChange(false)
    } catch (err) {
      const apiError = toApiError(err)
      setError({ field: apiError.field, message: errorText(t, apiError.code, apiError.message) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={style?.id ? t('styles.edit') : t('styles.new')}
        description={t('styles.promptHint')}
        footer={
          <>
            <Button variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button onClick={save} disabled={busy || !form.name?.trim() || !form.prompt?.trim()}>
              {busy ? t('common.saving') : t('common.save')}
            </Button>
          </>
        }
      >
        <div className="space-y-4">
          <div className="grid grid-cols-[72px_1fr] gap-3">
            <Field label={t('styles.fields.icon')}>
              <Input
                value={form.icon}
                maxLength={4}
                className="text-center text-lg"
                onChange={(e) => setForm({ ...form, icon: e.target.value })}
              />
            </Field>
            <Field
              label={t('styles.fields.name')}
              error={error?.field === 'name' ? error.message : undefined}
            >
              <Input
                value={form.name}
                maxLength={30}
                autoFocus
                placeholder={t('styles.placeholders.name')}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </Field>
          </div>
          <Field label={t('styles.fields.summary')}>
            <Input
              value={form.summary}
              maxLength={80}
              placeholder={t('styles.placeholders.summary')}
              onChange={(e) => setForm({ ...form, summary: e.target.value })}
            />
          </Field>
          <Field
            label={t('styles.fields.prompt')}
            error={error?.field === 'prompt' ? error.message : undefined}
            hint={`${Array.from(form.prompt ?? '').length}/1000`}
          >
            <Textarea
              rows={6}
              maxLength={1000}
              value={form.prompt}
              placeholder={t('styles.placeholders.prompt')}
              onChange={(e) => setForm({ ...form, prompt: e.target.value })}
            />
          </Field>
          {error && !error.field && <p className="text-sm text-destructive">{error.message}</p>}
        </div>
      </DialogContent>
    </Dialog>
  )
}

function StyleCard({
  style,
  isDefault,
  onSetDefault,
  onEdit,
  onDelete,
}: {
  style: Style
  isDefault: boolean
  onSetDefault: () => void
  onEdit?: () => void
  onDelete?: () => void
}) {
  const t = useT()
  const locale = useLocale()
  return (
    <div
      className={cn(
        'group relative flex flex-col gap-2 rounded-2xl border bg-card p-4 transition-all hover:shadow-soft',
        isDefault && 'border-primary/50 ring-1 ring-primary/20',
      )}
    >
      <div className="flex items-start gap-3">
        <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-muted text-xl">
          {style.icon}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-medium">{styleName(style, locale)}</span>
            {isDefault && <Badge tone="primary">{t('styles.isDefault')}</Badge>}
            {style.policy === 'replace' && <Badge>{t('styles.policyReplace')}</Badge>}
            {style.policy === 'assist' && <Badge>{t('styles.policyAssist')}</Badge>}
          </div>
          <p className="mt-0.5 line-clamp-2 text-[13px] text-muted-foreground">
            {styleSummary(style, locale) || style.prompt}
          </p>
        </div>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="subtle" size="icon-xs" className="-mt-1 -mr-1" aria-label={t('common.more')}>
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent>
            <DropdownMenuItem disabled={isDefault} onSelect={onSetDefault}>
              <Star />
              {t('styles.setDefault')}
            </DropdownMenuItem>
            {onEdit && (
              <DropdownMenuItem onSelect={onEdit}>
                <Pencil />
                {t('common.edit')}
              </DropdownMenuItem>
            )}
            {onDelete && (
              <DropdownMenuItem destructive onSelect={onDelete}>
                <Trash2 />
                {t('common.delete')}
              </DropdownMenuItem>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  )
}

export function StylesPage() {
  const t = useT()
  const boot = useBoot()
  const updateSettings = useApp((s) => s.updateSettings)
  const refresh = useApp((s) => s.refreshStyles)
  const [editing, setEditing] = useState<{ open: boolean; style?: Style }>({ open: false })
  const [deleting, setDeleting] = useState<Style>()
  const fileInput = useRef<HTMLInputElement>(null)
  const categories: StyleCategory[] = ['custom', 'standard', 'featured']
  const defaultID = boot.settings.defaults.styleID

  async function exportPack() {
    const pack = await api.exportStyles([])
    const blob = new Blob([JSON.stringify(pack, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = 'tactly-styles.json'
    anchor.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
    toast.success(t('styles.exported'))
  }

  async function importPack(file: File) {
    try {
      const pack = JSON.parse(await file.text()) as StylePack
      const imported = await api.importStyles(pack)
      await refresh()
      toast.success(t('styles.imported', { n: imported.length }))
    } catch (error) {
      toast.error(errorText(t, toApiError(error).code, toApiError(error).message))
    }
  }

  const customCount = boot.styles.filter((s) => s.category === 'custom').length

  return (
    <div className="h-full overflow-y-auto scrollbar-thin">
      <div className="mx-auto max-w-5xl px-4 py-6 md:px-8 md:py-8">
        <PageHeader
          title={t('styles.title')}
          description={t('styles.desc')}
          actions={
            <>
              <Button variant="outline" size="sm" onClick={() => fileInput.current?.click()}>
                <Upload />
                {t('styles.importPack')}
              </Button>
              <Button variant="outline" size="sm" onClick={exportPack} disabled={customCount === 0}>
                <Download />
                {t('styles.exportPack')}
              </Button>
              <Button size="sm" onClick={() => setEditing({ open: true })}>
                <Plus />
                {t('styles.new')}
              </Button>
            </>
          }
        />
        <input
          ref={fileInput}
          type="file"
          accept="application/json,.json"
          hidden
          onChange={(e) => {
            const file = e.target.files?.[0]
            if (file) void importPack(file)
            e.target.value = ''
          }}
        />
        {categories.map((category) => {
          const items = boot.styles.filter((s) => s.category === category)
          return (
            <section key={category} className="mb-8">
              <h2 className="mb-3 text-sm font-semibold text-muted-foreground">
                {t(`styles.categories.${category}`)}
              </h2>
              {category === 'custom' && items.length === 0 ? (
                <div className="rounded-2xl border border-dashed">
                  <EmptyState
                    icon={<Plus />}
                    title={t('styles.noCustom')}
                    description={t('styles.noCustomDesc')}
                    action={
                      <Button size="sm" variant="outline" onClick={() => setEditing({ open: true })}>
                        {t('styles.new')}
                      </Button>
                    }
                  />
                </div>
              ) : (
                <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                  {items.map((style) => (
                    <StyleCard
                      key={style.id}
                      style={style}
                      isDefault={style.id === defaultID}
                      onSetDefault={() =>
                        void updateSettings({ defaults: { ...boot.settings.defaults, styleID: style.id } })
                      }
                      onEdit={style.builtin ? undefined : () => setEditing({ open: true, style })}
                      onDelete={style.builtin ? undefined : () => setDeleting(style)}
                    />
                  ))}
                </div>
              )}
            </section>
          )
        })}
      </div>
      <StyleEditor
        style={editing.style}
        open={editing.open}
        onOpenChange={(open) => setEditing((e) => ({ ...e, open }))}
      />
      <ConfirmDialog
        open={Boolean(deleting)}
        onOpenChange={(open) => !open && setDeleting(undefined)}
        title={t('styles.deleteTitle', { name: deleting?.name ?? '' })}
        confirmLabel={t('common.delete')}
        destructive
        onConfirm={async () => {
          if (!deleting) return
          await api.deleteStyle(deleting.id)
          await refresh()
          await useApp.getState().reload()
        }}
      />
    </div>
  )
}
