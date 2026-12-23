import { describe, it, expect } from 'vitest'
import { toAddress, toRoute, getUploadURL } from '../address.js'

describe('addresses', () => {
    it.each([
        ['/', '/#/'],
        ['/login', '/#/login'],
        ['/?id=Xh3kP9sLm2QvT7aB&file=abc', '/#/?id=Xh3kP9sLm2QvT7aB&file=abc'],
        ['/?id=k7m2-x9qr', '/k7m2-x9qr'],
        ['/?id=k7m2-x9qr-b4tn&file=abc&t=42', '/k7m2-x9qr-b4tn#file=abc&t=42'],
    ])('%s is shown as %s', (route, address) => {
        expect(toAddress(route)).toBe(address)
        expect(toRoute(address)).toBe(route)
    })

    it('keeps the passphrase after the #', () => {
        const url = new URL(getUploadURL({ id: 'Xh3kP9sLm2QvT7aB', shortId: 'k7m2-x9qr' }, { key: 'a&b #c' }))
        expect(url.pathname + url.search).toBe('/k7m2-x9qr')
        expect(new URLSearchParams(url.hash.slice(1)).get('key')).toBe('a&b #c')
    })
})
