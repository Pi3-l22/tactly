import { Check, ChevronDown, Ruler } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input, Label } from '@/components/ui/input'
import { Popover, PopoverClose, PopoverContent, PopoverTrigger } from '@/components/ui/menu'
import { styleName, styleSummary, useLocale, useT } from '@/lib/i18n'
import type { Length, Style, StyleCategory } from '@/lib/types'
import { cn } from '@/lib/utils'

const CATEGORIES: StyleCategory[] = ['standard', 'featured', 'custom']

interface StylePickerProps {
  styles: Style[]
  value: string
  onChange: (id: string) => void
  compact?: boolean
}

export function StylePicker({ styles, value, onChange, compact }: StylePickerProps) {
  const t = useT()
  const locale = useLocale()
  const [open, setOpen] = useState(false)
  const current = styles.find((s) => s.id === value) ?? styles[0]
  const grouped = useMemo(
    () =>
      CATEGORIES.map((category) => ({
        category,
        items: styles.filter((s) => s.category === category),
      })).filter((g) => g.items.length),
    [styles],
  )
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="xs"
          className="h-7 max-w-44 rounded-full border bg-card px-2.5 font-normal"
          title={t('chat.style')}
        >
          <span>{current?.icon}</span>
          <span className="truncate">{styleName(current, locale)}</span>
          {!compact && <ChevronDown className="opacity-50" />}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[min(92vw,420px)] p-0" align="start">
        <div className="max-h-[min(60vh,440px)] overflow-y-auto p-2 scrollbar-thin">
          {grouped.map(({ category, items }) => (
            <div key={category} className="mb-1">
              <div className="px-2 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
                {t(`styles.categories.${category}`)}
              </div>
              <div className="grid grid-cols-2 gap-1">
                {items.map((style) => (
                  <button
                    key={style.id}
                    type="button"
                    onClick={() => {
                      onChange(style.id)
                      setOpen(false)
                    }}
                    className={cn(
                      'flex items-start gap-2 rounded-lg px-2 py-1.5 text-left transition-colors hover:bg-muted',
                      style.id === value && 'bg-accent/70 hover:bg-accent',
                    )}
                  >
                    <span className="mt-0.5 text-base leading-none">{style.icon}</span>
                    <span className="min-w-0">
                      <span className="block truncate text-[13px] font-medium">
                        {styleName(style, locale)}
                      </span>
                      <span className="line-clamp-1 text-[11px] text-muted-foreground">
                        {styleSummary(style, locale)}
                      </span>
                    </span>
                  </button>
                ))}
              </div>
            </div>
          ))}
        </div>
      </PopoverContent>
    </Popover>
  )
}

interface LengthPickerProps {
  value: Length
  min: number
  max: number
  onChange: (length: Length, min: number, max: number) => void
}

export function LengthPicker({ value, min, max, onChange }: LengthPickerProps) {
  const t = useT()
  const [draft, setDraft] = useState({ min, max })
  const label = value === 'custom' ? t('chat.lengthCustomRange', { min, max }) : t(`chat.lengths.${value}`)
  return (
    <Popover onOpenChange={(open) => open && setDraft({ min, max })}>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="xs"
          className="h-7 rounded-full border bg-card px-2.5 font-normal"
          title={t('chat.length')}
        >
          <Ruler className="opacity-60" />
          {label}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-60 p-1.5">
        {(['short', 'medium', 'long'] as const).map((length) => (
          <PopoverClose asChild key={length}>
            <button
              type="button"
              onClick={() => onChange(length, min, max)}
              className="flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-[13px] hover:bg-muted"
            >
              {t(`chat.lengths.${length}`)}
              {value === length && <Check className="size-4 text-primary" />}
            </button>
          </PopoverClose>
        ))}
        <div className="mt-1 border-t px-2.5 pt-2.5 pb-1.5">
          <Label className="text-xs text-muted-foreground">{t('chat.customLengthTitle')}</Label>
          <div className="mt-2 flex items-center gap-2">
            <Input
              aria-label={t('chat.min')}
              inputMode="numeric"
              className="h-8"
              value={draft.min}
              onChange={(e) =>
                setDraft((d) => ({ ...d, min: Number(e.target.value.replace(/\D/g, '')) || 0 }))
              }
            />
            <span className="text-muted-foreground">–</span>
            <Input
              aria-label={t('chat.max')}
              inputMode="numeric"
              className="h-8"
              value={draft.max}
              onChange={(e) =>
                setDraft((d) => ({ ...d, max: Number(e.target.value.replace(/\D/g, '')) || 0 }))
              }
            />
            <PopoverClose asChild>
              <Button
                size="xs"
                disabled={draft.min < 1 || draft.max > 500 || draft.min > draft.max}
                onClick={() => onChange('custom', draft.min, draft.max)}
              >
                <Check />
              </Button>
            </PopoverClose>
          </div>
        </div>
      </PopoverContent>
    </Popover>
  )
}
