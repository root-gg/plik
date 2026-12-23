import { marked } from 'marked'
import DOMPurify from 'dompurify'

/**
 * Custom renderer that converts ```mermaid code blocks into
 * <div class="mermaid"> containers (instead of <pre><code>).
 * Mermaid.run() will later transform them into SVGs.
 */
const renderer = {
    code({ text, lang }) {
        if (lang === 'mermaid') {
            // Escaped to reach Mermaid as written, Mermaid sanitizes what it draws
            const source = text.replaceAll('&', '&amp;').replaceAll('<', '&lt;')
            return `<div class="mermaid">${source}</div>\n`
        }
        // Fall through to default marked behaviour
        return false
    },
    // Inputs are forbidden below
    checkbox({ checked }) {
        return checked ? '☑ ' : '☐ '
    },
}

marked.use({ renderer })

const FORBID_TAGS = ['style', 'form', 'input', 'button', 'select', 'textarea', 'dialog']

// A comment can't show a form, cover the page or restyle it, to not pass for a part of Plik
const COMMENT_CONFIG = {
    USE_PROFILES: { html: true }, // no SVG
    FORBID_TAGS,
    FORBID_ATTR: ['style', 'popover'],
}

// Own instance : Mermaid uses the default one
const purifier = DOMPurify(window)

// Classes give access to all the styles of the web app, keep only those of the renderer
purifier.addHook('uponSanitizeAttribute', (node, attribute) => {
    if (attribute.attrName === 'class' && !/^(mermaid|language-\S+)$/.test(attribute.attrValue)) {
        attribute.keepAttr = false
    }
})

/**
 * Render Markdown text to sanitized HTML.
 *
 * Uses DOMPurify to prevent XSS from user-supplied content
 * (e.g. upload comments rendered via v-html).
 *
 * @param {string} text - Raw Markdown text
 * @returns {string} Sanitized HTML string
 */
export function renderMarkdown(text) {
    if (!text) return ''
    const html = marked.parse(text, { breaks: true })
    return purifier.sanitize(html, COMMENT_CONFIG)
}

/**
 * First line of a Markdown text, without its formatting: "# **Photos** for Bob" gives "Photos for Bob".
 */
export function markdownFirstLine(text) {
    const html = renderMarkdown((text || '').trim().split('\n')[0])
    return new DOMParser().parseFromString(html, 'text/html').body.textContent.trim()
}

/**
 * Detect the mermaid theme from the current document color scheme.
 */
function getMermaidTheme() {
    const isDark = getComputedStyle(document.documentElement).colorScheme !== 'light'
    return isDark ? 'dark' : 'default'
}

/**
 * Set the options of Mermaid, with the theme of the page.
 */
function configureMermaid(mermaid) {
    currentMermaidTheme = getMermaidTheme()
    mermaid.initialize({
        startOnLoad: false,
        theme: currentMermaidTheme,
        securityLevel: 'strict',
        // Icons, maths and colors need SVG and styles
        dompurifyConfig: { FORBID_TAGS, FORBID_ATTR: ['popover'] },
        secure: ['dompurifyConfig'], // a diagram can't change it
    })
}

/**
 * Lazy-load Mermaid and render all `.mermaid` divs inside a container.
 *
 * Call this AFTER Vue has injected rendered HTML via v-html + nextTick
 * so the DOM nodes actually exist.
 *
 * `configureMermaid()` runs once (guarded by `mermaidReady`).
 * Original diagram source is stashed in `data-source` so diagrams can
 * be re-rendered when the theme changes at runtime.
 *
 * @param {HTMLElement} container - Parent element containing .mermaid divs
 */
let mermaidReady = false
let currentMermaidTheme = null
let themeObserver = null

export async function initMermaidInElement(container) {
    if (!container) return
    const nodes = container.querySelectorAll('.mermaid:not([data-processed])')
    if (!nodes.length) return

    // Stash original source text before mermaid replaces it with SVG
    nodes.forEach(node => {
        if (!node.dataset.source) node.dataset.source = node.textContent
    })

    const { default: mermaid } = await import('mermaid')
    if (!mermaidReady) {
        configureMermaid(mermaid)
        mermaidReady = true
        installThemeObserver()
    }
    await mermaid.run({ nodes })
}

/**
 * Re-initialize mermaid and re-render ALL processed diagrams in the document
 * when the theme changes. Restores stashed source text from `data-source`,
 * resets `data-processed`, and calls `mermaid.run()` again.
 */
async function reRenderAllMermaid() {
    if (!mermaidReady) return
    if (getMermaidTheme() === currentMermaidTheme) return

    const { default: mermaid } = await import('mermaid')
    configureMermaid(mermaid)

    // Reset all processed diagrams to their original source text
    const processed = document.querySelectorAll('.mermaid[data-processed]')
    processed.forEach(node => {
        if (node.dataset.source) {
            node.removeAttribute('data-processed')
            node.textContent = node.dataset.source
        }
    })

    if (processed.length) await mermaid.run({ nodes: processed })
}

/**
 * Watch for theme changes on <html data-theme="…"> and re-render diagrams.
 * Same MutationObserver pattern used by CodeEditor.vue.
 */
function installThemeObserver() {
    if (themeObserver) return
    themeObserver = new MutationObserver(() => reRenderAllMermaid())
    themeObserver.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ['data-theme'],
    })
}
