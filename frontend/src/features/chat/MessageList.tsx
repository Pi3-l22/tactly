import {
  AlertCircle,
  ArrowRightLeft,
  Brain,
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  GraduationCap,
  MessageCircleReply,
  Pencil,
  RefreshCw,
  Settings2,
  Sparkles,
  Trash2,
  Wand2,
  X,
} from 'lucide-react'
import { Fragment, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Textarea } from '@/components/ui/input'
import { Tooltip } from '@/components/ui/menu'
import { Avatar, Badge, Spinner } from '@/components/ui/misc'
import { api, toApiError } from '@/lib/api'
import { errorText, styleName, useLocale, useT } from '@/lib/i18n'
import { copyText } from '@/lib/platform'
import type { Contact, Message, Style } from '@/lib/types'
import { clockTime, cn, dayLabel } from '@/lib/utils'
import { useApp } from '@/stores/app'
import type { Conversation, Pending, SendOptions } from './useConversation'

interface ListProps {
  conversation: Conversation
  contact?: Contact
  styles: Style[]
  composerDefaults: Pick<SendOptions, 'styleID' | 'length' | 'customMin' | 'customMax' | 'candidates'>
  empty: React.ReactNode
}

function ActionButton({
  label,
  icon,
  onClick,
  active,
}: {
  label: string
  icon: React.ReactNode
  onClick: () => void
  active?: boolean
}) {
  return (
    <Tooltip content={label}>
      <Button
        variant="subtle"
        size="icon-xs"
        aria-label={label}
        onClick={onClick}
        className={cn(active && 'text-primary')}
      >
        {icon}
      </Button>
    </Tooltip>
  )
}

function Actions({ children, align }: { children: React.ReactNode; align: 'left' | 'right' }) {
  return (
    <div
      className={cn(
        'flex items-center gap-0.5 opacity-100 transition-opacity md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100',
        align === 'right' ? 'justify-end' : 'justify-start',
      )}
    >
      {children}
    </div>
  )
}

function Typing() {
  return (
    <span className="ml-0.5 inline-block h-4 w-[2px] translate-y-0.5 animate-blink bg-current align-baseline" />
  )
}

export function MessageList({ conversation, contact, styles, composerDefaults, empty }: ListProps) {
  const t = useT()
  const locale = useLocale()
  const scroller = useRef<HTMLDivElement>(null)
  const stick = useRef(true)
  const { messages, pending, loading, hasMore } = conversation
  const [loadingMore, setLoadingMore] = useState(false)

  // Keep the view pinned to the bottom while streaming unless the user scrolled up.
  // The signature changes whenever content grows; it is the only trigger needed.
  const signature = `${messages.length}:${messages.at(-1)?.id}:${pending.map((p) => p.texts.join('').length + (p.error ? 1 : 0)).join(',')}`
  useLayoutEffect(() => {
    if (!signature) return
    const element = scroller.current
    if (element && stick.current) element.scrollTop = element.scrollHeight
  }, [signature])

  // biome-ignore lint/correctness/useExhaustiveDependencies: re-stick when the conversation changes
  useEffect(() => {
    stick.current = true
  }, [contact?.id])

  const onScroll = () => {
    const element = scroller.current
    if (!element) return
    stick.current = element.scrollHeight - element.scrollTop - element.clientHeight < 80
  }

  const regenerating = new Map(pending.filter((p) => p.regenerateID).map((p) => [p.regenerateID!, p]))
  const fresh = pending.filter((p) => !p.regenerateID)

  if (loading) {
    return (
      <div className="flex h-full items-center justify-center">
        <Spinner className="text-muted-foreground" />
      </div>
    )
  }

  return (
    <div ref={scroller} onScroll={onScroll} className="h-full overflow-y-auto scrollbar-thin">
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-1 px-3 pt-4 pb-6 md:px-6">
        {hasMore && (
          <div className="flex justify-center pb-2">
            <Button
              variant="ghost"
              size="xs"
              disabled={loadingMore}
              onClick={async () => {
                setLoadingMore(true)
                stick.current = false
                try {
                  await conversation.loadMore()
                } finally {
                  setLoadingMore(false)
                }
              }}
            >
              {loadingMore ? <Spinner /> : null}
              {t('common.loadMore')}
            </Button>
          </div>
        )}
        {messages.length === 0 && fresh.length === 0 && empty}
        {messages.map((message, index) => {
          const previous = messages[index - 1]
          const showDay =
            !previous ||
            new Date(previous.createdAt).toDateString() !== new Date(message.createdAt).toDateString()
          return (
            <Fragment key={message.id}>
              {showDay && (
                <div className="my-3 flex justify-center">
                  <span className="rounded-full bg-muted px-2.5 py-0.5 text-[11px] text-muted-foreground">
                    {dayLabel(message.createdAt, locale)}
                  </span>
                </div>
              )}
              <MessageItem
                message={message}
                contact={contact}
                styles={styles}
                conversation={conversation}
                pending={regenerating.get(message.id)}
                composerDefaults={composerDefaults}
                messages={messages}
              />
            </Fragment>
          )
        })}
        {fresh.map((entry) => (
          <PendingItem key={entry.streamID} entry={entry} conversation={conversation} />
        ))}
      </div>
    </div>
  )
}

interface ItemProps {
  message: Message
  messages: Message[]
  contact?: Contact
  styles: Style[]
  conversation: Conversation
  pending?: Pending
  composerDefaults: ListProps['composerDefaults']
}

function MessageItem({
  message,
  messages,
  contact,
  styles,
  conversation,
  pending,
  composerDefaults,
}: ItemProps) {
  const t = useT()
  const locale = useLocale()
  const learningEnabled = useApp((s) => s.boot?.settings.learningEnabled)
  const setLearning = useApp((s) => s.setLearning)
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(message.content)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [busy, setBusy] = useState(false)

  const copy = async () => {
    if (await copyText(message.content)) toast.success(t('common.copied'))
  }
  const update = async (body: Parameters<typeof api.updateMessage>[1]) => {
    try {
      conversation.replaceMessage(await api.updateMessage(message.id, body))
      return true
    } catch (error) {
      toast.error(errorText(t, toApiError(error).code))
      return false
    }
  }
  const remove = async () => {
    await api.deleteMessage(message.id)
    conversation.removeMessage(message.id)
  }
  const saveEdit = async () => {
    setBusy(true)
    if (await update({ content: draft })) setEditing(false)
    setBusy(false)
  }
  const adopt = async () => {
    try {
      const result = await api.adopt(message.id)
      conversation.replaceMessage(result.message)
      setLearning(result.learning)
      toast.success(t('chat.adopted'))
    } catch (error) {
      toast.error(errorText(t, toApiError(error).code, toApiError(error).message))
    }
  }
  const generateFrom = (mode: SendOptions['mode'], extra?: Partial<SendOptions>) =>
    void conversation.send({ ...composerDefaults, mode, sourceMessageID: message.id, ...extra })

  const confirm = (
    <ConfirmDialog
      open={confirmDelete}
      onOpenChange={setConfirmDelete}
      title={t('chat.deleteMessageTitle')}
      description={t('chat.deleteMessageDesc')}
      confirmLabel={t('common.delete')}
      destructive
      onConfirm={remove}
    />
  )

  const editor = (
    <div className="w-full max-w-[min(85%,560px)] space-y-2">
      <Textarea
        autoFocus
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        className="min-h-24 bg-card text-[15px]"
      />
      <div className="flex justify-end gap-1.5">
        <Button
          size="xs"
          variant="ghost"
          onClick={() => {
            setEditing(false)
            setDraft(message.content)
          }}
        >
          <X />
          {t('common.cancel')}
        </Button>
        <Button size="xs" onClick={saveEdit} disabled={busy || !draft.trim()}>
          <Check />
          {t('common.save')}
        </Button>
      </div>
    </div>
  )

  if (message.role === 'intent') {
    return (
      <div className="group my-2 flex flex-col items-center gap-1">
        <div className="flex max-w-[85%] items-center gap-1.5 rounded-full border border-dashed bg-card px-3 py-1 text-[12.5px] text-muted-foreground">
          <Sparkles className="size-3.5 text-primary" />
          <span className="font-medium">{t('chat.roleIntent')}</span>
          <span className="truncate">{message.content}</span>
        </div>
        <Actions align="left">
          <ActionButton label={t('chat.delete')} icon={<Trash2 />} onClick={() => setConfirmDelete(true)} />
        </Actions>
        {confirm}
      </div>
    )
  }

  if (message.role === 'analysis' && message.analysis) {
    const source = [...messages]
      .reverse()
      .find(
        (m) =>
          m.role === 'them' &&
          m.content === message.generation?.sourceText &&
          m.createdAt <= message.createdAt,
      )
    return (
      <div className="group my-2 animate-in">
        {pending ? (
          <div className="flex items-center gap-2 rounded-2xl border bg-card px-4 py-3 text-sm text-muted-foreground">
            <Spinner /> {t('chat.thinking')}
          </div>
        ) : (
          <AnalysisCard
            message={message}
            onSuggestion={(suggestion) =>
              source
                ? generateFrom('reply', { context: suggestion, sourceMessageID: source.id })
                : void conversation.send({ ...composerDefaults, mode: 'reply', context: suggestion })
            }
          />
        )}
        <Actions align="left">
          <ActionButton
            label={t('chat.regenerate')}
            icon={<RefreshCw />}
            onClick={() => void conversation.send({ mode: 'analyze', regenerateMessageID: message.id })}
          />
          <ActionButton label={t('chat.delete')} icon={<Trash2 />} onClick={() => setConfirmDelete(true)} />
        </Actions>
        {confirm}
      </div>
    )
  }

  const mine = message.role === 'me' || message.role === 'draft'
  const generated = message.source === 'generated' && message.role === 'me'
  const candidates = message.candidates ?? []
  const style = styles.find((s) => s.id === message.generation?.styleID)
  const streamingText = pending ? (pending.finals.find(Boolean) ?? pending.texts.find(Boolean) ?? '') : ''

  return (
    <div className={cn('group my-1 flex animate-in flex-col gap-1', mine ? 'items-end' : 'items-start')}>
      <div className={cn('flex max-w-full items-end gap-2', mine && 'flex-row-reverse')}>
        {!mine && (
          <Avatar
            name={contact?.name ?? t('chat.them')}
            id={contact?.id ?? 'quick'}
            color={contact?.color}
            size={28}
            className="mb-0.5"
          />
        )}
        {editing ? (
          editor
        ) : (
          <div className="flex max-w-[min(85vw,560px)] flex-col gap-1">
            {message.role === 'draft' && (
              <span className="self-end text-[11px] text-muted-foreground">{t('chat.roleDraft')}</span>
            )}
            <div
              className={cn(
                'rounded-2xl px-3.5 py-2 text-[15px] leading-relaxed break-words whitespace-pre-wrap',
                message.role === 'them' && 'rounded-bl-md border bg-bubble-them shadow-xs',
                message.role === 'me' && 'rounded-br-md bg-bubble-me text-bubble-me-foreground shadow-sm',
                message.role === 'draft' &&
                  'rounded-br-md border border-dashed bg-bubble-draft text-muted-foreground',
                generated &&
                  'bg-gradient-to-br from-[#ff7d6b] to-[#f0436b] dark:from-[#e8655a] dark:to-[#c93a5c]',
              )}
            >
              {pending ? (
                streamingText ? (
                  <>
                    {streamingText}
                    {!pending.finals.find(Boolean) && <Typing />}
                  </>
                ) : (
                  <span className="inline-flex items-center gap-2 opacity-80">
                    <Spinner /> {t('chat.thinking')}
                  </span>
                )
              ) : (
                message.content
              )}
            </div>
            {generated && !pending && (
              <div className="flex flex-wrap items-center justify-end gap-1.5 text-[11px] text-muted-foreground">
                {candidates.length > 1 && (
                  <span className="inline-flex items-center rounded-full border bg-card">
                    <button
                      type="button"
                      aria-label={t('chat.prevCandidate')}
                      className="px-1 py-0.5 hover:text-foreground disabled:opacity-40"
                      disabled={message.selected <= 0}
                      onClick={() => void update({ selected: message.selected - 1 })}
                    >
                      <ChevronLeft className="size-3.5" />
                    </button>
                    <span className="tabular-nums">
                      {t('chat.candidate', { n: message.selected + 1, total: candidates.length })}
                    </span>
                    <button
                      type="button"
                      aria-label={t('chat.nextCandidate')}
                      className="px-1 py-0.5 hover:text-foreground disabled:opacity-40"
                      disabled={message.selected >= candidates.length - 1}
                      onClick={() => void update({ selected: message.selected + 1 })}
                    >
                      <ChevronRight className="size-3.5" />
                    </button>
                  </span>
                )}
                {style && (
                  <span>
                    {style.icon} {styleName(style, locale)}
                  </span>
                )}
                {message.generation?.model && (
                  <span className="hidden sm:inline">· {message.generation.model}</span>
                )}
                {message.edited && <Badge>{t('chat.edited')}</Badge>}
                {message.learned && <Badge tone="success">{t('chat.learned')}</Badge>}
                {candidates[message.selected]?.repaired && <Badge tone="outline">{t('chat.repaired')}</Badge>}
                <span>· {clockTime(message.createdAt, locale)}</span>
              </div>
            )}
          </div>
        )}
      </div>
      {!editing && !pending && (
        <div className={cn(!mine && 'pl-9')}>
          <Actions align={mine ? 'right' : 'left'}>
            <ActionButton label={t('chat.copy')} icon={<Copy />} onClick={copy} />
            {message.role === 'them' && (
              <>
                <ActionButton
                  label={t('chat.replyToThis')}
                  icon={<MessageCircleReply />}
                  onClick={() => generateFrom('reply')}
                />
                <ActionButton
                  label={t('chat.analyzeThis')}
                  icon={<Brain />}
                  onClick={() => generateFrom('analyze', { candidates: 1 })}
                />
              </>
            )}
            {message.role === 'me' && !generated && (
              <ActionButton
                label={t('chat.polishThis')}
                icon={<Wand2 />}
                onClick={() => generateFrom('polish')}
              />
            )}
            {generated && (
              <ActionButton
                label={t('chat.regenerate')}
                icon={<RefreshCw />}
                onClick={() =>
                  void conversation.send({
                    mode: message.generation?.mode ?? 'reply',
                    regenerateMessageID: message.id,
                    candidates: 1,
                  })
                }
              />
            )}
            {message.role !== 'draft' && (
              <ActionButton
                label={t('chat.edit')}
                icon={<Pencil />}
                onClick={() => {
                  setDraft(message.content)
                  setEditing(true)
                }}
              />
            )}
            {generated && learningEnabled && message.edited && !message.learned && (
              <Tooltip content={t('chat.adopt')}>
                <Button variant="outline" size="xs" onClick={adopt} className="text-primary">
                  <GraduationCap />
                  {t('chat.adopt')}
                </Button>
              </Tooltip>
            )}
            {message.source !== 'generated' && (message.role === 'them' || message.role === 'me') && (
              <ActionButton
                label={t('chat.switchRole')}
                icon={<ArrowRightLeft />}
                onClick={() => void update({ role: message.role === 'them' ? 'me' : 'them' })}
              />
            )}
            <ActionButton label={t('chat.delete')} icon={<Trash2 />} onClick={() => setConfirmDelete(true)} />
          </Actions>
        </div>
      )}
      {confirm}
    </div>
  )
}

function PendingItem({ entry, conversation }: { entry: Pending; conversation: Conversation }) {
  const t = useT()
  const navigate = useNavigate()
  if (entry.error) {
    const providerIssue =
      entry.error.code.startsWith('provider_') || entry.error.code === 'vision_unsupported'
    return (
      <div className="my-2 flex animate-in justify-end">
        <div className="w-full max-w-[min(85vw,560px)] rounded-2xl border border-destructive/30 bg-destructive/5 p-3.5">
          <div className="flex items-start gap-2.5">
            <AlertCircle className="mt-0.5 size-4 shrink-0 text-destructive" />
            <div className="min-w-0 flex-1">
              <p className="text-sm font-medium">{errorText(t, entry.error.code, entry.error.message)}</p>
              {entry.error.detail && (
                <p className="mt-1 text-xs break-words text-muted-foreground">{entry.error.detail}</p>
              )}
              <div className="mt-2.5 flex flex-wrap gap-1.5">
                <Button size="xs" onClick={() => void conversation.retry(entry)}>
                  <RefreshCw />
                  {t('common.retry')}
                </Button>
                {providerIssue && (
                  <Button size="xs" variant="outline" onClick={() => navigate('/settings/models')}>
                    <Settings2 />
                    {t('errors.goSettings')}
                  </Button>
                )}
                <Button size="xs" variant="ghost" onClick={() => conversation.dismiss(entry.streamID)}>
                  {t('common.close')}
                </Button>
              </div>
            </div>
          </div>
        </div>
      </div>
    )
  }
  if (entry.mode === 'analyze') {
    return (
      <div className="my-2 flex animate-in items-center gap-2 rounded-2xl border bg-card px-4 py-3 text-sm text-muted-foreground">
        <Spinner /> {t('chat.thinking')}
      </div>
    )
  }
  const count = Math.max(entry.request.candidates ?? 1, entry.texts.length, 1)
  return (
    <div className="my-1 flex animate-in flex-col items-end gap-1.5">
      {Array.from({ length: count }, (_, index) => {
        const text = entry.finals[index] ?? entry.texts[index] ?? ''
        return (
          <div
            key={index}
            className="max-w-[min(85vw,560px)] rounded-2xl rounded-br-md bg-gradient-to-br from-[#ff7d6b] to-[#f0436b] px-3.5 py-2 text-[15px] leading-relaxed whitespace-pre-wrap text-white shadow-sm dark:from-[#e8655a] dark:to-[#c93a5c]"
          >
            {text ? (
              <>
                {text}
                {entry.finals[index] === undefined && <Typing />}
              </>
            ) : (
              <span className="inline-flex items-center gap-2 opacity-90">
                <Spinner /> {t('chat.thinking')}
              </span>
            )}
          </div>
        )
      })}
    </div>
  )
}

function Section({ title, children, tone }: { title: string; children: React.ReactNode; tone?: string }) {
  return (
    <div className="space-y-1">
      <div
        className={cn('text-[11px] font-semibold tracking-wide uppercase', tone ?? 'text-muted-foreground')}
      >
        {title}
      </div>
      <div className="text-[14px] leading-relaxed">{children}</div>
    </div>
  )
}

function AnalysisCard({
  message,
  onSuggestion,
}: {
  message: Message
  onSuggestion: (suggestion: string) => void
}) {
  const t = useT()
  const analysis = message.analysis!
  return (
    <div className="overflow-hidden rounded-2xl border bg-card shadow-soft">
      <div className="flex items-center gap-2 border-b bg-gradient-to-r from-accent/80 to-transparent px-4 py-2.5">
        <Brain className="size-4 text-primary" />
        <span className="text-sm font-semibold">{t('chat.analysis.title')}</span>
        {message.generation?.sourceText && (
          <span className="min-w-0 truncate text-xs text-muted-foreground">
            “{message.generation.sourceText}”
          </span>
        )}
      </div>
      <div className="grid gap-4 p-4 sm:grid-cols-2">
        <Section title={t('chat.analysis.emotion')}>{analysis.emotion}</Section>
        <Section title={t('chat.analysis.intent')}>{analysis.intent}</Section>
        {analysis.subtext && (
          <Section title={t('chat.analysis.subtext')}>
            <span className="text-foreground/90">{analysis.subtext}</span>
          </Section>
        )}
        {analysis.signals.length > 0 && (
          <Section title={t('chat.analysis.signals')}>
            <ul className="list-disc space-y-0.5 pl-4 text-[13px] text-muted-foreground">
              {analysis.signals.map((signal) => (
                <li key={signal}>{signal}</li>
              ))}
            </ul>
          </Section>
        )}
        {analysis.suggestions.length > 0 && (
          <div className="sm:col-span-2">
            <Section title={t('chat.analysis.suggestions')} tone="text-primary">
              <div className="mt-1 grid gap-2">
                {analysis.suggestions.map((suggestion) => (
                  <div
                    key={suggestion}
                    className="flex items-start justify-between gap-3 rounded-xl bg-muted/60 px-3 py-2"
                  >
                    <span className="text-[13.5px]">{suggestion}</span>
                    <Button
                      size="xs"
                      variant="outline"
                      className="shrink-0"
                      onClick={() => onSuggestion(suggestion)}
                    >
                      <MessageCircleReply />
                      <span className="hidden sm:inline">{t('chat.analysis.useSuggestion')}</span>
                    </Button>
                  </div>
                ))}
              </div>
            </Section>
          </div>
        )}
        {analysis.avoid.length > 0 && (
          <div className="sm:col-span-2">
            <Section title={t('chat.analysis.avoid')} tone="text-destructive">
              <ul className="list-disc space-y-0.5 pl-4 text-[13px] text-muted-foreground">
                {analysis.avoid.map((item) => (
                  <li key={item}>{item}</li>
                ))}
              </ul>
            </Section>
          </div>
        )}
      </div>
    </div>
  )
}
