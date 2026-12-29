<script setup>
// Shows the content of a file, with buttons and keys to go to the previous and next ones
import { ref, computed, watch, nextTick, onMounted, onUnmounted, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { fetchFile, getPreviewURL } from '../api.js'
import { getUploadURL } from '../address.js'
import { renderMarkdown } from '../markdown.js'
import { isMarkdownFile, isImageFile, isVideoFile, isAudioFile, charsetFromContentType } from '../utils.js'
import CopyButton from './CopyButton.vue'
import MarkdownTabs from './MarkdownTabs.vue'
const CodeEditor = defineAsyncComponent(() => import('./CodeEditor.vue'))

const props = defineProps({
  upload: { type: Object, required: true },
  file: { type: Object, required: true },
  files: { type: Array, required: true },      // all the files that can be shown
  startTime: { type: Number, default: null },  // play the video or the audio from there, in seconds
})

const emit = defineEmits(['view', 'close'])
const { t: $t } = useI18n()

const ICONS = {
  image: 'M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z',
  video: 'M15 10l4.553-2.276A1 1 0 0121 8.618v6.764a1 1 0 01-1.447.894L15 14M5 18h8a2 2 0 002-2V8a2 2 0 00-2-2H5a2 2 0 00-2 2v8a2 2 0 002 2z',
  audio: 'M9 19V6l12-3v13M9 19c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zm12-3c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zM9 10l12-3',
  text: 'M10 20l4-16m4 4l4 4-4 4M6 16l-4-4 4-4',
}

const kind = computed(() => {
  if (isImageFile(props.file)) return 'image'
  if (isVideoFile(props.file)) return 'video'
  if (isAudioFile(props.file)) return 'audio'
  return 'text'
})
const isMedia = computed(() => kind.value === 'video' || kind.value === 'audio')
const isMarkdown = computed(() => isMarkdownFile(props.file))

const panel = ref(null)
const content = ref('') // of a text
const loading = ref(false)
const error = ref(null)
const markdownTab = ref('preview') // 'code' | 'preview'
const mediaTime = ref(0)

const renderedMarkdown = computed(() => markdownTab.value === 'preview' && content.value ? renderMarkdown(content.value) : '')

watch(() => props.file.id, async (id) => {
  content.value = ''
  error.value = null
  markdownTab.value = 'preview'
  mediaTime.value = 0
  loading.value = kind.value === 'text' // The browser gets the others by itself

  if (loading.value) {
    let text = ''
    let message = null
    try {
      const resp = await fetchFile(props.upload, getPreviewURL(props.upload, props.file))
      // resp.text() always takes UTF-8
      text = new TextDecoder(charsetFromContentType(resp.headers.get('Content-Type'))).decode(await resp.arrayBuffer())
    } catch (err) {
      message = err.message
    }
    if (props.file.id !== id) return // Another file was opened in the meantime
    content.value = text
    error.value = message
    loading.value = false
  }

  await nextTick()
  panel.value?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
}, { immediate: true })

// Start at the time of the link. Browsers only let a page play by itself without sound.
function onMediaLoaded({ target }) {
  if (props.startTime === null) return
  target.currentTime = props.startTime
  target.muted = true
  target.play().then(() => { target.muted = false }).catch(() => {})
}

const linkAtTime = computed(() => {
  const t = Math.floor(mediaTime.value)
  return getUploadURL(props.upload, { file: props.file.id, ...(t > 0 && { t }) })
})

const index = computed(() => props.files.findIndex(f => f.id === props.file.id))
const previous = computed(() => props.files[index.value - 1])
const next = computed(() => props.files[index.value + 1])

function onKeydown(e) {
  // Not when the visitor is typing
  if (['INPUT', 'TEXTAREA'].includes(e.target.tagName) || e.target.isContentEditable) return
  if (e.key === 'ArrowLeft' && previous.value) emit('view', previous.value)
  else if (e.key === 'ArrowRight' && next.value) emit('view', next.value)
  else if (e.key === 'Escape') emit('close')
  else return
  e.preventDefault()
}
onMounted(() => document.addEventListener('keydown', onKeydown))
onUnmounted(() => document.removeEventListener('keydown', onKeydown))
</script>

<template>
  <div ref="panel" id="file-viewer-panel" class="glass-card overflow-hidden animate-fade-in">
    <div class="flex items-center justify-between border-b border-surface-700/50 px-4 py-2">
      <div class="flex items-center gap-2">
        <svg class="w-4 h-4 text-accent-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" :d="ICONS[kind]" />
        </svg>
        <span class="text-sm font-medium text-surface-200">{{ file.fileName }}</span>
      </div>
      <div class="flex items-center gap-1">
        <CopyButton v-if="content" :text="content" :label="$t('common.copy')" />
        <CopyButton v-if="isMedia" :text="linkAtTime" :label="$t('downloadView.copyLinkAtTime')" />
        <template v-if="files.length > 1">
          <button class="p-1 transition-colors"
                  :class="previous ? 'text-surface-400 hover:text-surface-100' : 'text-surface-700 cursor-default'"
                  :disabled="!previous"
                  :title="$t('downloadView.previousFile')"
                  @click="$emit('view', previous)">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7" />
            </svg>
          </button>
          <span class="text-xs text-surface-500 tabular-nums min-w-8 text-center">{{ index + 1 }}/{{ files.length }}</span>
          <button class="p-1 transition-colors"
                  :class="next ? 'text-surface-400 hover:text-surface-100' : 'text-surface-700 cursor-default'"
                  :disabled="!next"
                  :title="$t('downloadView.nextFile')"
                  @click="$emit('view', next)">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7" />
            </svg>
          </button>
        </template>
        <button class="p-1 text-surface-400 hover:text-surface-100 transition-colors"
                :title="$t('downloadView.closeViewer')"
                @click="$emit('close')">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12" />
          </svg>
        </button>
      </div>
    </div>

    <div v-if="loading" class="flex items-center justify-center py-8">
      <div class="animate-spin rounded-full h-6 w-6 border-2 border-accent-400 border-t-transparent" />
      <span class="ml-3 text-sm text-surface-400">{{ $t('downloadView.loadingFileContent') }}</span>
    </div>
    <div v-else-if="error" class="p-4 text-sm text-danger-500">{{ error }}</div>
    <div v-else-if="kind === 'image'" class="p-4 flex items-center justify-center bg-surface-900/50">
      <img :src="getPreviewURL(upload, file)" :alt="file.fileName" class="max-w-full max-h-[70vh] object-contain rounded" />
    </div>
    <div v-else-if="isMedia" class="p-4 flex items-center justify-center bg-surface-900/50">
      <component :is="kind"
                 :key="file.id"
                 :src="getPreviewURL(upload, file)"
                 controls
                 preload="metadata"
                 :class="kind === 'video' ? 'max-w-full max-h-[70vh] rounded' : 'w-full max-w-lg'"
                 @timeupdate="mediaTime = $event.target.currentTime"
                 @loadedmetadata="onMediaLoaded" />
    </div>
    <MarkdownTabs v-else-if="isMarkdown" v-model="markdownTab" :rendered-html="renderedMarkdown">
      <div class="p-2">
        <CodeEditor :model-value="content" :filename="file.fileName" readonly />
      </div>
    </MarkdownTabs>
    <div v-else class="p-2">
      <CodeEditor :model-value="content" :filename="file.fileName" readonly />
    </div>
  </div>
</template>
