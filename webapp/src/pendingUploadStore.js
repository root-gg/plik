// In-memory store to pass initial files from UploadView → DownloadView across navigation
// Files + passphrase + password are stashed after createUpload(), consumed once by DownloadView on mount
const pending = new Map()

export function setPendingUpload(uploadId, files, passphrase = null, password = null) {
    pending.set(uploadId, { files, passphrase, password })
}

export function consumePendingUpload(uploadId) {
    const data = pending.get(uploadId)
    pending.delete(uploadId)
    return data || null
}
