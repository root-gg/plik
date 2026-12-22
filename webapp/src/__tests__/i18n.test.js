import { describe, it, expect } from 'vitest'
import i18n from '../i18n.js'

describe('Arabic plural forms', () => {
    const t = (key, n) => i18n.global.t(key, n, { locale: 'ar' })

    it('picks the CLDR plural category for each count', () => {
        expect(t('common.timeDay', 0)).toBe('0 يوم')
        expect(t('common.timeDay', 1)).toBe('1 يوم')
        expect(t('common.timeDay', 2)).toBe('2 يومان')
        expect(t('common.timeDay', 5)).toBe('5 أيام')
        expect(t('common.timeDay', 30)).toBe('30 يومًا')
        expect(t('common.timeDay', 100)).toBe('100 يوم')
    })

    it('leaves other locales on the default rule', () => {
        expect(i18n.global.t('common.timeDay', 1, { locale: 'en' })).toBe('1 day')
        expect(i18n.global.t('common.timeDay', 5, { locale: 'en' })).toBe('5 days')
    })
})
