import { LockKeyhole } from 'lucide-react'
import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Field, Input } from '@/components/ui/input'
import { Card, Logo } from '@/components/ui/misc'
import { api, toApiError } from '@/lib/api'
import { errorText, useT } from '@/lib/i18n'
import { useApp } from '@/stores/app'

export function LoginPage() {
  const t = useT()
  const init = useApp((s) => s.init)
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError(undefined)
    try {
      await api.login(password)
      await init()
    } catch (err) {
      const apiError = toApiError(err)
      setError(
        apiError.code === 'unauthenticated'
          ? apiError.message
          : errorText(t, apiError.code, apiError.message),
      )
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex min-h-full items-center justify-center bg-[radial-gradient(ellipse_at_top,color-mix(in_oklch,var(--color-primary)_14%,transparent),transparent_60%)] p-4">
      <Card className="w-full max-w-sm animate-in p-7 shadow-pop">
        <div className="mb-6 flex flex-col items-center gap-3 text-center">
          <Logo size={52} />
          <div>
            <h1 className="text-xl font-semibold tracking-tight">{t('auth.title')}</h1>
            <p className="mt-1 text-[13px] text-muted-foreground">{t('auth.desc')}</p>
          </div>
        </div>
        <form onSubmit={submit} className="space-y-4">
          <Field label={t('auth.password')} error={error}>
            <Input
              type="password"
              autoFocus
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          <Button type="submit" className="w-full" disabled={busy || !password}>
            <LockKeyhole />
            {busy ? t('auth.signingIn') : t('auth.signIn')}
          </Button>
        </form>
        <p className="mt-5 text-center text-xs leading-relaxed text-muted-foreground">{t('auth.hint')}</p>
      </Card>
    </div>
  )
}
