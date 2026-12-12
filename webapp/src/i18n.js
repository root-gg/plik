import { createI18n } from 'vue-i18n'
import ar from './locales/ar.json'
import de from './locales/de.json'
import en from './locales/en.json'
import es from './locales/es.json'
import fr from './locales/fr.json'
import hi from './locales/hi.json'
import it from './locales/it.json'
import nl from './locales/nl.json'
import pl from './locales/pl.json'
import pt from './locales/pt.json'
import ru from './locales/ru.json'
import sv from './locales/sv.json'
import zh from './locales/zh.json'

// Arabic has six plural categories; ar.json lists the forms in CLDR order:
// zero | one | two | few | many | other.
const AR_PLURAL_ORDER = ['zero', 'one', 'two', 'few', 'many', 'other']
const arPluralRules = new Intl.PluralRules('ar')

function arabicPluralRule(choice, choicesLength) {
    const index = AR_PLURAL_ORDER.indexOf(arPluralRules.select(Math.abs(choice)))
    return Math.min(index, choicesLength - 1)
}

const i18n = createI18n({
    legacy: false,          // use Composition API
    globalInjection: true,  // ensure $t is available in all templates
    locale: 'en',           // default; overridden by loadSettings() before mount
    fallbackLocale: 'en',
    pluralRules: { ar: arabicPluralRule },
    messages: { ar, de, en, es, fr, hi, it, nl, pl, pt, ru, sv, zh },
})

/**
 * Switch locale.
 * Called by setUserLanguage() in settings.js after resolving 'auto'.
 */
export function setLocale(lang) {
    i18n.global.locale.value = lang
    document.documentElement.lang = lang
}

/**
 * Returns the current locale string (e.g. 'en', 'fr').
 */
export function getLocale() {
    return i18n.global.locale.value
}

export default i18n
