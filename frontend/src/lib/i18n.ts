import { useCallback } from 'react'
import { en } from '@/locales/en'
import { zhCN } from '@/locales/zh-CN'
import { useApp } from '@/stores/app'
import type { LanguageSetting } from './types'

type DeepString<T> = { [K in keyof T]: T[K] extends string ? string : DeepString<T[K]> }

/** Messages is the shape every locale must implement. */
export type Messages = DeepString<typeof zhCN>

type Leaves<T, P extends string = ''> = {
  [K in keyof T & string]: T[K] extends string ? `${P}${K}` : Leaves<T[K], `${P}${K}.`>
}[keyof T & string]

export type MessageKey = Leaves<Messages>
export type Locale = 'zh-CN' | 'en'

const dictionaries: Record<Locale, Messages> = { 'zh-CN': zhCN, en }

export function resolveLocale(setting: LanguageSetting | undefined): Locale {
  if (setting === 'zh-CN' || setting === 'en') return setting
  const preferred = typeof navigator === 'undefined' ? 'zh-CN' : navigator.language || 'zh-CN'
  return preferred.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en'
}

function lookup(dict: Messages, key: string): string | undefined {
  let node: unknown = dict
  for (const part of key.split('.')) {
    if (node && typeof node === 'object' && part in node) {
      node = (node as Record<string, unknown>)[part]
    } else {
      return undefined
    }
  }
  return typeof node === 'string' ? node : undefined
}

export function translate(locale: Locale, key: MessageKey, vars?: Record<string, string | number>): string {
  let text = lookup(dictionaries[locale], key) ?? lookup(zhCN, key) ?? key
  if (vars) {
    for (const [name, value] of Object.entries(vars)) {
      text = text.replaceAll(`{${name}}`, String(value))
    }
  }
  return text
}

export type TFunction = (key: MessageKey, vars?: Record<string, string | number>) => string

/** useT returns a translator bound to the current UI language. */
export function useT(): TFunction {
  const locale = useLocale()
  return useCallback((key, vars) => translate(locale, key, vars), [locale])
}

export function useLocale(): Locale {
  return useApp((state) => resolveLocale(state.boot?.settings.language))
}

/** Returns the display name of a style in the current locale. */
export function styleName(style: { name: string; nameEn?: string } | undefined, locale: Locale) {
  if (!style) return ''
  return locale === 'en' && style.nameEn ? style.nameEn : style.name
}

export function styleSummary(style: { summary: string; summaryEn?: string } | undefined, locale: Locale) {
  if (!style) return ''
  return locale === 'en' && style.summaryEn ? style.summaryEn : style.summary
}

/** Localised error message for an API error code. */
export function errorText(t: TFunction, code: string, fallback?: string) {
  const key = `errors.${code}` as MessageKey
  const text = t(key)
  return text === key ? (fallback ?? t('errors.internal')) : text
}
