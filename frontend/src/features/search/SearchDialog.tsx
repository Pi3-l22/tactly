import { Search, Zap } from 'lucide-react'
import { Dialog as DialogPrimitive } from 'radix-ui'
import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router'
import { Avatar, Spinner } from '@/components/ui/misc'
import { api } from '@/lib/api'
import { useLocale, useT } from '@/lib/i18n'
import { QUICK_CHAT_ID, type SearchResult } from '@/lib/types'
import { shortTime } from '@/lib/utils'
import { useApp } from '@/stores/app'
import { useUI } from '@/stores/ui'

function highlight(text: string, query: string) {
  const index = text.toLowerCase().indexOf(query.toLowerCase())
  if (!query || index < 0) return text
  const start = Math.max(0, index - 24)
  return (
    <>
      {start > 0 && '…'}
      {text.slice(start, index)}
      <mark className="rounded bg-primary/20 px-0.5 text-foreground">
        {text.slice(index, index + query.length)}
      </mark>
      {text.slice(index + query.length)}
    </>
  )
}

export function SearchDialog() {
  const t = useT()
  const locale = useLocale()
  const navigate = useNavigate()
  const open = useUI((s) => s.searchOpen)
  const setOpen = useUI((s) => s.setSearchOpen)
  const contacts = useApp((s) => s.boot?.contacts ?? [])
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<SearchResult[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!open) {
      setQuery('')
      setResults([])
    }
  }, [open])

  useEffect(() => {
    const value = query.trim()
    if (!value) {
      setResults([])
      return
    }
    setLoading(true)
    const timer = setTimeout(() => {
      api
        .search(value)
        .then(setResults)
        .catch(() => setResults([]))
        .finally(() => setLoading(false))
    }, 180)
    return () => clearTimeout(timer)
  }, [query])

  const matchedContacts = useMemo(() => {
    const value = query.trim().toLowerCase()
    if (!value) return []
    return contacts
      .filter((c) => c.name.toLowerCase().includes(value) || c.notes.toLowerCase().includes(value))
      .slice(0, 6)
  }, [contacts, query])

  const go = (contactID: string) => {
    setOpen(false)
    navigate(`/chat/${contactID || QUICK_CHAT_ID}`)
  }

  return (
    <DialogPrimitive.Root open={open} onOpenChange={setOpen}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/30 backdrop-blur-[2px]" />
        <DialogPrimitive.Content className="fixed top-[12vh] left-1/2 z-50 w-[calc(100vw-1.5rem)] max-w-xl -translate-x-1/2 animate-in overflow-hidden rounded-2xl border bg-popover shadow-pop outline-none">
          <DialogPrimitive.Title className="sr-only">{t('nav.search')}</DialogPrimitive.Title>
          <DialogPrimitive.Description className="sr-only">{t('search.hint')}</DialogPrimitive.Description>
          <div className="flex items-center gap-2.5 border-b px-4">
            <Search className="size-4 text-muted-foreground" />
            <input
              autoFocus
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t('search.placeholder')}
              className="h-12 flex-1 bg-transparent text-[15px] outline-none placeholder:text-muted-foreground"
            />
            {loading && <Spinner className="text-muted-foreground" />}
          </div>
          <div className="max-h-[60vh] overflow-y-auto p-2 scrollbar-thin">
            {!query.trim() && (
              <p className="px-3 py-8 text-center text-sm text-muted-foreground">{t('search.hint')}</p>
            )}
            {matchedContacts.length > 0 && (
              <div className="mb-2">
                <div className="px-2 py-1 text-[11px] font-semibold text-muted-foreground uppercase">
                  {t('search.contacts')}
                </div>
                {matchedContacts.map((contact) => (
                  <button
                    key={contact.id}
                    type="button"
                    onClick={() => go(contact.id)}
                    className="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left hover:bg-muted"
                  >
                    <Avatar name={contact.name} id={contact.id} color={contact.color} size={30} />
                    <span className="text-sm font-medium">{contact.name}</span>
                  </button>
                ))}
              </div>
            )}
            {results.length > 0 && (
              <div>
                <div className="px-2 py-1 text-[11px] font-semibold text-muted-foreground uppercase">
                  {t('search.messages')}
                </div>
                {results.map(({ message, contactName }) => (
                  <button
                    key={message.id}
                    type="button"
                    onClick={() => go(message.contactID)}
                    className="flex w-full items-start gap-3 rounded-lg px-2 py-2 text-left hover:bg-muted"
                  >
                    {message.contactID ? (
                      <Avatar name={contactName} id={message.contactID} size={30} />
                    ) : (
                      <Avatar
                        name=""
                        id="quick"
                        color="#f97316"
                        size={30}
                        icon={<Zap className="size-3.5" />}
                      />
                    )}
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2 text-xs text-muted-foreground">
                        <span className="font-medium text-foreground">
                          {contactName || t('chat.quickChat')}
                        </span>
                        <span>{shortTime(message.createdAt, locale, t)}</span>
                      </div>
                      <p className="line-clamp-2 text-[13px]">{highlight(message.content, query.trim())}</p>
                    </div>
                  </button>
                ))}
              </div>
            )}
            {query.trim() && !loading && results.length === 0 && matchedContacts.length === 0 && (
              <p className="px-3 py-8 text-center text-sm text-muted-foreground">{t('search.noResults')}</p>
            )}
          </div>
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
