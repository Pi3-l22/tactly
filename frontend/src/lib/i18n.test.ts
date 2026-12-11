import { en } from '@/locales/en'
import { zhCN } from '@/locales/zh-CN'
import { resolveLocale, translate } from './i18n'

function keys(value: unknown, prefix = ''): string[] {
  if (typeof value !== 'object' || value === null) return [prefix]
  return Object.entries(value).flatMap(([key, child]) => keys(child, prefix ? `${prefix}.${key}` : key))
}

function placeholders(text: string) {
  return [...text.matchAll(/\{(\w+)\}/g)].map((match) => match[1]).sort()
}

describe('i18n', () => {
  it('has the same keys in every locale', () => {
    expect(keys(en).sort()).toEqual(keys(zhCN).sort())
  })

  it('uses the same placeholders in every locale', () => {
    for (const key of keys(zhCN)) {
      const zh = key.split('.').reduce<unknown>((node, part) => (node as Record<string, unknown>)[part], zhCN)
      const english = key
        .split('.')
        .reduce<unknown>((node, part) => (node as Record<string, unknown>)[part], en)
      expect(placeholders(String(english)), key).toEqual(placeholders(String(zh)))
    }
  })

  it('interpolates variables', () => {
    expect(translate('zh-CN', 'chat.candidate', { n: 2, total: 3 })).toBe('第 2/3 条')
    expect(translate('en', 'chat.candidate', { n: 2, total: 3 })).toBe('2 of 3')
  })

  it('resolves the system language', () => {
    expect(resolveLocale('en')).toBe('en')
    expect(resolveLocale('zh-CN')).toBe('zh-CN')
    Object.defineProperty(navigator, 'language', { value: 'zh-TW', configurable: true })
    expect(resolveLocale('system')).toBe('zh-CN')
    Object.defineProperty(navigator, 'language', { value: 'fr-FR', configurable: true })
    expect(resolveLocale('system')).toBe('en')
  })
})
