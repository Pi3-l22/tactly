import {
  Brain,
  ChevronLeft,
  Eraser,
  Image as ImageIcon,
  MessageCircleReply,
  MoreHorizontal,
  Pin,
  PinOff,
  Search,
  Sparkles,
  Trash2,
  UserPen,
  UserPlus,
  Wand2,
  Zap,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Tooltip,
} from '@/components/ui/menu'
import { Avatar, Badge, Logo } from '@/components/ui/misc'
import { ConversationList, relationshipLabel } from '@/features/contacts/ConversationList'
import { api } from '@/lib/api'
import { useT } from '@/lib/i18n'
import { type Mode, QUICK_CHAT_ID } from '@/lib/types'
import { useApp, useBoot } from '@/stores/app'
import { useIsMobile, useUI } from '@/stores/ui'
import { Composer, type ComposerState } from './Composer'
import { RecordDialog, ScreenshotImportDialog } from './ImportDialogs'
import { MessageList } from './MessageList'
import { useConversation } from './useConversation'

/** /chat — mobile shows the conversation list; desktop opens quick chat. */
export function ChatHome() {
  const t = useT()
  const mobile = useIsMobile()
  const openEditor = useUI((s) => s.openContactEditor)
  const setSearchOpen = useUI((s) => s.setSearchOpen)
  if (!mobile) return <Navigate to={`/chat/${QUICK_CHAT_ID}`} replace />
  return (
    <div className="flex h-full flex-col">
      <header className="flex items-center gap-2.5 px-4 pt-[max(env(safe-area-inset-top),12px)] pb-2">
        <Logo size={28} />
        <h1 className="flex-1 text-lg font-semibold tracking-tight">{t('nav.conversations')}</h1>
        <Button
          variant="subtle"
          size="icon-sm"
          onClick={() => setSearchOpen(true)}
          aria-label={t('nav.search')}
        >
          <Search />
        </Button>
        <Button variant="subtle" size="icon-sm" onClick={() => openEditor()} aria-label={t('nav.newContact')}>
          <UserPlus />
        </Button>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-4">
        <ConversationList large />
      </div>
    </div>
  )
}

const composerKey = (id: string) => `tactly:composer:${id}`

function loadComposer(id: string, fallback: ComposerState): ComposerState {
  try {
    const raw = localStorage.getItem(composerKey(id))
    if (raw) return { ...fallback, ...(JSON.parse(raw) as Partial<ComposerState>) }
  } catch {
    // ignore corrupt state
  }
  return fallback
}

function EmptyConversation({
  name,
  quick,
  onPick,
}: {
  name: string
  quick: boolean
  onPick: (mode: Mode) => void
}) {
  const t = useT()
  const tips: {
    mode: Mode
    icon: React.ReactNode
    key: 'chat.tipReply' | 'chat.tipPolish' | 'chat.tipOpener' | 'chat.tipAnalyze'
  }[] = [
    { mode: 'reply', icon: <MessageCircleReply />, key: 'chat.tipReply' },
    { mode: 'polish', icon: <Wand2 />, key: 'chat.tipPolish' },
    { mode: 'opener', icon: <Sparkles />, key: 'chat.tipOpener' },
    { mode: 'analyze', icon: <Brain />, key: 'chat.tipAnalyze' },
  ]
  return (
    <div className="flex flex-col items-center gap-6 px-2 py-10 text-center md:py-16">
      <Logo size={56} className="drop-shadow-sm" />
      <div className="space-y-2">
        <h2 className="text-xl font-semibold tracking-tight text-balance">
          {quick ? t('chat.emptyQuickTitle') : t('chat.emptyTitle', { name })}
        </h2>
        <p className="mx-auto max-w-md text-sm leading-relaxed text-muted-foreground">
          {t('chat.emptyDesc')}
        </p>
      </div>
      <div className="grid w-full max-w-lg gap-2 sm:grid-cols-2">
        {tips.map((tip) => (
          <button
            key={tip.mode}
            type="button"
            onClick={() => onPick(tip.mode)}
            className="flex items-center gap-3 rounded-xl border bg-card px-3.5 py-3 text-left text-[13px] transition-all hover:-translate-y-0.5 hover:border-primary/40 hover:shadow-soft [&_svg]:size-4 [&_svg]:text-primary"
          >
            <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent">
              {tip.icon}
            </span>
            {t(tip.key)}
          </button>
        ))}
      </div>
    </div>
  )
}

export function ChatPage() {
  const { contactId = QUICK_CHAT_ID } = useParams()
  const boot = useBoot()
  const contact = boot.contacts.find((c) => c.id === contactId)
  if (contactId !== QUICK_CHAT_ID && !contact) return <Navigate to={`/chat/${QUICK_CHAT_ID}`} replace />
  return <Conversation key={contactId} contactID={contactId} />
}

function Conversation({ contactID }: { contactID: string }) {
  const t = useT()
  const navigate = useNavigate()
  const mobile = useIsMobile()
  const boot = useBoot()
  const upsertContact = useApp((s) => s.upsertContact)
  const removeContact = useApp((s) => s.removeContact)
  const openEditor = useUI((s) => s.openContactEditor)
  const quick = contactID === QUICK_CHAT_ID
  const contact = boot.contacts.find((c) => c.id === contactID)
  const conversation = useConversation(contactID)
  const { settings } = boot

  const fallback = useMemo<ComposerState>(
    () => ({
      mode: settings.defaults.mode,
      styleID: contact?.defaultStyleID || settings.defaults.styleID,
      length: settings.defaults.length,
      customMin: settings.defaults.customMin,
      customMax: settings.defaults.customMax,
      candidates: settings.defaults.candidates,
    }),
    [settings.defaults, contact?.defaultStyleID],
  )
  const [composer, setComposer] = useState<ComposerState>(() => loadComposer(contactID, fallback))
  const [screenshotOpen, setScreenshotOpen] = useState(false)
  const [pastedFiles, setPastedFiles] = useState<File[]>()
  const [recordOpen, setRecordOpen] = useState(false)
  const [confirmClear, setConfirmClear] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  useEffect(() => {
    if (!boot.styles.some((s) => s.id === composer.styleID))
      setComposer((c) => ({ ...c, styleID: settings.defaults.styleID }))
  }, [boot.styles, composer.styleID, settings.defaults.styleID])

  useEffect(() => {
    localStorage.setItem(composerKey(contactID), JSON.stringify(composer))
  }, [composer, contactID])

  const name = quick ? t('chat.quickChat') : (contact?.name ?? '')
  const noProvider = boot.providers.length === 0
  const running = conversation.pending.filter((p) => !p.error)

  const togglePin = async () => {
    if (!contact) return
    upsertContact(await api.saveContact({ ...contact, pinned: !contact.pinned }))
  }

  return (
    <div className="flex h-full flex-col">
      <header className="flex shrink-0 items-center gap-2 border-b bg-background/80 px-2 py-2 pt-[max(env(safe-area-inset-top),8px)] backdrop-blur md:px-4 [-webkit-app-region:drag]">
        {mobile && (
          <Button variant="subtle" size="icon-sm" asChild className="[-webkit-app-region:no-drag]">
            <Link to="/chat" aria-label={t('common.back')}>
              <ChevronLeft />
            </Link>
          </Button>
        )}
        <button
          type="button"
          disabled={quick}
          onClick={() => contact && openEditor(contact)}
          className="flex min-w-0 items-center gap-2.5 rounded-xl px-1.5 py-1 text-left transition-colors enabled:hover:bg-muted [-webkit-app-region:no-drag]"
        >
          {quick ? (
            <Avatar name="" id="quick" color="#f97316" size={34} icon={<Zap className="size-4" />} />
          ) : (
            <Avatar name={name} id={contactID} color={contact?.color} size={34} />
          )}
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <span className="truncate text-[15px] font-semibold">{name}</span>
              {contact && <Badge>{relationshipLabel(t, contact)}</Badge>}
            </div>
            <p className="truncate text-xs text-muted-foreground">
              {quick
                ? t('chat.quickChatDesc')
                : t(`contacts.initiatives.${contact?.initiative ?? 'natural'}.desc`)}
            </p>
          </div>
        </button>
        <div className="ml-auto flex items-center gap-0.5 [-webkit-app-region:no-drag]">
          {!quick && contact && (
            <Tooltip content={t('contacts.edit')}>
              <Button
                variant="subtle"
                size="icon-sm"
                onClick={() => openEditor(contact)}
                aria-label={t('contacts.edit')}
              >
                <UserPen />
              </Button>
            </Tooltip>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="subtle" size="icon-sm" aria-label={t('common.more')}>
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem onSelect={() => setScreenshotOpen(true)}>
                <ImageIcon />
                {t('chat.importScreenshot')}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => setRecordOpen(true)}>
                <MessageCircleReply className="-scale-x-100" />
                {t('chat.recordMessage')}
              </DropdownMenuItem>
              {contact && (
                <DropdownMenuItem onSelect={togglePin}>
                  {contact.pinned ? <PinOff /> : <Pin />}
                  {contact.pinned ? t('contacts.unpin') : t('contacts.pin')}
                </DropdownMenuItem>
              )}
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={() => setConfirmClear(true)} destructive>
                <Eraser />
                {t('chat.clearHistory')}
              </DropdownMenuItem>
              {contact && (
                <DropdownMenuItem onSelect={() => setConfirmDelete(true)} destructive>
                  <Trash2 />
                  {t('contacts.delete')}
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </header>

      {noProvider && (
        <div className="mx-auto mt-3 flex w-[calc(100%-1.5rem)] max-w-3xl items-center gap-3 rounded-xl border border-warning/40 bg-warning/10 px-4 py-2.5 text-sm">
          <Sparkles className="size-4 shrink-0 text-warning" />
          <div className="min-w-0 flex-1">
            <p className="font-medium">{t('chat.noProviderTitle')}</p>
            <p className="text-xs text-muted-foreground">{t('chat.noProviderDesc')}</p>
          </div>
          <Button size="sm" onClick={() => navigate('/settings/models')}>
            {t('chat.noProviderAction')}
          </Button>
        </div>
      )}

      <div className="min-h-0 flex-1">
        <MessageList
          conversation={conversation}
          contact={contact}
          styles={boot.styles}
          composerDefaults={{
            styleID: composer.styleID,
            length: composer.length,
            customMin: composer.customMin,
            customMax: composer.customMax,
            candidates: composer.candidates,
          }}
          empty={
            <EmptyConversation
              name={name}
              quick={quick}
              onPick={(mode) => setComposer((c) => ({ ...c, mode }))}
            />
          }
        />
      </div>

      <Composer
        state={composer}
        onStateChange={setComposer}
        styles={boot.styles}
        busy={running.length > 0}
        sendShortcut={settings.sendShortcut}
        compact={mobile}
        onSend={(options) => void conversation.send(options)}
        onStop={() => {
          for (const entry of running) conversation.cancel(entry.streamID)
        }}
        onPasteImages={(files) => {
          setPastedFiles(files)
          setScreenshotOpen(true)
        }}
        onImportScreenshot={() => {
          setPastedFiles(undefined)
          setScreenshotOpen(true)
        }}
        onRecord={() => setRecordOpen(true)}
      />

      <ScreenshotImportDialog
        open={screenshotOpen}
        onOpenChange={setScreenshotOpen}
        contactID={contactID}
        initialFiles={pastedFiles}
        onImported={conversation.appendMessages}
      />
      <RecordDialog
        open={recordOpen}
        onOpenChange={setRecordOpen}
        contactID={contactID}
        onAdded={conversation.appendMessages}
      />
      <ConfirmDialog
        open={confirmClear}
        onOpenChange={setConfirmClear}
        title={t('chat.clearConfirmTitle')}
        description={t('chat.clearConfirm', { name })}
        confirmLabel={t('chat.clearHistory')}
        destructive
        onConfirm={async () => {
          await api.clearMessages(contactID)
          conversation.clear()
          void useApp.getState().refreshQuick()
          toast.success(t('chat.cleared'))
        }}
      />
      {contact && (
        <ConfirmDialog
          open={confirmDelete}
          onOpenChange={setConfirmDelete}
          title={t('contacts.deleteTitle', { name: contact.name })}
          description={t('contacts.deleteConfirm')}
          confirmLabel={t('common.delete')}
          destructive
          onConfirm={async () => {
            await api.deleteContact(contact.id)
            removeContact(contact.id)
            localStorage.removeItem(composerKey(contact.id))
            navigate(mobile ? '/chat' : `/chat/${QUICK_CHAT_ID}`, { replace: true })
            toast.success(t('common.deleted'))
          }}
        />
      )}
    </div>
  )
}
