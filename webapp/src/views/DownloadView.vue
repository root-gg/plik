<script setup>
import { ref, onMounted, onUnmounted, computed, nextTick, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getUpload, unlockUpload, removeUpload, createShortLink as apiCreateShortLink, removeFile as apiRemoveFile, uploadFile, getFileURL, fetchFile } from '../api.js'
import { base, getUploadURL } from '../address.js'
import { generateRef, isViewableFile } from '../utils.js'
import { encryptFile, decryptStream } from '../crypto.js'
import { getToken, setToken } from '../tokenStore.js'
import { config } from '../config.js'
import { consumePendingFiles } from '../pendingUploadStore.js'
import { renderMarkdown, initMermaidInElement } from '../markdown.js'
import UnlockForm from '../components/UnlockForm.vue'
import DownloadSidebar from '../components/DownloadSidebar.vue'
import FileRow from '../components/FileRow.vue'
import FileViewer from '../components/FileViewer.vue'
import CopyButton from '../components/CopyButton.vue'
import QrCodeDialog from '../components/QrCodeDialog.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ErrorState from '../components/ErrorState.vue'
import ErrorBanner from '../components/ErrorBanner.vue'

const props = defineProps({
  id: { type: String, required: true },
})

const router = useRouter()
const route = useRoute()
const { t: $t } = useI18n()

const upload = ref(null)
const loading = ref(true)
const error = ref(null)
const uploadError = ref(null)
const fileInput = ref(null)
const commentsRef = ref(null)

// Render mermaid diagrams in upload comments after the comment block mounts.
// commentsRef is inside v-if="upload.comments" — watching the ref directly
// ensures we run after Vue has mounted the block and injected v-html content.
watch(commentsRef, async (el) => {
  if (!el) return
  await nextTick()
  initMermaidInElement(el)
})

// Staged files pending upload
const pendingFiles = ref([])
const isAddingFiles = ref(false)

// Track whether uploads were cancelled
let uploadsCancelled = false

// Password (transient — only available right after upload via pending store)
const password = ref(null)

// E2EE passphrase (extracted from URL fragment or pending store, or prompted)
const e2eePassphrase = ref(null)
const showPassphraseModal = ref(false)
const passphraseInput = ref('')
const isDecrypting = ref(false)

// QR code dialog
const showQr = ref(false)
const qrTitle = ref('')
const qrUrl = ref('')

// Confirmation dialog state
const confirmDialog = ref(null)

// --- File viewer ---

// A one-shot file would lose its only download, and a stream can't be read twice
const viewableFiles = computed(() => {
  if (!upload.value?.files || upload.value.oneShot || upload.value.stream) return []
  return upload.value.files.filter(f => f.status === 'uploaded' && isViewableFile(f))
})
const viewedFileId = ref(null)
const viewedFile = computed(() => viewableFiles.value.find(f => f.id === viewedFileId.value))
const viewerStartTime = ref(null) // only for the file of the link that led here

// Open a file, or close the viewer without one
function viewFile(file) {
  viewedFileId.value = file?.id
  viewerStartTime.value = null
  // The only file of an upload opens by itself
  router.replace({ query: { ...route.query, file: totalFiles.value > 1 ? file?.id : undefined, t: undefined } })
}

// Open the only file of an upload, once
let autoViewedId = null
watch(viewableFiles, ([file]) => {
  if (!file || totalFiles.value !== 1 || file.id === autoViewedId) return
  if (downloadTarget()) return // The link that led here already gets the file
  autoViewedId = file.id
  viewedFileId.value = file.id
})

// The server has the whole file, even if it can't be downloaded yet
const isStored = f => f.status === 'uploaded' || f.status === 'processing'

// Active files for the top panel
// During uploads, only show files the user can interact with:
//  - Non-streaming: only the stored ones (file complete on server)
//  - Streaming: 'uploading' + 'uploaded' (download works via live stream)
// When not uploading (e.g. friend viewing), show all files including removed/deleted
const activeFiles = computed(() => {
  if (!upload.value?.files) return []
  return upload.value.files.filter(f => {
    if (f.status === 'removed' || f.status === 'deleted') return true
    if (isAddingFiles.value) {
      if (upload.value.stream) {
        return f.status === 'uploading' || f.status === 'uploaded'
      } else {
        return isStored(f)
      }
    }
    return true
  })
})

// Total non-removed files (for "X/Y files uploaded" display during uploads)
const totalFiles = computed(() => {
  if (!upload.value?.files) return 0
  return upload.value.files.filter(f => f.status !== 'removed' && f.status !== 'deleted').length
})

// Count of fully uploaded files (progress numerator during active uploads)
const uploadedCount = computed(() => {
  if (!upload.value?.files) return 0
  return upload.value.files.filter(isStored).length
})

// Upload token from in-memory store (set after upload or from admin URL)
const uploadToken = computed(() => getToken(props.id))

// Check if user is upload admin
const isAdmin = computed(() => upload.value?.admin || false)
const canRemoveFiles = computed(() =>
  upload.value?.removable || upload.value?.admin
)

const streamTimeoutLabel = computed(() => {
  const s = config.streamTimeout
  if (s <= 0) return ''
  if (s >= 86400) { const n = Math.round(s / 86400); return $t('common.timeDay', { n }, n) }
  if (s >= 3600) { const n = Math.round(s / 3600); return $t('common.timeHour', { n }, n) }
  if (s >= 60) { const n = Math.round(s / 60); return $t('common.timeMinute', { n }, n) }
  return $t('common.timeSecond', { n: s }, s)
})

const locked = ref(false)
let onUnlocked

// Get the upload, and ask for its password when it needs one
async function getUnlockedUpload() {
  try {
    return await getUpload(props.id, uploadToken.value)
  } catch (err) {
    if (!err.passwordRequired) throw err
    locked.value = true
    await new Promise(resolve => { onUnlocked = resolve })
    locked.value = false
    return getUpload(props.id, uploadToken.value)
  }
}

// The direct link that led here for its password.
// The hash is user-editable: only accept a download of this upload on this app.
function downloadTarget() {
  const target = route.query.download
  if (typeof target !== 'string' || !/^\/[^/\\]/.test(target)) return
  const { href } = new URL(target, base)
  // A short link is /k7m2-x9qr/beach.jpg
  if (['file/', 'archive/', 'stream/', ''].some(kind => href.startsWith(`${base}/${kind}${props.id}/`))) return href
}

async function fetchUpload() {
  loading.value = !upload.value // A refresh keeps the page
  error.value = null
  uploadError.value = null
  try {
    const found = await getUnlockedUpload()
    // An <img> or a download link can't send the upload token, but the browser adds the cookie
    if (found.protectedByPassword && uploadToken.value) {
      await unlockUpload(props.id, { uploadToken: uploadToken.value }).catch(() => {})
    }
    upload.value = found

    const target = downloadTarget()
    if (target) {
      await router.replace({ query: { id: props.id } })
      location.assign(target)
    }
  } catch (err) {
    const message = err.status
      ? `${err.message} (HTTP ${err.status})`
      : err.message
    if (upload.value) uploadError.value = message
    else error.value = message
  } finally {
    loading.value = false
  }
}

// The webhook of the server decides what to do with the "processing" files: follow them until then
const refreshTimer = setInterval(async () => {
  if (!upload.value?.files?.some(f => f.status === 'processing')) return
  try {
    upload.value.files = (await getUpload(props.id, uploadToken.value)).files
  } catch {
    // The next refresh tries again
  }
}, 5000)
onUnmounted(() => clearInterval(refreshTimer))

async function createShortLink() {
  uploadError.value = null
  try {
    const { shortId } = await apiCreateShortLink(props.id, uploadToken.value)
    upload.value.shortId = shortId
  } catch (err) {
    uploadError.value = err.message
  }
}

async function deleteUpload() {
  confirmDialog.value = {
    title: $t('downloadView.deleteUploadTitle'),
    message: $t('downloadView.deleteUploadMessage'),
    confirmText: $t('common.delete'),
    onConfirm: async () => {
      try {
        await removeUpload(props.id, uploadToken.value)
        // Redirect to home page
        router.push({ path: '/' })
      } catch (err) {
        uploadError.value = err.message
      } finally {
        confirmDialog.value = null
      }
    }
  }
}

async function deleteFile(file) {
  confirmDialog.value = {
    title: $t('downloadView.deleteFileTitle'),
    message: $t('downloadView.deleteFileMessage', { name: file.fileName }),
    confirmText: $t('common.delete'),
    onConfirm: async () => {
      try {
        await apiRemoveFile(
          { id: upload.value.id, stream: upload.value.stream, uploadToken: uploadToken.value },
          file,
        )
        if (viewedFileId.value === file.id) viewFile(null)
        await fetchUpload()
      } catch (err) {
        uploadError.value = err.message
      } finally {
        confirmDialog.value = null
      }
    }
  }
}

function triggerAddFiles() {
  fileInput.value?.click()
}

function onFilesSelected(event) {
  const selectedFiles = Array.from(event.target.files)
  event.target.value = ''

  const storedFiles = (upload.value.files || []).filter(isStored)
  const existingNames = new Set([...storedFiles, ...pendingFiles.value].map(f => f.fileName))
  const errors = []
  for (const file of selectedFiles) {
    if (existingNames.has(file.name)) {
      errors.push($t('common.fileNameTaken', { name: file.name }))
      continue
    }
    existingNames.add(file.name)
    pendingFiles.value.push({
      reference: generateRef(),
      fileName: file.name,
      size: file.size,
      file: file,
      status: 'toUpload',
      progress: 0,
    })
  }
  uploadError.value = errors.join('\n')
}

function updateFileName(file, newName) {
  if (newName) file.fileName = newName
}

function removePendingFile(file) {
  pendingFiles.value = pendingFiles.value.filter(f => f.reference !== file.reference)
}

// Whether a file of the server is this pending file. An added file has no ID until it is uploaded, only a name.
// If it was refused because the name is taken, the file of the server is the one of someone else.
function isPendingFile(serverFile, file) {
  if (file.id) return serverFile.id === file.id
  return serverFile.fileName === file.fileName &&
    (serverFile.status === 'missing' || (serverFile.status === 'uploading' && file.status === 'uploading'))
}

async function cancelUploads(files) {
  for (const file of files) file.abort?.()
  pendingFiles.value = pendingFiles.value.filter(f => !files.includes(f))
  checkUploadModeExit()

  // The server still waits for them
  await fetchUpload()
  const cancelled = upload.value.files.filter(s => files.some(f => isPendingFile(s, f)))
  await Promise.allSettled(cancelled.map(f => apiRemoveFile(
    { id: upload.value.id, stream: upload.value.stream, uploadToken: uploadToken.value },
    f,
  )))
  await fetchUpload()
}

function cancelAllUploads() {
  uploadsCancelled = true
  return cancelUploads([...pendingFiles.value])
}

// --- Shared upload helpers ---

const MAX_CONCURRENT = 5

// Whether the upload pool is currently running (re-entry guard)
let isUploading = false

// Locally update a server file's status (reactive, no full refresh needed)
function setServerFileStatus(fileId, status) {
  const serverFile = upload.value?.files?.find(f => f.id === fileId)
  if (serverFile) serverFile.status = status
}

// Upload a single file entry, the only place where the files of E2EE uploads are encrypted
async function uploadFileEntry(fileEntry) {
  fileEntry.status = 'uploading'
  fileEntry.error = null
  fileEntry.progress = 0

  try {
    const file = isE2EE.value ? await encryptFile(fileEntry.file, e2eePassphrase.value) : fileEntry.file
    // Cancelled during the encryption
    if (!pendingFiles.value.includes(fileEntry)) return

    const { promise, abort } = uploadFile(
      { id: upload.value.id, stream: upload.value.stream, uploadToken: uploadToken.value },
      { id: fileEntry.id, fileName: fileEntry.fileName, file },
      (progress) => { fileEntry.progress = progress },
      () => setServerFileStatus(fileEntry.id, 'uploading'),
    )

    fileEntry.abort = abort

    const result = await promise
    fileEntry.status = 'uploaded'
    fileEntry.id = result.id
    // Merge all server-detected metadata (fileType, fileSize, fileMd5)
    const serverFile = upload.value?.files?.find(f => f.id === result.id)
    if (serverFile) Object.assign(serverFile, result)
    // Remove from pending panel immediately
    pendingFiles.value = pendingFiles.value.filter(f => f.reference !== fileEntry.reference)
  } catch (err) {
    if (err.cancelled) return // The cancel refreshes the upload
    fileEntry.status = 'error'
    fileEntry.error = err.message

    await fetchUpload()
    const serverFile = upload.value?.files?.find(f => f.id === fileEntry.id)
    if (serverFile && isStored(serverFile)) {
      removePendingFile(fileEntry) // Only the answer of the server was lost
    } else if (!upload.value?.stream && ['removed', 'deleted'].includes(serverFile?.status)) {
      fileEntry.id = null // Someone removed the file: retry adds it again
    }
  }
}

// Check if we should exit upload mode
function checkUploadModeExit() {
  const hasErrors = pendingFiles.value.some(f => f.status === 'error')
  const hasActive = pendingFiles.value.some(f => f.status === 'uploading' || f.status === 'toUpload')
  if (!hasErrors && !hasActive) {
    isAddingFiles.value = false
  }
}

// --- Upload pool ---

async function uploadPendingFiles() {
  if (!upload.value || !pendingFiles.value.length || isUploading) return
  if (isE2EE.value && !e2eePassphrase.value) {
    openPassphraseModal()
    return
  }
  isUploading = true
  isAddingFiles.value = true
  uploadsCancelled = false

  // Re-check loop: after each batch, pick up files that were retried mid-batch
  while (!uploadsCancelled) {
    const filesToUpload = pendingFiles.value.filter(f => f.status === 'toUpload')
    if (!filesToUpload.length) break

    const queue = [...filesToUpload]
    const workers = Array.from({ length: Math.min(MAX_CONCURRENT, queue.length) }, async () => {
      while (queue.length > 0 && !uploadsCancelled) {
        const fileEntry = queue.shift()
        await uploadFileEntry(fileEntry)
      }
    })

    await Promise.allSettled(workers)
  }

  isUploading = false
  checkUploadModeExit()

  // Final refresh to sync with server truth
  if (!uploadsCancelled) {
    await fetchUpload()
  }
}

// --- Retry (funnel through standard upload pool) ---

function retryFile(file) {
  file.status = 'toUpload'
  file.error = null
  file.progress = 0
  file.abort = null
  if (!isUploading) {
    uploadPendingFiles()
  }
  // If pool is running, the re-check loop picks it up after the current batch
}

function retryAllFailed() {
  for (const file of pendingFiles.value) {
    if (file.status === 'error') {
      file.status = 'toUpload'
      file.error = null
      file.progress = 0
      file.abort = null
    }
  }
  if (!isUploading) {
    uploadPendingFiles()
  }
}

// File download links
function fileLinks() {
  if (!upload.value?.files) return []
  return upload.value.files
    .filter(f => f.status === 'uploaded')
    .map(f => ({
      ...f,
      url: getFileURL(upload.value, f),
    }))
}

// QR code helpers
function openQrUpload() {
  qrTitle.value = $t('downloadView.uploadLink')
  qrUrl.value = getUploadURL(upload.value)
  showQr.value = true
}

function openQrFile(file) {
  qrTitle.value = file.fileName
  qrUrl.value = getFileURL(upload.value, file)
  showQr.value = true
}

// The server sends a one-shot or a streamed file only once: after a wrong passphrase, keep it here to try another one
const singleUseFiles = {}

// E2EE decrypt-and-download handler
async function decryptAndDownload(file) {
  if (!e2eePassphrase.value) {
    openPassphraseModal()
    return
  }

  isDecrypting.value = true
  uploadError.value = null
  let copy
  try {
    let encrypted = (await singleUseFiles[file.id])?.stream()
    if (!encrypted) {
      encrypted = (await fetchFile(upload.value, getFileURL(upload.value, file))).body
      if (upload.value.oneShot || upload.value.stream) [encrypted, copy] = encrypted.tee()
    }
    const decrypted = await decryptStream(encrypted, e2eePassphrase.value)
    copy?.cancel() // Right passphrase
    const blob = await new Response(decrypted).blob()
    // Trigger browser download
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = file.fileName
    a.click()
    URL.revokeObjectURL(a.href)
  } catch (err) {
    const wrongPassphrase = err.message.startsWith('no identity matched') // thrown by age-encryption
    if (wrongPassphrase && copy) singleUseFiles[file.id] = new Response(copy).blob().catch(() => null)
    uploadError.value = $t('downloadView.decryptionFailed', { error: wrongPassphrase ? $t('downloadView.wrongPassphrase') : err.message })
  } finally {
    isDecrypting.value = false
  }
}

function openPassphraseModal() {
  passphraseInput.value = e2eePassphrase.value || ''
  showPassphraseModal.value = true
}

function submitPassphrase() {
  if (!passphraseInput.value.trim()) return
  e2eePassphrase.value = passphraseInput.value.trim()
  passphraseInput.value = ''
  showPassphraseModal.value = false
}

// Whether this upload uses E2EE
const isE2EE = computed(() => !!upload.value?.e2ee)

onMounted(async () => {
  // Extract E2EE passphrase from URL query param (?key=... inside the hash route)
  const queryKey = router.currentRoute.value.query.key
  if (queryKey) {
    e2eePassphrase.value = queryKey
    // Strip the key from the URL without reloading
    router.replace({ query: { id: props.id } })
  }

  // If uploadToken is in the URL (from admin URL), save it to memory and strip from URL
  const queryToken = router.currentRoute.value.query.uploadToken
  if (queryToken) {
    setToken(props.id, queryToken)
    router.replace({ query: { id: props.id } })
  }

  // The link can open a file, and start a video or an audio file at a given time
  if (route.query.file) {
    viewedFileId.value = route.query.file
    viewerStartTime.value = parseInt(route.query.t, 10) || 0
  }

  await fetchUpload()

  // Consume pending files from UploadView (if any)
  const pending = consumePendingFiles(props.id)
  if (pending) {
    pendingFiles.value = pending.files
    // Carry passphrase from pending store
    if (pending.passphrase && !e2eePassphrase.value) {
      e2eePassphrase.value = pending.passphrase
    }
    // Shown in the share card
    password.value = pending.password
    // Auto-start uploading
    uploadPendingFiles()
  }

  // If this is an E2EE upload and we don't have the passphrase, prompt the user
  if (upload.value?.e2ee && !e2eePassphrase.value) {
    openPassphraseModal()
  }
})
</script>

<template>
  <UnlockForm v-if="locked" :id="id" @unlocked="onUnlocked" />
  <div v-else class="flex justify-center flex-1 min-h-0 overflow-x-hidden">
    <div class="flex flex-col md:flex-row flex-1 max-w-screen-2xl px-4 sm:px-6 min-h-0 overflow-hidden">
      <!-- Sidebar -->
      <DownloadSidebar
        v-if="upload"
        :upload="{ ...upload, admin: isAdmin }"
        v-model:passphrase="e2eePassphrase"
        :password="password"
        @edit-passphrase="openPassphraseModal"
        @delete-upload="deleteUpload"
        @add-files="triggerAddFiles"
        @show-qr="openQrUpload"
        @create-short-link="createShortLink"
        @error="uploadError = $event" />

      <!-- Loading placeholder sidebar -->
      <aside v-else class="w-full md:w-80 md:shrink-0 p-4">
        <div class="sidebar-section animate-pulse">
          <div class="h-4 bg-surface-700 rounded w-1/2 mb-3" />
          <div class="h-8 bg-surface-700 rounded mb-2" />
          <div class="h-8 bg-surface-700 rounded" />
        </div>
      </aside>

      <!-- Main Content -->
      <main class="flex-1 py-4 md:pl-4 md:pr-0 overflow-y-auto">
      <div class="space-y-4">
        <!-- Loading -->
        <div v-if="loading" class="flex flex-col items-center justify-center py-16">
          <div class="animate-spin rounded-full h-8 w-8 border-2 border-accent-400 border-t-transparent" />
          <span class="mt-4 text-sm text-surface-400">{{ $t('downloadView.loadingUpload') }}</span>
        </div>

        <!-- Error -->
        <ErrorState v-else-if="error" :message="error" @retry="fetchUpload().then(uploadPendingFiles)" />

        <!-- Upload Content -->
        <template v-else-if="upload">
          <!-- Errors that keep the page: failed refresh, upload, delete... -->
          <ErrorBanner v-if="uploadError" :message="uploadError" @dismiss="uploadError = null" />
          <!-- Comment -->
          <div v-if="upload.comments" class="glass-card p-4 animate-fade-in">
            <div class="flex items-center gap-2 mb-2">
              <svg class="w-4 h-4 text-surface-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                      d="M7 8h10M7 12h4m1 8l-4-4H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-3l-4 4z" />
              </svg>
              <h3 class="text-xs font-semibold text-surface-400 uppercase tracking-wider">{{ $t('downloadView.comment') }}</h3>
            </div>
            <div ref="commentsRef" class="prose prose-sm max-w-none" v-html="renderMarkdown(upload.comments)" />
          </div>

          <!-- E2EE Indicator -->
          <div v-if="isE2EE" class="glass-card p-3 flex items-center gap-3 animate-fade-in border-accent-400/30">
            <svg class="w-5 h-5 text-accent-400 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z" />
            </svg>
            <div>
              <span class="text-sm text-accent-400 font-medium">{{ $t('downloadView.e2eeIndicator', { link: '' }) }}<a href="https://age-encryption.org" target="_blank" rel="noopener noreferrer" class="underline hover:text-accent-300 transition-colors">Age</a></span>
              <p class="text-xs text-surface-400 mt-0.5">{{ $t('downloadView.e2eeDecryptInBrowser') }}</p>
            </div>
          </div>

          <!-- Streaming Indicator -->
          <div v-if="upload.stream" class="glass-card p-3 flex items-center gap-3 animate-fade-in border-accent-400/30">
            <svg class="w-5 h-5 text-accent-400 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M13 10V3L4 14h7v7l9-11h-7z" />
            </svg>
            <div>
              <span class="text-sm text-accent-400 font-medium">{{ $t('downloadView.streamingUpload') }}</span>
              <p class="text-xs text-surface-400 mt-0.5">
                {{ $t('downloadView.streamingDescription') }}
              </p>
              <p v-if="config.streamTimeout > 0" class="text-xs text-surface-400 mt-0.5">
                {{ $t('downloadView.streamTimeout', { timeout: streamTimeoutLabel }) }}
              </p>
            </div>
          </div>

          <!-- Decrypting Spinner -->
          <div v-if="isDecrypting" class="flex items-center justify-center py-4">
            <div class="animate-spin rounded-full h-6 w-6 border-2 border-accent-400 border-t-transparent" />
            <span class="ml-3 text-sm text-surface-400">{{ $t('downloadView.decrypting') }}</span>
          </div>

          <!-- File Viewer -->
          <FileViewer v-if="viewedFile"
                      :upload="upload"
                      :file="viewedFile"
                      :files="viewableFiles"
                      :start-time="viewerStartTime"
                      @view="viewFile"
                      @close="viewFile(null)" />

          <!-- File List -->
          <div v-if="activeFiles.length" class="space-y-2">
            <div class="flex items-center justify-between px-1">
              <h3 class="text-sm font-medium text-surface-400">
                <template v-if="isAddingFiles && !upload.stream">
                  {{ $t('downloadView.filesUploaded', { uploaded: uploadedCount, total: totalFiles }, totalFiles) }}
                </template>
                <template v-else>
                  {{ $t('downloadView.filesCount', { count: totalFiles }, totalFiles) }}
                </template>
              </h3>
              <CopyButton
                v-if="fileLinks().length > 1"
                :text="fileLinks().map(f => f.url).join('\n')"
                :label="$t('common.copyAllLinks')"
                size="sm" />
            </div>

            <FileRow v-for="file in activeFiles"
                     :key="file.id"
                     :file="file"
                     :upload="upload"
                     mode="download"
                     :can-remove="canRemoveFiles"
                     :can-view="viewableFiles.includes(file)"
                     :show-downloads="isAdmin"
                     @remove="deleteFile"
                     @show-qr="openQrFile"
                     @view="viewFile(file === viewedFile ? null : file)"
                     @decrypt-download="decryptAndDownload" />
          </div>

          <!-- Pending Files (staged for upload / uploading) -->
          <div v-if="pendingFiles.length" class="space-y-2">
            <div class="flex items-center justify-between px-1">
              <h3 class="text-sm font-medium text-surface-400">
                <template v-if="isAddingFiles && pendingFiles.some(f => f.status === 'error') && !pendingFiles.some(f => f.status === 'uploading' || f.status === 'toUpload')">
                  {{ $t('downloadView.filesFailed', { count: pendingFiles.filter(f => f.status === 'error').length }, pendingFiles.filter(f => f.status === 'error').length) }}
                </template>
                <template v-else-if="isAddingFiles">
                  {{ $t('downloadView.filesLeftToUpload', { count: pendingFiles.filter(f => f.status !== 'uploaded').length }, pendingFiles.filter(f => f.status !== 'uploaded').length) }}
                </template>
                <template v-else>
                  {{ $t('downloadView.filesToAdd', { count: pendingFiles.length }, pendingFiles.length) }}
                </template>
              </h3>
              <div class="flex items-center gap-3">
                <button v-if="isAddingFiles && pendingFiles.some(f => f.status === 'error') && !pendingFiles.some(f => f.status === 'uploading' || f.status === 'toUpload')"
                        class="text-xs text-accent-400 hover:text-accent-300 transition-colors"
                        @click="retryAllFailed">
                  {{ $t('downloadView.retryFailed') }}
                </button>
                <button v-if="isAddingFiles"
                        class="text-xs text-danger-500 hover:text-danger-400 transition-colors"
                        @click="cancelAllUploads">
                  {{ $t('downloadView.cancelAll') }}
                </button>
              </div>
            </div>

            <FileRow v-for="file in pendingFiles"
                     :key="file.reference"
                     :file="file"
                     :mode="isAddingFiles ? 'uploading' : 'upload'"
                     @update-name="name => updateFileName(file, name)"
                     @remove="isAddingFiles ? cancelUploads([file]) : removePendingFile(file)"
                     @cancel="file => cancelUploads([file])"
                     @retry="retryFile" />
          </div>

          <!-- Upload Pending Files Button (only shown when files are staged but not yet uploading) -->
          <div v-if="pendingFiles.length && !isAddingFiles" class="flex justify-end">
            <button class="btn-success px-8 py-3 text-base" @click="uploadPendingFiles">
              <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                      d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" />
              </svg>
              {{ $t('common.upload') }}
            </button>
          </div>

          <!-- Upload progress indicator -->
          <div v-if="isAddingFiles && pendingFiles.some(f => f.status === 'uploading' || f.status === 'toUpload')" class="flex items-center justify-center py-2">
            <div class="animate-spin rounded-full h-4 w-4 border-2 border-accent-400 border-t-transparent" />
            <span class="ml-2 text-xs text-surface-400">{{ $t('downloadView.uploadingFiles') }}</span>
          </div>

          <!-- No files -->
          <div v-if="!activeFiles.length && !pendingFiles.length" class="glass-card p-8 text-center">
            <p class="text-surface-400">{{ $t('downloadView.noFilesInUpload') }}</p>
          </div>


        </template>
      </div>
    </main>

    <!-- Hidden file input for adding files -->
    <input ref="fileInput"
           type="file"
           multiple
           class="hidden"
           @change="onFilesSelected" />

    <!-- QR Code Dialog -->
    <QrCodeDialog v-if="showQr"
                  :title="qrTitle"
                  :url="qrUrl"
                  @close="showQr = false" />

    <!-- Confirm Dialog -->
    <ConfirmDialog v-if="confirmDialog"
                   :title="confirmDialog.title"
                   :message="confirmDialog.message"
                   :confirm-text="confirmDialog.confirmText"
                   @confirm="confirmDialog.onConfirm"
                   @cancel="confirmDialog = null" />

    <!-- Passphrase Modal -->
    <div v-if="showPassphraseModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm"
         @mousedown.self="e2eePassphrase ? (showPassphraseModal = false) : null">
      <div class="glass-card p-6 w-full max-w-sm mx-4 space-y-4 animate-fade-in">
        <div class="flex items-center gap-3">
          <svg class="w-6 h-6 text-accent-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z" />
          </svg>
          <h3 class="text-lg font-medium text-surface-100">{{ $t('downloadView.enterPassphrase') }}</h3>
        </div>
        <p class="text-sm text-surface-400">{{ $t('downloadView.e2eePassphrasePrompt') }}</p>
        <input type="text"
               v-model="passphraseInput"
               class="input-field font-mono text-sm"
               :placeholder="$t('downloadView.passphrasePlaceholder')"
               @keydown.enter="submitPassphrase" />
        <div class="flex justify-end">
          <button class="btn-primary px-4 py-1.5 text-sm"
                  :disabled="!passphraseInput.trim()"
                  @click="submitPassphrase">{{ $t('common.decrypt') }}</button>
        </div>
      </div>
    </div>
    </div>
  </div>
</template>
