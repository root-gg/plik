import { Encrypter, Decrypter } from 'age-encryption'

const ALPHANUMERIC = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'

function randomString(length, chars) {
    const array = new Uint32Array(length)
    crypto.getRandomValues(array)
    return Array.from(array, (v) => chars[v % chars.length]).join('')
}

/** Generate the password of an upload */
export function generatePassword() {
    return randomString(20, ALPHANUMERIC + '!@#$%&*')
}

/** Generate the passphrase of an encrypted upload */
export function generatePassphrase() {
    return randomString(32, ALPHANUMERIC)
}

/**
 * Encrypt a File/Blob using age passphrase encryption (streaming).
 * Returns an encrypted Blob suitable for upload.
 *
 * @param {File|Blob} file - The file to encrypt
 * @param {string} passphrase - The passphrase to encrypt with
 * @returns {Promise<Blob>} The encrypted data as a Blob
 */
export async function encryptFile(file, passphrase) {
    const encrypter = new Encrypter()
    encrypter.setPassphrase(passphrase)

    const stream = file.stream()
    const encryptedStream = await encrypter.encrypt(stream)

    // Convert the encrypted ReadableStream to a Blob
    return new Response(encryptedStream).blob()
}

/**
 * Decrypt an encrypted ReadableStream using age passphrase decryption.
 * Returns a decrypted Blob.
 *
 * @param {ReadableStream} stream - The encrypted stream
 * @param {string} passphrase - The passphrase to decrypt with
 * @returns {Promise<Blob>} The decrypted data as a Blob
 */
export async function decryptStream(stream, passphrase) {
    const decrypter = new Decrypter()
    decrypter.addPassphrase(passphrase)

    const decryptedStream = await decrypter.decrypt(stream)

    // Convert the decrypted ReadableStream to a Blob
    return new Response(decryptedStream).blob()
}
