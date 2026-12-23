// In-memory store to pass initial files from UploadView → DownloadView across navigation
// Files + passphrase + login and password are stashed after createUpload(), consumed once by DownloadView on mount
const pending = new Map()

export function setPendingFiles(uploadId, files, passphrase = null, login = null, password = null) {
    pending.set(uploadId, { files, passphrase, login, password })
}

export function consumePendingFiles(uploadId) {
    const data = pending.get(uploadId)
    pending.delete(uploadId)
    return data || null
}
