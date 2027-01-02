import { describe, it, expect } from 'vitest'
import { setPendingUpload, consumePendingUpload } from '../pendingUploadStore.js'

describe('pendingUploadStore', () => {
    it('returns null for non-existent key', () => {
        expect(consumePendingUpload('nonexistent')).toBeNull()
    })

    it('set + consume returns data', () => {
        const files = [{ fileName: 'test.txt', size: 100 }]
        setPendingUpload('upload1', files)

        const result = consumePendingUpload('upload1')
        expect(result).not.toBeNull()
        expect(result.files).toEqual(files)
        expect(result.passphrase).toBeNull()
        expect(result.password).toBeNull()
    })

    it('consumes once — second call returns null', () => {
        setPendingUpload('upload2', [{ fileName: 'a.txt' }])

        expect(consumePendingUpload('upload2')).not.toBeNull()
        expect(consumePendingUpload('upload2')).toBeNull()
    })

    it('stores passphrase when provided', () => {
        setPendingUpload('upload3', [], 'my-passphrase')

        const result = consumePendingUpload('upload3')
        expect(result.passphrase).toBe('my-passphrase')
    })

    it('stores different uploads independently', () => {
        setPendingUpload('a', [{ fileName: 'fileA' }])
        setPendingUpload('b', [{ fileName: 'fileB' }])

        const resultA = consumePendingUpload('a')
        const resultB = consumePendingUpload('b')
        expect(resultA.files[0].fileName).toBe('fileA')
        expect(resultB.files[0].fileName).toBe('fileB')
    })

    it('overwrite on re-set before consume', () => {
        setPendingUpload('upload4', [{ fileName: 'old.txt' }])
        setPendingUpload('upload4', [{ fileName: 'new.txt' }])

        const result = consumePendingUpload('upload4')
        expect(result.files[0].fileName).toBe('new.txt')
    })

    it('stores password when provided', () => {
        setPendingUpload('upload5', [], null, 's3cret')

        const result = consumePendingUpload('upload5')
        expect(result.password).toBe('s3cret')
    })
})
