import { computed, reactive, ref } from 'vue'
import i18n from './i18n.js'
import { removeFile, uploadFile } from './api.js'
import { encryptFile } from './crypto.js'
import { generateRef } from './utils.js'

const MAX_CONCURRENT = 5

/**
 * The files that wait to be sent to an upload, and how they are sent.
 * `upload` and `passphrase` are refs: the page gets them later. `refresh()` gets the upload again.
 */
export function usePendingFiles({ upload, passphrase, refresh, askPassphrase }) {
    const files = ref([]) // A file leaves the list once sent
    const sending = ref(false) // Until the list is empty
    const allFailed = computed(() => sending.value && files.value.every(f => f.status === 'error'))

    // Returns one line for each file whose name is taken
    function add(newFiles) {
        const uploadedFiles = (upload.value.files || []).filter(f => f.status === 'uploaded')
        const existingNames = new Set([...uploadedFiles, ...files.value].map(f => f.fileName))
        const errors = []
        for (const file of newFiles) {
            if (existingNames.has(file.name)) {
                errors.push(i18n.global.t('common.fileNameTaken', { name: file.name }))
                continue
            }
            existingNames.add(file.name)
            files.value.push({
                reference: generateRef(),
                fileName: file.name,
                size: file.size,
                file: file,
                status: 'toUpload',
                progress: 0,
            })
        }
        if (nextFile()) send()
        return errors.join('\n')
    }

    function remove(file) {
        files.value = files.value.filter(f => f.reference !== file.reference)
        if (!files.value.length) sending.value = false
    }

    function rename(file, name) {
        if (name) file.fileName = name
    }

    // Whether a file of the server is this pending file. An added file has no ID until it is uploaded, only a name.
    // If it was refused because the name is taken, the file of the server is the one of someone else.
    function isSameFile(serverFile, file) {
        if (file.id) return serverFile.id === file.id
        return serverFile.fileName === file.fileName &&
            (serverFile.status === 'missing' || (serverFile.status === 'uploading' && file.status === 'uploading'))
    }

    async function cancel(cancelled) {
        for (const file of cancelled) {
            file.abort?.()
            remove(file)
        }

        // The server still waits for them
        await refresh()
        const serverFiles = upload.value.files.filter(s => cancelled.some(f => isSameFile(s, f)))
        await Promise.allSettled(serverFiles.map(f => removeFile(upload.value, f)))
        await refresh()
    }

    // The only place where the files of E2EE uploads are encrypted
    async function sendFile(file) {
        file.status = 'uploading'
        file.progress = 0

        const getServerFile = () => upload.value.files?.find(f => f.id === file.id)

        try {
            const content = upload.value.e2ee ? await encryptFile(file.file, passphrase.value) : file.file
            // Cancelled during the encryption
            if (!files.value.includes(file)) return

            const { promise, abort } = uploadFile(
                upload.value,
                { id: file.id, fileName: file.fileName, file: content },
                (progress) => { file.progress = progress },
                () => {
                    const serverFile = getServerFile()
                    if (serverFile) serverFile.status = 'uploading'
                },
            )
            file.abort = abort

            const result = await promise
            file.id = result.id
            // Merge all server-detected metadata (fileType, fileSize, fileMd5)
            const serverFile = getServerFile()
            if (serverFile) Object.assign(serverFile, result)
            else upload.value.files.push(result)
            remove(file)
        } catch (err) {
            if (err.cancelled) return // The cancel refreshes the upload
            file.status = 'error'
            file.error = err.message

            await refresh()
            const serverFile = getServerFile()
            if (serverFile?.status === 'uploaded') {
                remove(file) // Only the answer of the server was lost
            } else if (!upload.value.stream && ['removed', 'deleted'].includes(serverFile?.status)) {
                file.id = null // Someone removed the file: retry adds it again
            }
        }
    }

    function nextFile() {
        const count = files.value.filter(f => f.status === 'uploading').length
        if (sending.value && count < MAX_CONCURRENT) return files.value.find(f => f.status === 'toUpload')
    }

    // Sends the files, five at a time. Another call only uses the free places.
    async function send() {
        if (!upload.value || !files.value.length) return
        if (upload.value.e2ee && !passphrase.value) {
            askPassphrase()
            return
        }

        sending.value = true
        await Promise.all(Array.from({ length: MAX_CONCURRENT }, async () => {
            for (let file = nextFile(); file; file = nextFile()) await sendFile(file)
        }))
        // The call that sends the last file gets the upload again
        if (!files.value.some(f => f.status === 'uploading')) await refresh()
    }

    function retry(retried) {
        for (const file of retried) file.status = 'toUpload'
        send()
    }

    return reactive({ files, sending, allFailed, add, rename, remove, send, retry, cancel })
}
