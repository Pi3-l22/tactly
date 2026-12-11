import { MessagesSquare, Palette, Search, Settings, UserPlus } from 'lucide-react'
import { useEffect } from 'react'
import { matchPath, Navigate, NavLink, Outlet, useLocation } from 'react-router'
import { Button } from '@/components/ui/button'
import { Tooltip } from '@/components/ui/menu'
import { Kbd, Logo } from '@/components/ui/misc'
import { ContactEditor } from '@/features/contacts/ContactEditor'
import { ConversationList } from '@/features/contacts/ConversationList'
import { SearchDialog } from '@/features/search/SearchDialog'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import { useApp } from '@/stores/app'
import { useIsMobile, useUI } from '@/stores/ui'

const NAV = [
  { to: '/chat', icon: MessagesSquare, key: 'nav.chat' },
  { to: '/styles', icon: Palette, key: 'nav.styles' },
  { to: '/settings', icon: Settings, key: 'nav.settings' },
] as const

function NavItems({ vertical }: { vertical?: boolean }) {
  const t = useT()
  return (
    <>
      {NAV.map(({ to, icon: Icon, key }) => (
        <NavLink
          key={to}
          to={to}
          className={({ isActive }) =>
            cn(
              'flex items-center justify-center gap-1.5 rounded-xl font-medium text-muted-foreground transition-colors hover:text-foreground',
              vertical ? 'flex-1 flex-col py-1.5 text-[11px]' : 'h-9 flex-1 text-[13px] hover:bg-muted',
              isActive &&
                (vertical
                  ? 'text-primary hover:text-primary'
                  : 'bg-card text-foreground shadow-sm hover:bg-card'),
            )
          }
        >
          <Icon className={vertical ? 'size-5' : 'size-4'} />
          {t(key)}
        </NavLink>
      ))}
    </>
  )
}

function Sidebar() {
  const t = useT()
  const openEditor = useUI((s) => s.openContactEditor)
  const setSearchOpen = useUI((s) => s.setSearchOpen)
  return (
    <aside className="flex h-full w-[296px] shrink-0 flex-col border-r bg-sidebar">
      <div className="flex items-center gap-2.5 px-4 pt-4 pb-3 [-webkit-app-region:drag]">
        <Logo size={30} />
        <div className="min-w-0 flex-1 leading-tight">
          <div className="text-[15px] font-semibold tracking-tight">{t('app.name')}</div>
          <div className="truncate text-[11px] text-muted-foreground">{t('app.tagline')}</div>
        </div>
        <Tooltip content={t('nav.newContact')}>
          <Button
            variant="subtle"
            size="icon-sm"
            onClick={() => openEditor()}
            className="[-webkit-app-region:no-drag]"
            aria-label={t('nav.newContact')}
          >
            <UserPlus />
          </Button>
        </Tooltip>
      </div>
      <div className="px-3 pb-2">
        <button
          type="button"
          onClick={() => setSearchOpen(true)}
          className="flex h-9 w-full items-center gap-2 rounded-lg border bg-card px-3 text-[13px] text-muted-foreground transition-colors hover:border-input hover:text-foreground"
        >
          <Search className="size-4" />
          <span className="flex-1 text-left">{t('nav.search')}</span>
          <Kbd>Ctrl K</Kbd>
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2 scrollbar-thin">
        <ConversationList />
      </div>
      <nav className="flex gap-1 border-t p-2">
        <div className="flex w-full gap-1 rounded-xl bg-muted p-1">
          <NavItems />
        </div>
      </nav>
    </aside>
  )
}

function MobileTabBar() {
  return (
    <nav className="safe-bottom flex shrink-0 border-t bg-card/95 px-2 pt-1 backdrop-blur">
      <NavItems vertical />
    </nav>
  )
}

export function AppShell() {
  const location = useLocation()
  const mobile = useIsMobile()
  const onboarded = useApp((s) => s.boot?.settings.onboarded)
  const providers = useApp((s) => s.boot?.providers.length ?? 0)
  const setSearchOpen = useUI((s) => s.setSearchOpen)

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setSearchOpen(true)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [setSearchOpen])

  if (!onboarded && providers === 0) {
    return <Navigate to="/welcome" replace />
  }

  const inConversation = Boolean(matchPath('/chat/:contactId', location.pathname))

  return (
    <div className="flex h-full overflow-hidden">
      {!mobile && <Sidebar />}
      <main className="flex min-w-0 flex-1 flex-col">
        <div className="min-h-0 flex-1">
          <Outlet />
        </div>
        {mobile && !inConversation && <MobileTabBar />}
      </main>
      <ContactEditor />
      <SearchDialog />
    </div>
  )
}
