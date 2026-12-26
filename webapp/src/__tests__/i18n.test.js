import { describe, it, expect, afterEach } from 'vitest'
import i18n from '../i18n.js'

describe('plurals', () => {
    afterEach(() => { i18n.global.locale.value = 'en' })

    it.each([
        ['en', { 0: '0 files', 1: '1 file', 2: '2 files' }],
        ['fr', { 0: '0 fichier', 1: '1 fichier', 2: '2 fichiers' }],
        ['pl', { 1: '1 plik', 2: '2 pliki', 5: '5 plików', 22: '22 pliki' }],
        ['ru', { 1: '1 файл', 2: '2 файла', 5: '5 файлов', 21: '21 файл' }],
        ['ja', { 1: '1件のファイル', 2: '2件のファイル' }],
    ])('%s', (locale, expected) => {
        i18n.global.locale.value = locale
        for (const [n, text] of Object.entries(expected)) {
            expect(i18n.global.t('downloadView.filesCount', { count: n }, Number(n))).toBe(text)
        }
    })
})
