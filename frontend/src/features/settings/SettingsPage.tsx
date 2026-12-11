import {
  ChevronLeft,
  ChevronRight,
  Cpu,
  Database,
  GraduationCap,
  Info,
  SlidersHorizontal,
  Sparkles,
  UserRound,
} from 'lucide-react'
import { Link, Navigate, useParams } from 'react-router'
import { Button } from '@/components/ui/button'
import { type MessageKey, useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import { useIsMobile } from '@/stores/ui'
import {
  AboutSection,
  DataSection,
  GeneralSection,
  GenerationSection,
  LearningSection,
  ModelsSection,
  ProfileSection,
} from './sections'

const SECTIONS = [
  { id: 'models', icon: Cpu, Component: ModelsSection },
  { id: 'general', icon: SlidersHorizontal, Component: GeneralSection },
  { id: 'generation', icon: Sparkles, Component: GenerationSection },
  { id: 'profile', icon: UserRound, Component: ProfileSection },
  { id: 'learning', icon: GraduationCap, Component: LearningSection },
  { id: 'data', icon: Database, Component: DataSection },
  { id: 'about', icon: Info, Component: AboutSection },
] as const

type SectionID = (typeof SECTIONS)[number]['id']

export function SettingsPage() {
  const t = useT()
  const mobile = useIsMobile()
  const { section } = useParams()
  const current = SECTIONS.find((s) => s.id === section)

  if (section && !current) return <Navigate to="/settings" replace />
  if (!mobile && !current) return <Navigate to="/settings/models" replace />

  const nav = (
    <nav className="flex flex-col gap-0.5">
      {SECTIONS.map(({ id, icon: Icon }) => (
        <Link
          key={id}
          to={`/settings/${id}`}
          className={cn(
            'flex items-center gap-3 rounded-xl px-3 py-2.5 text-[14px] transition-colors',
            current?.id === id
              ? 'bg-accent/70 font-medium text-foreground'
              : 'text-muted-foreground hover:bg-muted hover:text-foreground',
            mobile && 'bg-card py-3.5 text-foreground',
          )}
        >
          <Icon className="size-4.5" />
          <span className="flex-1">{t(`settings.sections.${id as SectionID}` as MessageKey)}</span>
          {mobile && <ChevronRight className="size-4 text-muted-foreground" />}
        </Link>
      ))}
    </nav>
  )

  if (mobile && !current) {
    return (
      <div className="h-full overflow-y-auto px-4 pt-[max(env(safe-area-inset-top),16px)] pb-6">
        <h1 className="mb-4 text-xl font-semibold tracking-tight">{t('settings.title')}</h1>
        {nav}
      </div>
    )
  }

  const Section = current!.Component
  return (
    <div className="flex h-full">
      {!mobile && (
        <aside className="w-56 shrink-0 overflow-y-auto border-r px-3 py-6">
          <h1 className="mb-4 px-3 text-lg font-semibold tracking-tight">{t('settings.title')}</h1>
          {nav}
        </aside>
      )}
      <div className="min-w-0 flex-1 overflow-y-auto scrollbar-thin">
        <div className="mx-auto max-w-3xl px-4 pt-[max(env(safe-area-inset-top),16px)] pb-10 md:px-10 md:pt-8">
          {mobile && (
            <Button variant="ghost" size="sm" asChild className="-ml-2 mb-2">
              <Link to="/settings">
                <ChevronLeft />
                {t('settings.title')}
              </Link>
            </Button>
          )}
          <Section />
        </div>
      </div>
    </div>
  )
}
