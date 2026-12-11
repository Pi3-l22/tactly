import { Pin, Zap } from 'lucide-react'
import { useMemo } from 'react'
import { NavLink } from 'react-router'
import { Avatar, Badge } from '@/components/ui/misc'
import { useLocale, useT } from '@/lib/i18n'
import { type Contact, QUICK_CHAT_ID } from '@/lib/types'
import { cn, shortTime } from '@/lib/utils'
import { useApp } from '@/stores/app'

export function relationshipLabel(
  t: ReturnType<typeof useT>,
  contact: Pick<Contact, 'relationship' | 'customRelationship'>,
) {
  if (contact.relationship === 'custom' && contact.customRelationship) return contact.customRelationship
  return t(`contacts.relationships.${contact.relationship}`)
}

function sortContacts(contacts: Contact[]) {
  return [...contacts].sort((a, b) => {
    if (a.pinned !== b.pinned) return a.pinned ? -1 : 1
    const at = a.lastMessageAt ?? a.updatedAt ?? ''
    const bt = b.lastMessageAt ?? b.updatedAt ?? ''
    return bt.localeCompare(at)
  })
}

interface ItemProps {
  to: string
  avatar: React.ReactNode
  title: string
  badge?: React.ReactNode
  preview?: string
  time?: string
  pinned?: boolean
  large?: boolean
}

function Item({ to, avatar, title, badge, preview, time, pinned, large }: ItemProps) {
  return (
    <NavLink
      to={to}
      className={({ isActive }) =>
        cn(
          'group flex items-center gap-3 rounded-xl px-2.5 transition-colors',
          large ? 'py-3' : 'py-2.5',
          isActive ? 'bg-accent/70 dark:bg-accent/50' : 'hover:bg-muted',
        )
      }
    >
      {avatar}
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5">
          <span className="truncate text-[14px] font-medium">{title}</span>
          {badge}
          {pinned && <Pin className="size-3 shrink-0 text-muted-foreground" />}
          <span className="ml-auto shrink-0 text-[11px] text-muted-foreground">{time}</span>
        </div>
        <p className="mt-0.5 truncate text-[12.5px] text-muted-foreground">{preview || ' '}</p>
      </div>
    </NavLink>
  )
}

export function ConversationList({ large }: { large?: boolean }) {
  const t = useT()
  const locale = useLocale()
  const contacts = useApp((s) => s.boot?.contacts ?? [])
  const quick = useApp((s) => s.boot?.quick)
  const sorted = useMemo(() => sortContacts(contacts), [contacts])
  const size = large ? 46 : 40

  return (
    <div className="flex flex-col gap-0.5">
      <Item
        to={`/chat/${QUICK_CHAT_ID}`}
        large={large}
        avatar={
          <Avatar name="" id="quick" size={size} icon={<Zap className="size-[45%]" />} color="#f97316" />
        }
        title={t('chat.quickChat')}
        preview={quick?.lastMessage || t('chat.quickChatDesc')}
        time={shortTime(quick?.lastMessageAt, locale, t)}
      />
      {sorted.map((contact) => (
        <Item
          key={contact.id}
          to={`/chat/${contact.id}`}
          large={large}
          avatar={<Avatar name={contact.name} id={contact.id} color={contact.color} size={size} />}
          title={contact.name}
          badge={<Badge>{relationshipLabel(t, contact)}</Badge>}
          preview={contact.lastMessage}
          time={shortTime(contact.lastMessageAt, locale, t)}
          pinned={contact.pinned}
        />
      ))}
    </div>
  )
}
