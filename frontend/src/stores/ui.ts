import { useEffect, useState } from 'react'
import { create } from 'zustand'
import type { Contact } from '@/lib/types'

interface UIState {
  contactEditor: { open: boolean; contact?: Contact }
  searchOpen: boolean
  openContactEditor: (contact?: Contact) => void
  closeContactEditor: () => void
  setSearchOpen: (open: boolean) => void
}

export const useUI = create<UIState>((set) => ({
  contactEditor: { open: false },
  searchOpen: false,
  openContactEditor: (contact) => set({ contactEditor: { open: true, contact } }),
  closeContactEditor: () => set((state) => ({ contactEditor: { ...state.contactEditor, open: false } })),
  setSearchOpen: (searchOpen) => set({ searchOpen }),
}))

const MOBILE_QUERY = '(max-width: 767px)'

export function useIsMobile() {
  const [mobile, setMobile] = useState(
    () => typeof window !== 'undefined' && window.matchMedia(MOBILE_QUERY).matches,
  )
  useEffect(() => {
    const query = window.matchMedia(MOBILE_QUERY)
    const update = () => setMobile(query.matches)
    query.addEventListener('change', update)
    return () => query.removeEventListener('change', update)
  }, [])
  return mobile
}

/** Applies the theme setting to <html> and follows the OS when "system". */
export function useThemeEffect(theme: 'system' | 'light' | 'dark' | undefined) {
  useEffect(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const dark = theme === 'dark' || ((theme ?? 'system') === 'system' && media.matches)
      document.documentElement.classList.toggle('dark', dark)
      document
        .querySelector('meta[name="theme-color"]')
        ?.setAttribute('content', dark ? '#1c1b22' : '#f0436b')
    }
    apply()
    media.addEventListener('change', apply)
    return () => media.removeEventListener('change', apply)
  }, [theme])
}
