import { create } from 'zustand'
import { api } from '@/lib/api'
import { setDesktop } from '@/lib/platform'
import type {
  Bootstrap,
  Contact,
  LearningStatus,
  Meta,
  Profile,
  Provider,
  Settings,
  Style,
} from '@/lib/types'

type Status = 'loading' | 'login' | 'ready' | 'error'

interface AppState {
  status: Status
  error?: string
  meta?: Meta
  boot?: Bootstrap
  init: () => Promise<void>
  reload: () => Promise<void>
  requireLogin: () => void
  updateSettings: (patch: Partial<Settings>) => Promise<Settings>
  saveProfile: (profile: Profile) => Promise<Profile>
  upsertProvider: (provider: Provider) => void
  removeProvider: (id: string) => Promise<void>
  refreshProviders: () => Promise<void>
  upsertContact: (contact: Contact) => void
  removeContact: (id: string) => void
  refreshContacts: () => Promise<void>
  refreshQuick: () => Promise<void>
  setStyles: (styles: Style[]) => void
  refreshStyles: () => Promise<void>
  setLearning: (learning: LearningStatus) => void
}

export const useApp = create<AppState>((set, get) => ({
  status: 'loading',

  async init() {
    try {
      const meta = await api.meta()
      setDesktop(meta.info.mode === 'desktop')
      set({ meta })
      if (meta.authRequired && !meta.authenticated) {
        set({ status: 'login' })
        return
      }
      await get().reload()
    } catch (error) {
      set({ status: 'error', error: error instanceof Error ? error.message : String(error) })
    }
  },

  async reload() {
    const boot = await api.bootstrap()
    setDesktop(boot.info.mode === 'desktop')
    set({ boot, status: 'ready', error: undefined })
  },

  requireLogin() {
    set({ status: 'login', boot: undefined })
  },

  async updateSettings(patch) {
    const current = get().boot
    if (!current) throw new Error('not ready')
    const next = {
      ...current.settings,
      ...patch,
      defaults: { ...current.settings.defaults, ...patch.defaults },
    }
    set({ boot: { ...current, settings: next } })
    try {
      const saved = await api.saveSettings(next)
      const latest = get().boot
      if (latest) set({ boot: { ...latest, settings: saved } })
      if ('learningEnabled' in patch) void api.learning().then((learning) => get().setLearning(learning))
      return saved
    } catch (error) {
      const latest = get().boot
      if (latest) set({ boot: { ...latest, settings: current.settings } })
      throw error
    }
  },

  async saveProfile(profile) {
    const saved = await api.saveProfile(profile)
    const boot = get().boot
    if (boot) set({ boot: { ...boot, profile: saved } })
    return saved
  },

  upsertProvider(provider) {
    const boot = get().boot
    if (!boot) return
    const exists = boot.providers.some((p) => p.id === provider.id)
    const providers = exists
      ? boot.providers.map((p) => (p.id === provider.id ? provider : p))
      : [...boot.providers, provider]
    set({ boot: { ...boot, providers } })
    // The backend activates the first provider automatically.
    if (!boot.settings.activeProviderID) {
      void api.bootstrap().then((fresh) => {
        const latest = get().boot
        if (latest) set({ boot: { ...latest, settings: fresh.settings } })
      })
    }
  },

  async removeProvider(id) {
    await api.deleteProvider(id)
    const fresh = await api.bootstrap()
    const boot = get().boot
    if (boot) set({ boot: { ...boot, providers: fresh.providers, settings: fresh.settings } })
  },

  async refreshProviders() {
    const fresh = await api.bootstrap()
    const boot = get().boot
    if (boot) set({ boot: { ...boot, providers: fresh.providers, settings: fresh.settings } })
  },

  upsertContact(contact) {
    const boot = get().boot
    if (!boot) return
    const exists = boot.contacts.some((c) => c.id === contact.id)
    const contacts = exists
      ? boot.contacts.map((c) => (c.id === contact.id ? contact : c))
      : [contact, ...boot.contacts]
    set({ boot: { ...boot, contacts } })
  },

  removeContact(id) {
    const boot = get().boot
    if (!boot) return
    set({ boot: { ...boot, contacts: boot.contacts.filter((c) => c.id !== id) } })
  },

  async refreshContacts() {
    const contacts = await api.contacts()
    const boot = get().boot
    if (boot) set({ boot: { ...boot, contacts } })
  },

  async refreshQuick() {
    const fresh = await api.bootstrap()
    const boot = get().boot
    if (boot) set({ boot: { ...boot, quick: fresh.quick, contacts: fresh.contacts } })
  },

  setStyles(styles) {
    const boot = get().boot
    if (boot) set({ boot: { ...boot, styles } })
  },

  async refreshStyles() {
    get().setStyles(await api.styles())
  },

  setLearning(learning) {
    const boot = get().boot
    if (boot) set({ boot: { ...boot, learning } })
  },
}))

/** Convenience selector that assumes the app is ready. */
export function useBoot(): Bootstrap {
  const boot = useApp((state) => state.boot)
  if (!boot) throw new Error('useBoot used before bootstrap')
  return boot
}
