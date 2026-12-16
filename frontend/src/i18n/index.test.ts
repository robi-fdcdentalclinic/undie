import { describe, expect, it } from 'vitest'
import { setLocale, useI18n } from './index'

describe('useI18n', () => {
  it('translates keys across locales and falls back to key name', () => {
    const { locale, t } = useI18n()
    setLocale('en')
    expect(locale.value).toBe('en')
    expect(t('nav.projects')).toBe('Projects')

    setLocale('id')
    expect(t('nav.projects')).toBe('Proyek')

    setLocale('fr')
    expect(t('nav.projects')).toBe('Projets')

    expect(t('missing.translation.key')).toBe('missing.translation.key')
  })
})
