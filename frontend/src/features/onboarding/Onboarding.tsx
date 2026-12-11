import { ArrowLeft, Brain, Check, Lock, Palette, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { Navigate, useNavigate } from 'react-router'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/controls'
import { Card, Logo } from '@/components/ui/misc'
import { PresetGallery, ProviderForm } from '@/features/settings/ProviderEditor'
import { ProfileForm } from '@/features/settings/sections'
import { resolveLocale, useT } from '@/lib/i18n'
import type { Preset } from '@/lib/types'
import { cn } from '@/lib/utils'
import { useApp } from '@/stores/app'

type Step = 'welcome' | 'model' | 'profile'

export function Onboarding() {
  const t = useT()
  const navigate = useNavigate()
  const boot = useApp((s) => s.boot)
  const updateSettings = useApp((s) => s.updateSettings)
  const [step, setStep] = useState<Step>('welcome')
  const [preset, setPreset] = useState<Preset>()

  if (!boot) return null
  if (boot.settings.onboarded && step === 'welcome') return <Navigate to="/chat" replace />

  const finish = async () => {
    await updateSettings({ onboarded: true })
    navigate('/chat', { replace: true })
  }

  const steps: Step[] = ['welcome', 'model', 'profile']
  const features = [
    { icon: <Sparkles />, text: t('onboarding.features.modes') },
    { icon: <Palette />, text: t('onboarding.features.styles') },
    { icon: <Lock />, text: t('onboarding.features.privacy') },
    { icon: <Brain />, text: t('onboarding.features.learning') },
  ]

  return (
    <div className="relative flex min-h-full items-start justify-center overflow-y-auto bg-[radial-gradient(ellipse_at_top,color-mix(in_oklch,var(--color-primary)_14%,transparent),transparent_60%)] px-4 py-10 md:items-center">
      <div className="w-full max-w-xl">
        <div className="mb-6 flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <Logo size={32} />
            <span className="font-semibold tracking-tight">
              {t('app.name')} · {t('app.localName')}
            </span>
          </div>
          <Segmented
            size="sm"
            value={resolveLocale(boot.settings.language)}
            onValueChange={(language) => void updateSettings({ language })}
            options={[
              { value: 'zh-CN', label: '中文' },
              { value: 'en', label: 'EN' },
            ]}
          />
        </div>
        <div className="mb-4 flex gap-1.5">
          {steps.map((s, index) => (
            <div
              key={s}
              className={cn(
                'h-1 flex-1 rounded-full bg-muted transition-colors',
                steps.indexOf(step) >= index && 'bg-primary',
              )}
            />
          ))}
        </div>

        {step === 'welcome' && (
          <Card className="animate-in p-6 shadow-pop md:p-8">
            <h1 className="text-2xl font-semibold tracking-tight md:text-3xl">{t('onboarding.welcome')}</h1>
            <p className="mt-2 text-[15px] leading-relaxed text-muted-foreground">
              {t('onboarding.subtitle')}
            </p>
            <ul className="mt-6 grid gap-3 sm:grid-cols-2">
              {features.map((feature) => (
                <li
                  key={feature.text}
                  className="flex items-start gap-3 rounded-xl bg-muted/60 p-3 text-[13.5px]"
                >
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent text-primary [&_svg]:size-4">
                    {feature.icon}
                  </span>
                  {feature.text}
                </li>
              ))}
            </ul>
            <Button
              size="lg"
              variant="brand"
              className="mt-8 w-full"
              onClick={() => setStep(boot.providers.length ? 'profile' : 'model')}
            >
              {t('onboarding.start')}
            </Button>
          </Card>
        )}

        {step === 'model' && (
          <Card className="animate-in p-6 shadow-pop md:p-8">
            <button
              type="button"
              onClick={() => (preset ? setPreset(undefined) : setStep('welcome'))}
              className="mb-3 flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
            >
              <ArrowLeft className="size-3.5" />
              {t('common.back')}
            </button>
            <h2 className="text-xl font-semibold tracking-tight">
              {preset
                ? t('settings.models.addTitle', {
                    name: preset.id === 'custom' ? t('settings.models.customName') : preset.name,
                  })
                : t('onboarding.stepModel')}
            </h2>
            <p className="mt-1 mb-5 text-[13.5px] text-muted-foreground">{t('onboarding.stepModelDesc')}</p>
            {preset ? (
              <ProviderForm
                preset={preset}
                submitLabel={t('onboarding.saveAndContinue')}
                onSaved={() => setStep('profile')}
              />
            ) : (
              <PresetGallery presets={boot.presets} onPick={setPreset} />
            )}
            {!preset && (
              <div className="mt-6 text-center">
                <Button variant="link" size="sm" onClick={finish}>
                  {t('onboarding.later')}
                </Button>
              </div>
            )}
          </Card>
        )}

        {step === 'profile' && (
          <Card className="animate-in p-6 shadow-pop md:p-8">
            <div className="mb-1 flex items-center gap-2 text-sm text-success">
              <Check className="size-4" />
              {boot.providers[0]?.name}
            </div>
            <h2 className="text-xl font-semibold tracking-tight">{t('onboarding.stepProfile')}</h2>
            <p className="mt-1 mb-5 text-[13.5px] text-muted-foreground">{t('onboarding.stepProfileDesc')}</p>
            <ProfileForm submitLabel={t('onboarding.finish')} onSaved={finish} />
            <div className="mt-2 text-center">
              <Button variant="link" size="sm" onClick={finish}>
                {t('common.skip')}
              </Button>
            </div>
          </Card>
        )}
      </div>
    </div>
  )
}
