import { type ClassValue, clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'
import type { Locale, TFunction } from './i18n'

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function runeLength(value: string) {
  return Array.from(value).length
}

const AVATAR_COLORS = [
  '#f0436b',
  '#f97316',
  '#eab308',
  '#22c55e',
  '#14b8a6',
  '#0ea5e9',
  '#6366f1',
  '#a855f7',
  '#ec4899',
]
export const CONTACT_COLORS = AVATAR_COLORS

export function colorFor(id: string, explicit?: string) {
  if (explicit) return explicit
  let hash = 0
  for (const char of id) hash = (hash * 31 + char.charCodeAt(0)) >>> 0
  return AVATAR_COLORS[hash % AVATAR_COLORS.length]
}

export function initials(name: string) {
  const trimmed = name.trim()
  if (!trimmed) return '?'
  const first = Array.from(trimmed)[0]
  return /[a-z]/i.test(first) ? first.toUpperCase() : first
}

function sameDay(a: Date, b: Date) {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
}

/** Short relative time for conversation lists. */
export function shortTime(iso: string | undefined, locale: Locale, t: TFunction) {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 2000) return ''
  const now = new Date()
  const diff = now.getTime() - date.getTime()
  if (diff < 60_000) return t('time.justNow')
  if (diff < 3_600_000) return t('time.minutesAgo', { n: Math.floor(diff / 60_000) })
  if (sameDay(date, now)) return date.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (sameDay(date, yesterday)) return t('time.yesterday')
  if (date.getFullYear() === now.getFullYear())
    return date.toLocaleDateString(locale, { month: 'numeric', day: 'numeric' })
  return date.toLocaleDateString(locale, { year: '2-digit', month: 'numeric', day: 'numeric' })
}

export function dayLabel(iso: string, locale: Locale) {
  const date = new Date(iso)
  return date.toLocaleDateString(locale, { year: 'numeric', month: 'long', day: 'numeric', weekday: 'short' })
}

export function clockTime(iso: string, locale: Locale) {
  return new Date(iso).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
}

export function formatBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

export const GITHUB_URL = 'https://github.com/Pi3-l22/tactly'
