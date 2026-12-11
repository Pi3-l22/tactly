import { ArrowRightLeft, ImagePlus, Info, ScanText, Trash2, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Segmented, Switch } from '@/components/ui/controls'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Label, Textarea } from '@/components/ui/input'
import { Spinner } from '@/components/ui/misc'
import { api, toApiError } from '@/lib/api'
import { errorText, useT } from '@/lib/i18n'
import { fileToBase64 } from '@/lib/platform'
import type { Message } from '@/lib/types'
import { cn } from '@/lib/utils'

interface ScreenshotProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  contactID: string
  initialFiles?: File[]
  onImported: (messages: Message[]) => void
}

interface Shot {
  file: File
  url: string
}

const MAX_FILES = 6
const MAX_BYTES = 8 * 1024 * 1024

export function ScreenshotImportDialog({
  open,
  onOpenChange,
  contactID,
  initialFiles,
  onImported,
}: ScreenshotProps) {
  const t = useT()
  const [shots, setShots] = useState<Shot[]>([])
  const [lines, setLines] = useState<{ role: 'them' | 'me'; text: string }[] | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()
  const input = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!open) {
      setShots((prev) => {
        for (const shot of prev) URL.revokeObjectURL(shot.url)
        return []
      })
      setLines(null)
      setError(undefined)
    }
  }, [open])

  // biome-ignore lint/correctness/useExhaustiveDependencies: run once per opening with the pasted files
  useEffect(() => {
    if (open && initialFiles?.length) addFiles(initialFiles)
  }, [open, initialFiles])

  function addFiles(files: File[]) {
    const images = files.filter((file) => file.type.startsWith('image/'))
    if (images.some((file) => file.size > MAX_BYTES)) toast.error(t('chat.screenshot.tooLarge'))
    setShots((prev) => {
      const next = [
        ...prev,
        ...images
          .filter((file) => file.size <= MAX_BYTES)
          .map((file) => ({ file, url: URL.createObjectURL(file) })),
      ]
      if (next.length > MAX_FILES) toast.error(t('chat.screenshot.tooMany'))
      return next.slice(0, MAX_FILES)
    })
    setLines(null)
  }

  async function recognize() {
    if (!shots.length) return
    setBusy(true)
    setError(undefined)
    try {
      const images = await Promise.all(
        shots.map(async (shot) => ({ mime: shot.file.type, data: await fileToBase64(shot.file) })),
      )
      const result = await api.extract(images)
      setLines(result.messages.map((m) => ({ role: m.role, text: m.text })))
    } catch (err) {
      const apiError = toApiError(err)
      setError([errorText(t, apiError.code, apiError.message), apiError.detail].filter(Boolean).join(' — '))
    } finally {
      setBusy(false)
    }
  }

  async function commit() {
    if (!lines?.length) return
    setBusy(true)
    try {
      const saved = await api.addMessages(
        contactID,
        lines.map((line) => ({ role: line.role, content: line.text })),
        'imported',
      )
      onImported(saved)
      toast.success(t('chat.screenshot.imported', { n: saved.length }))
      onOpenChange(false)
    } catch (err) {
      toast.error(errorText(t, toApiError(err).code))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        size="lg"
        title={t('chat.screenshot.title')}
        description={t('chat.screenshot.desc')}
        footer={
          lines ? (
            <>
              <Button variant="outline" onClick={() => setLines(null)}>
                {t('common.back')}
              </Button>
              <Button onClick={commit} disabled={busy || lines.length === 0}>
                {busy && <Spinner />}
                {t('chat.screenshot.importN', { n: lines.length })}
              </Button>
            </>
          ) : (
            <Button onClick={recognize} disabled={busy || shots.length === 0}>
              {busy ? <Spinner /> : <ScanText />}
              {busy ? t('chat.screenshot.recognizing') : t('chat.screenshot.recognize')}
            </Button>
          )
        }
      >
        {!lines ? (
          <div className="space-y-3" onPaste={(e) => addFiles(Array.from(e.clipboardData.files))}>
            <button
              type="button"
              onClick={() => input.current?.click()}
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault()
                addFiles(Array.from(e.dataTransfer.files))
              }}
              className="flex w-full flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed px-4 py-8 text-center text-sm text-muted-foreground transition-colors hover:border-primary/50 hover:bg-accent/30"
            >
              <ImagePlus className="size-8 text-primary/70" />
              {t('chat.screenshot.drop')}
            </button>
            <input
              ref={input}
              type="file"
              accept="image/png,image/jpeg,image/webp,image/gif"
              multiple
              hidden
              onChange={(e) => {
                addFiles(Array.from(e.target.files ?? []))
                e.target.value = ''
              }}
            />
            {shots.length > 0 && (
              <div className="grid grid-cols-3 gap-2 sm:grid-cols-6">
                {shots.map((shot, index) => (
                  <div
                    key={shot.url}
                    className="group relative aspect-[9/16] overflow-hidden rounded-lg border bg-muted"
                  >
                    <img src={shot.url} alt="" className="size-full object-cover" />
                    <button
                      type="button"
                      aria-label={t('common.delete')}
                      onClick={() => {
                        URL.revokeObjectURL(shot.url)
                        setShots((prev) => prev.filter((_, i) => i !== index))
                      }}
                      className="absolute top-1 right-1 rounded-full bg-black/60 p-1 text-white opacity-0 transition-opacity group-hover:opacity-100"
                    >
                      <X className="size-3" />
                    </button>
                  </div>
                ))}
              </div>
            )}
            {error && (
              <p className="rounded-lg bg-destructive/10 px-3 py-2 text-[13px] text-destructive">{error}</p>
            )}
            <p className="flex gap-2 text-xs leading-relaxed text-muted-foreground">
              <Info className="mt-0.5 size-3.5 shrink-0" />
              {t('chat.screenshot.visionHint')}
            </p>
          </div>
        ) : (
          <div className="space-y-2">
            <p className="text-[13px] text-muted-foreground">{t('chat.screenshot.result')}</p>
            <div className="space-y-1.5">
              {lines.map((line, index) => (
                <div
                  key={index}
                  className={cn('group flex items-center gap-2', line.role === 'me' && 'flex-row-reverse')}
                >
                  <div
                    className={cn(
                      'max-w-[75%] rounded-2xl px-3 py-1.5 text-sm whitespace-pre-wrap',
                      line.role === 'me' ? 'bg-bubble-me text-bubble-me-foreground' : 'border bg-bubble-them',
                    )}
                  >
                    {line.text}
                  </div>
                  <div className="flex opacity-60 group-hover:opacity-100">
                    <Button
                      variant="subtle"
                      size="icon-xs"
                      aria-label={t('chat.switchRole')}
                      onClick={() =>
                        setLines((prev) =>
                          prev!.map((l, i) =>
                            i === index ? { ...l, role: l.role === 'me' ? 'them' : 'me' } : l,
                          ),
                        )
                      }
                    >
                      <ArrowRightLeft />
                    </Button>
                    <Button
                      variant="subtle"
                      size="icon-xs"
                      aria-label={t('common.delete')}
                      onClick={() => setLines((prev) => prev!.filter((_, i) => i !== index))}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}

interface RecordProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  contactID: string
  onAdded: (messages: Message[]) => void
}

export function RecordDialog({ open, onOpenChange, contactID, onAdded }: RecordProps) {
  const t = useT()
  const [role, setRole] = useState<'them' | 'me'>('them')
  const [text, setText] = useState('')
  const [split, setSplit] = useState(true)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (open) setText('')
  }, [open])

  async function save() {
    const contents = split
      ? text
          .split('\n')
          .map((line) => line.trim())
          .filter(Boolean)
      : [text.trim()]
    if (!contents.length || !contents[0]) return
    setBusy(true)
    try {
      const saved = await api.addMessages(
        contactID,
        contents.map((content) => ({ role, content })),
        'manual',
      )
      onAdded(saved)
      toast.success(t('chat.record.added', { n: saved.length }))
      setText('')
    } catch (error) {
      toast.error(errorText(t, toApiError(error).code))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title={t('chat.record.title')}
        description={t('chat.record.desc')}
        footer={
          <>
            <Button variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.close')}
            </Button>
            <Button onClick={save} disabled={busy || !text.trim()}>
              {t('common.add')}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Segmented
            value={role}
            onValueChange={setRole}
            className="w-full"
            options={[
              { value: 'them', label: t('chat.record.theySaid') },
              { value: 'me', label: t('chat.record.iSaid') },
            ]}
          />
          <Textarea
            autoFocus
            rows={5}
            value={text}
            placeholder={t('chat.record.placeholder')}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) void save()
            }}
          />
          <div className="flex items-center gap-2">
            <Switch id="split-lines" checked={split} onCheckedChange={setSplit} />
            <Label htmlFor="split-lines" className="font-normal text-muted-foreground">
              {t('chat.record.splitLines')}
            </Label>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
