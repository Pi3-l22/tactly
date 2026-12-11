import { Check, Shield } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/controls'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Field, Input, Textarea } from '@/components/ui/input'
import { Select } from '@/components/ui/menu'
import { ApiError, api } from '@/lib/api'
import { errorText, styleName, useLocale, useT } from '@/lib/i18n'
import type { Contact, Gender, Initiative, Relationship } from '@/lib/types'
import { CONTACT_COLORS, cn } from '@/lib/utils'
import { useApp } from '@/stores/app'
import { useUI } from '@/stores/ui'

const RELATIONSHIPS: Relationship[] = [
  'unspecified',
  'new',
  'friend',
  'ambiguous',
  'partner',
  'family',
  'colleague',
  'custom',
]
const MBTI = [
  'INTJ',
  'INTP',
  'ENTJ',
  'ENTP',
  'INFJ',
  'INFP',
  'ENFJ',
  'ENFP',
  'ISTJ',
  'ISFJ',
  'ESTJ',
  'ESFJ',
  'ISTP',
  'ISFP',
  'ESTP',
  'ESFP',
]

export const emptyContact = (): Contact => ({
  id: '',
  name: '',
  gender: '',
  birthYear: 0,
  relationship: 'unspecified',
  customRelationship: '',
  initiative: 'natural',
  occupation: '',
  mbti: '',
  personality: '',
  interactionStyle: '',
  sharedExperience: '',
  notes: '',
  color: '',
  pinned: false,
  defaultStyleID: '',
})

export function GenderSelect({
  value,
  onChange,
  id,
}: {
  value: Gender
  onChange: (value: Gender) => void
  id?: string
}) {
  const t = useT()
  return (
    <Select
      id={id}
      value={value}
      onValueChange={(v) => onChange(v as Gender)}
      options={[
        { value: '', label: t('contacts.genders.unset') },
        { value: 'female', label: t('contacts.genders.female') },
        { value: 'male', label: t('contacts.genders.male') },
        { value: 'other', label: t('contacts.genders.other') },
      ]}
    />
  )
}

export function MBTISelect({
  value,
  onChange,
  id,
}: {
  value: string
  onChange: (value: string) => void
  id?: string
}) {
  const t = useT()
  return (
    <Select
      id={id}
      value={value}
      onValueChange={onChange}
      options={[
        { value: '', label: t('contacts.genders.unset') },
        ...MBTI.map((type) => ({ value: type, label: type })),
      ]}
    />
  )
}

export function ContactEditor() {
  const t = useT()
  const locale = useLocale()
  const navigate = useNavigate()
  const { open, contact } = useUI((s) => s.contactEditor)
  const close = useUI((s) => s.closeContactEditor)
  const upsert = useApp((s) => s.upsertContact)
  const styles = useApp((s) => s.boot?.styles ?? [])
  const [form, setForm] = useState<Contact>(emptyContact)
  const [busy, setBusy] = useState(false)
  const [fieldError, setFieldError] = useState<{ field?: string; message?: string }>({})

  useEffect(() => {
    if (open) {
      setForm(contact ? { ...contact } : emptyContact())
      setFieldError({})
    }
  }, [open, contact])

  const set = <K extends keyof Contact>(key: K, value: Contact[K]) =>
    setForm((prev) => ({ ...prev, [key]: value }))

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    if (!form.name.trim()) {
      setFieldError({ field: 'name', message: t('errors.invalid_input') })
      return
    }
    setBusy(true)
    try {
      const saved = await api.saveContact(form)
      upsert(saved)
      toast.success(t('common.saved'))
      close()
      if (!contact) navigate(`/chat/${saved.id}`)
    } catch (error) {
      const apiError = error instanceof ApiError ? error : undefined
      setFieldError({
        field: apiError?.field,
        message: errorText(t, apiError?.code ?? 'internal', apiError?.message),
      })
      if (!apiError?.field) toast.error(errorText(t, apiError?.code ?? 'internal'))
    } finally {
      setBusy(false)
    }
  }

  const err = (field: string) => (fieldError.field === field ? fieldError.message : undefined)
  const initiatives: Initiative[] = ['restrained', 'natural', 'active']

  return (
    <Dialog open={open} onOpenChange={(value) => !value && close()}>
      <DialogContent
        size="lg"
        title={contact ? t('contacts.edit') : t('contacts.new')}
        description={
          <span className="inline-flex items-center gap-1.5">
            <Shield className="size-3.5" />
            {t('contacts.privacyNote')}
          </span>
        }
        footer={
          <>
            <Button variant="outline" onClick={close}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" form="contact-form" disabled={busy}>
              {busy ? t('common.saving') : t('common.save')}
            </Button>
          </>
        }
      >
        <form id="contact-form" onSubmit={submit} className="space-y-6">
          <section className="space-y-4">
            <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
              {t('contacts.sections.basic')}
            </h3>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('contacts.fields.name')} error={err('name')}>
                <Input
                  value={form.name}
                  maxLength={40}
                  autoFocus
                  placeholder={t('contacts.placeholders.name')}
                  onChange={(e) => set('name', e.target.value)}
                />
              </Field>
              <Field label={t('contacts.fields.relationship')} error={err('relationship')}>
                <Select
                  value={form.relationship}
                  onValueChange={(v) => set('relationship', v as Relationship)}
                  options={RELATIONSHIPS.map((r) => ({ value: r, label: t(`contacts.relationships.${r}`) }))}
                />
              </Field>
              {form.relationship === 'custom' && (
                <Field
                  label={t('contacts.fields.customRelationship')}
                  error={err('customRelationship')}
                  className="sm:col-span-2"
                >
                  <Input
                    value={form.customRelationship}
                    maxLength={40}
                    placeholder={t('contacts.placeholders.customRelationship')}
                    onChange={(e) => set('customRelationship', e.target.value)}
                  />
                </Field>
              )}
              <Field
                label={t('contacts.fields.initiative')}
                className="sm:col-span-2"
                hint={t(`contacts.initiatives.${form.initiative}.desc`)}
              >
                <Segmented
                  value={form.initiative}
                  onValueChange={(v) => set('initiative', v)}
                  className="w-full"
                  options={initiatives.map((value) => ({
                    value,
                    label: t(`contacts.initiatives.${value}.label`),
                  }))}
                />
              </Field>
              <Field label={t('contacts.fields.gender')}>
                <GenderSelect value={form.gender} onChange={(v) => set('gender', v)} />
              </Field>
              <Field label={t('contacts.fields.birthYear')} error={err('birthYear')}>
                <Input
                  inputMode="numeric"
                  placeholder={t('contacts.placeholders.birthYear')}
                  value={form.birthYear || ''}
                  onChange={(e) =>
                    set('birthYear', Number(e.target.value.replace(/\D/g, '').slice(0, 4)) || 0)
                  }
                />
              </Field>
              <Field label={t('contacts.fields.mbti')}>
                <MBTISelect value={form.mbti} onChange={(v) => set('mbti', v)} />
              </Field>
              <Field label={t('contacts.fields.occupation')}>
                <Input
                  value={form.occupation}
                  maxLength={500}
                  placeholder={t('contacts.placeholders.occupation')}
                  onChange={(e) => set('occupation', e.target.value)}
                />
              </Field>
            </div>
          </section>

          <section className="space-y-4">
            <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
              {t('contacts.sections.personality')}
            </h3>
            <Field label={t('contacts.fields.personality')}>
              <Textarea
                rows={2}
                className="min-h-16"
                maxLength={500}
                value={form.personality}
                placeholder={t('contacts.placeholders.personality')}
                onChange={(e) => set('personality', e.target.value)}
              />
            </Field>
            <Field label={t('contacts.fields.interactionStyle')}>
              <Textarea
                rows={2}
                className="min-h-16"
                maxLength={500}
                value={form.interactionStyle}
                placeholder={t('contacts.placeholders.interactionStyle')}
                onChange={(e) => set('interactionStyle', e.target.value)}
              />
            </Field>
            <Field label={t('contacts.fields.sharedExperience')}>
              <Textarea
                rows={2}
                className="min-h-16"
                maxLength={500}
                value={form.sharedExperience}
                placeholder={t('contacts.placeholders.sharedExperience')}
                onChange={(e) => set('sharedExperience', e.target.value)}
              />
            </Field>
          </section>

          <section className="space-y-4">
            <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
              {t('contacts.sections.more')}
            </h3>
            <Field label={t('contacts.fields.notes')}>
              <Textarea
                rows={2}
                className="min-h-16"
                maxLength={500}
                value={form.notes}
                placeholder={t('contacts.placeholders.notes')}
                onChange={(e) => set('notes', e.target.value)}
              />
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={t('contacts.fields.defaultStyle')}>
                <Select
                  value={form.defaultStyleID}
                  onValueChange={(v) => set('defaultStyleID', v)}
                  options={[
                    { value: '', label: t('contacts.useDefaultStyle') },
                    ...styles.map((s) => ({ value: s.id, label: `${s.icon} ${styleName(s, locale)}` })),
                  ]}
                />
              </Field>
              <Field label={t('contacts.fields.color')}>
                <div className="flex h-9 flex-wrap items-center gap-1.5">
                  {['', ...CONTACT_COLORS].map((color) => (
                    <button
                      key={color || 'auto'}
                      type="button"
                      aria-label={color || 'auto'}
                      onClick={() => set('color', color)}
                      className={cn(
                        'flex size-6 items-center justify-center rounded-full border-2 transition-transform hover:scale-110',
                        form.color === color ? 'border-foreground' : 'border-transparent',
                        !color && 'bg-[conic-gradient(#f0436b,#f97316,#22c55e,#0ea5e9,#a855f7,#f0436b)]',
                      )}
                      style={color ? { background: color } : undefined}
                    >
                      {form.color === color && <Check className="size-3 text-white" />}
                    </button>
                  ))}
                </div>
              </Field>
            </div>
          </section>
        </form>
      </DialogContent>
    </Dialog>
  )
}
