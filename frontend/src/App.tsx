import { AlertTriangle } from 'lucide-react'
import { useEffect, useMemo } from 'react'
import { createBrowserRouter, Navigate, RouterProvider, useRouteError } from 'react-router'
import { Toaster } from 'sonner'
import { AppShell } from '@/components/layout/AppShell'
import { Button } from '@/components/ui/button'
import { TooltipProvider } from '@/components/ui/menu'
import { Logo, Spinner } from '@/components/ui/misc'
import { LoginPage } from '@/features/auth/LoginPage'
import { ChatHome, ChatPage } from '@/features/chat/ChatPage'
import { Onboarding } from '@/features/onboarding/Onboarding'
import { SettingsPage } from '@/features/settings/SettingsPage'
import { StylesPage } from '@/features/styles/StylesPage'
import { setUnauthorizedHandler } from '@/lib/api'
import { resolveLocale, useT } from '@/lib/i18n'
import { isDesktop } from '@/lib/platform'
import { useApp } from '@/stores/app'
import { useThemeEffect } from '@/stores/ui'

function RouteError() {
  const error = useRouteError()
  const message = error instanceof Error ? error.message : String(error)
  return <StartupError message={message} onRetry={() => window.location.assign('/chat')} />
}

function createRouter() {
  return createBrowserRouter([
    {
      path: '/',
      element: <AppShell />,
      errorElement: <RouteError />,
      children: [
        { index: true, element: <Navigate to="/chat" replace /> },
        { path: 'chat', element: <ChatHome /> },
        { path: 'chat/:contactId', element: <ChatPage /> },
        { path: 'styles', element: <StylesPage /> },
        { path: 'settings', element: <SettingsPage /> },
        { path: 'settings/:section', element: <SettingsPage /> },
      ],
    },
    { path: '/welcome', element: <Onboarding />, errorElement: <RouteError /> },
    { path: '*', element: <Navigate to="/chat" replace /> },
  ])
}

function Splash() {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-4">
      <Logo size={56} className="animate-pulse" />
      <Spinner className="text-muted-foreground" />
    </div>
  )
}

function StartupError({ message, onRetry }: { message?: string; onRetry: () => void }) {
  const t = useT()
  return (
    <div className="flex h-full flex-col items-center justify-center gap-4 p-6 text-center">
      <div className="flex size-12 items-center justify-center rounded-2xl bg-destructive/10 text-destructive">
        <AlertTriangle />
      </div>
      <div>
        <p className="font-medium">{t('errors.internal')}</p>
        <p className="mt-1 max-w-md text-sm text-muted-foreground">{message}</p>
      </div>
      <Button onClick={onRetry}>{t('common.retry')}</Button>
    </div>
  )
}

export function App() {
  const status = useApp((s) => s.status)
  const error = useApp((s) => s.error)
  const init = useApp((s) => s.init)
  const theme = useApp((s) => s.boot?.settings.theme)
  const language = useApp((s) => s.boot?.settings.language)
  const requireLogin = useApp((s) => s.requireLogin)
  const router = useMemo(createRouter, [])

  useThemeEffect(theme)

  useEffect(() => {
    setUnauthorizedHandler(requireLogin)
    void init()
  }, [init, requireLogin])

  useEffect(() => {
    document.documentElement.lang = resolveLocale(language)
  }, [language])

  useEffect(() => {
    if (status === 'ready' && !isDesktop() && 'serviceWorker' in navigator && import.meta.env.PROD) {
      navigator.serviceWorker.register('/sw.js').catch(() => {})
    }
  }, [status])

  let content: React.ReactNode
  switch (status) {
    case 'loading':
      content = <Splash />
      break
    case 'login':
      content = <LoginPage />
      break
    case 'error':
      content = <StartupError message={error} onRetry={() => void init()} />
      break
    default:
      content = <RouterProvider router={router} />
  }

  return (
    <TooltipProvider>
      {content}
      <Toaster
        position="top-center"
        richColors
        closeButton
        theme={theme === 'dark' ? 'dark' : theme === 'light' ? 'light' : 'system'}
      />
    </TooltipProvider>
  )
}
