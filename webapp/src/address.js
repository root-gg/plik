// Address of each page. The router knows one page per upload, /?id=<upload ID>.
// In the address bar, an upload with a short link is /k7m2-x9qr and its options come after a #.
// All the other pages come after a #, like /#/login. The server never sees what follows a #.

/** Address of the webapp, without the final slash. */
export const base = new URL('.', window.location.href).href.slice(0, -1)

/** /?id=k7m2-x9qr&file=abc becomes /k7m2-x9qr#file=abc, and /login becomes /#/login */
export function toAddress(route) {
    const [, shortId, options] = route.match(/^\/\?id=(\w{4}(?:-\w{4}){1,2})(?:&(.*))?$/) || []
    if (!shortId) return `/#${route}`
    return options ? `/${shortId}#${options}` : `/${shortId}`
}

/** The reverse of toAddress() */
export function toRoute(address) {
    const { pathname, hash } = new URL(address, base)
    if (pathname === '/') return hash.replace(/^#?\/?/, '/')
    return `/?id=${pathname.slice(1)}${hash.replace('#', '&')}`
}

/** Route of the page of an upload, with its short ID if it has one. */
export function getUploadRoute(upload) {
    return { path: '/', query: { id: upload.shortId || upload.id } }
}

/** URL of the page of an upload, the options are file, t, key and uploadToken. */
export function getUploadURL(upload, options) {
    return base + toAddress(`/?${new URLSearchParams({ ...getUploadRoute(upload).query, ...options })}`)
}
