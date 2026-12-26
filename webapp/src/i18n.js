import { createI18n } from 'vue-i18n'
import bn from './locales/bn.json'
import de from './locales/de.json'
import en from './locales/en.json'
import es from './locales/es.json'
import fr from './locales/fr.json'
import hi from './locales/hi.json'
import it from './locales/it.json'
import ja from './locales/ja.json'
import nb from './locales/nb.json'
import nl from './locales/nl.json'
import nn from './locales/nn.json'
import pl from './locales/pl.json'
import pt from './locales/pt.json'
import ru from './locales/ru.json'
import sv from './locales/sv.json'
import tr from './locales/tr.json'
import zh from './locales/zh.json'

const messages = { bn, de, en, es, fr, hi, it, ja, nb, nl, nn, pl, pt, ru, sv, tr, zh }

/**
 * Pick one of the "one | few | many" forms of a text with the rule of the language.
 * Example: in Polish 1 is plik, 2 is pliki, 5 is plików and 22 is pliki.
 */
function pluralRule(locale) {
    const rules = new Intl.PluralRules(locale)
    return (n, formsCount) => Math.min(['one', 'few', 'many', 'other'].indexOf(rules.select(n)), formsCount - 1)
}

const i18n = createI18n({
    legacy: false,          // use Composition API
    globalInjection: true,  // ensure $t is available in all templates
    locale: 'en',           // default; overridden by loadSettings() before mount
    fallbackLocale: 'en',
    messages,
    pluralRules: Object.fromEntries(Object.keys(messages).map(locale => [locale, pluralRule(locale)])),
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
