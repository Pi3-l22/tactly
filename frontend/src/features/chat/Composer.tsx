import {
  Brain,
  ClipboardPaste,
  Image as ImageIcon,
  Layers,
  MessageCircleReply,
  NotebookPen,
  Send,
  Sparkles,
  Square,
  Wand2,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/controls'
import { AutoTextarea, Input } from '@/components/ui/input'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Tooltip,
} from '@/components/ui/menu'
import { useT } from '@/lib/i18n'
import { readClipboard } from '@/lib/platform'
import type { Length, Mode, Style } from '@/lib/types'
import { cn, runeLength } from '@/lib/utils'
import { LengthPicker, StylePicker } from './Pickers'
import type { SendOptions } from './useConversation'

export interface ComposerState {
  mode: Mode
  styleID: string
  length: Length
  customMin: number
  customMax: number
  candidates: number
}

const MAX_INPUT = 2000
const MODE_ICONS: Record<Mode, React.ReactNode> = {
  reply: <MessageCircleReply />,
  polish: <Wand2 />,
  opener: <Sparkles />,
  analyze: <Brain />,
}

interface ComposerProps {
  state: ComposerState
  onStateChange: (state: ComposerState) => void
  styles: Style[]
  busy: boolean
  sendShortcut: 'enter' | 'mod-enter'
  onSend: (options: SendOptions) => void
  onStop: () => void
  onPasteImages: (files: File[]) => void
  onImportScreenshot: () => void
  onRecord: () => void
  draftText?: { text: string; nonce: number }
  compact?: boolean
}

export function Composer({
  state,
  onStateChange,
  styles,
  busy,
  sendShortcut,
  onSend,
  onStop,
  onPasteImages,
  onImportScreenshot,
  onRecord,
  draftText,
  compact,
}: ComposerProps) {
  const t = useT()
  const [text, setText] = useState('')
  const [context, setContext] = useState('')
  const [showContext, setShowContext] = useState(false)
  const textarea = useRef<HTMLTextAreaElement>(null)
  const set = (patch: Partial<ComposerState>) => onStateChange({ ...state, ...patch })

  useEffect(() => {
    if (draftText) {
      setText(draftText.text)
      textarea.current?.focus()
    }
  }, [draftText])

  const textRequired = state.mode === 'polish'
  const canSend = !busy && (!textRequired || text.trim().length > 0) && runeLength(text) <= MAX_INPUT

  function submit() {
    if (!canSend) return
    onSend({
      mode: state.mode,
      text: text.trim() || undefined,
      context: context.trim() || undefined,
      styleID: state.styleID,
      length: state.length,
      customMin: state.customMin,
      customMax: state.customMax,
      candidates: state.mode === 'analyze' ? 1 : state.candidates,
    })
    setText('')
  }

  function onKeyDown(event: React.KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Enter' || event.nativeEvent.isComposing || event.keyCode === 229) return
    const mod = event.ctrlKey || event.metaKey
    if (sendShortcut === 'enter' ? !event.shiftKey && !mod : mod) {
      event.preventDefault()
      submit()
    }
  }

  function onPaste(event: React.ClipboardEvent) {
    const files = Array.from(event.clipboardData.files).filter((file) => file.type.startsWith('image/'))
    if (files.length) {
      event.preventDefault()
      onPasteImages(files)
    }
  }

  async function pasteClipboard() {
    const value = await readClipboard()
    if (value) {
      setText((prev) => (prev ? `${prev}\n${value}` : value))
      textarea.current?.focus()
    }
  }

  const modes: Mode[] = ['reply', 'polish', 'opener', 'analyze']
  const count = runeLength(text)

  return (
    <div className={cn('mx-auto w-full max-w-3xl px-3 pb-3 md:px-6 md:pb-5', compact && 'px-2 pb-2')}>
      <div className="mb-2 flex items-center gap-2 overflow-x-auto scrollbar-thin">
        <Segmented
          size="sm"
          value={state.mode}
          ariaLabel="mode"
          onValueChange={(mode) => set({ mode })}
          options={modes.map((mode) => ({
            value: mode,
            label: t(`modes.${mode}.label`),
            icon: MODE_ICONS[mode],
            title: t(`modes.${mode}.desc`),
          }))}
        />
      </div>
      <div className="rounded-2xl border bg-card shadow-soft transition-shadow focus-within:border-primary/40 focus-within:shadow-pop">
        {showContext && (
          <div className="flex items-center gap-2 border-b px-3 py-2">
            <NotebookPen className="size-4 shrink-0 text-muted-foreground" />
            <Input
              value={context}
              maxLength={1000}
              onChange={(e) => setContext(e.target.value)}
              placeholder={t('chat.contextPlaceholder')}
              className="h-7 border-0 bg-transparent px-0 shadow-none focus-visible:ring-0"
            />
          </div>
        )}
        <div className="px-3.5 pt-3">
          <AutoTextarea
            ref={textarea}
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={onKeyDown}
            onPaste={onPaste}
            placeholder={t(`modes.${state.mode}.placeholder`)}
            maxRows={compact ? 6 : 10}
            aria-label={t(`modes.${state.mode}.label`)}
          />
        </div>
        <div className="flex items-center gap-1.5 px-2.5 pt-1 pb-2.5">
          <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto scrollbar-thin">
            {state.mode !== 'analyze' && (
              <>
                <StylePicker
                  styles={styles}
                  value={state.styleID}
                  onChange={(styleID) => set({ styleID })}
                  compact={compact}
                />
                <LengthPicker
                  value={state.length}
                  min={state.customMin}
                  max={state.customMax}
                  onChange={(length, customMin, customMax) => set({ length, customMin, customMax })}
                />
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="xs"
                      className="h-7 rounded-full border bg-card px-2.5 font-normal"
                    >
                      <Layers className="opacity-60" />
                      {t('chat.candidates', { n: state.candidates })}
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="start" className="min-w-32">
                    {[1, 2, 3].map((n) => (
                      <DropdownMenuItem key={n} onSelect={() => set({ candidates: n })}>
                        {t('chat.candidates', { n })}
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuContent>
                </DropdownMenu>
              </>
            )}
            <Tooltip content={t('chat.addContext')}>
              <Button
                variant={showContext ? 'secondary' : 'subtle'}
                size="icon-xs"
                onClick={() => setShowContext((v) => !v)}
                aria-label={t('chat.addContext')}
              >
                <NotebookPen />
              </Button>
            </Tooltip>
            <Tooltip content={t('chat.importScreenshot')}>
              <Button
                variant="subtle"
                size="icon-xs"
                onClick={onImportScreenshot}
                aria-label={t('chat.importScreenshot')}
              >
                <ImageIcon />
              </Button>
            </Tooltip>
            <Tooltip content={t('chat.recordMessage')}>
              <Button variant="subtle" size="icon-xs" onClick={onRecord} aria-label={t('chat.recordMessage')}>
                <MessageCircleReply className="-scale-x-100" />
              </Button>
            </Tooltip>
            <Tooltip content={t('chat.paste')}>
              <Button variant="subtle" size="icon-xs" onClick={pasteClipboard} aria-label={t('chat.paste')}>
                <ClipboardPaste />
              </Button>
            </Tooltip>
          </div>
          {count > 0 && (
            <span
              className={cn(
                'shrink-0 text-[11px] tabular-nums text-muted-foreground',
                count > MAX_INPUT && 'text-destructive',
              )}
            >
              {count}/{MAX_INPUT}
            </span>
          )}
          {busy ? (
            <Button size="sm" variant="secondary" onClick={onStop} className="rounded-full">
              <Square className="fill-current" />
              {!compact && t('chat.stop')}
            </Button>
          ) : (
            <Button size="sm" onClick={submit} disabled={!canSend} className="rounded-full">
              <Send />
              {!compact && t(`modes.${state.mode}.send`)}
            </Button>
          )}
        </div>
      </div>
      {!compact && (
        <p className="mt-1.5 text-center text-[11px] text-muted-foreground/80">
          {sendShortcut === 'enter' ? t('chat.sendHintEnter') : t('chat.sendHintMod')}
        </p>
      )}
    </div>
  )
}
