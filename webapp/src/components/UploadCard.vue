<script setup>
import { computed } from 'vue'
import { humanReadableSize, formatDate } from '../utils.js'
import { getFileURL } from '../api.js'
import { getUploadRoute } from '../address.js'
import { markdownFirstLine } from '../markdown.js'
import DownloadCount from './DownloadCount.vue'
import UploadBadges from './UploadBadges.vue'

const props = defineProps({
    upload: { type: Object, required: true },
    tokenLabel: { type: String, default: '' },  // pre-formatted token label
    showUser: { type: Boolean, default: false },
})

const emit = defineEmits(['delete', 'filter-token', 'filter-user'])

const comment = computed(() => markdownFirstLine(props.upload.comments))
</script>

<template>
  <div class="glass-card p-4">
    <div class="flex flex-col lg:flex-row gap-4">
      <!-- Upload meta -->
      <div class="lg:w-1/3 min-w-0 text-sm space-y-1">
        <router-link :to="getUploadRoute(upload)"
           class="font-mono text-accent-400 hover:text-accent-300 transition-colors">
          {{ upload.id }}
        </router-link>
        <p v-if="comment" class="text-surface-200 truncate" :title="comment">{{ comment }}</p>
        <p class="text-surface-500">{{ $t('uploadCard.uploaded') }} {{ formatDate(upload.createdAt) }}</p>
        <p class="text-surface-500">{{ $t('uploadCard.expires') }} {{ upload.expireAt ? formatDate(upload.expireAt) : $t('common.never') }}</p>
        <UploadBadges :upload="upload" size="sm" class="mt-1" />
        <p v-if="showUser && upload.user" class="text-surface-500">
          {{ $t('uploadCard.user') }}
          <button @click="emit('filter-user', upload.user)"
                  class="text-accent-400 hover:text-accent-300 transition-colors">
            {{ upload.user }}
          </button>
        </p>
        <p v-if="upload.token" class="flex gap-1 text-surface-500">
          {{ $t('uploadCard.token') }}
          <button @click="emit('filter-token', upload.token)"
                  :title="tokenLabel || upload.token"
                  class="text-accent-400 hover:text-accent-300 transition-colors truncate">
            {{ tokenLabel || upload.token }}
          </button>
        </p>
      </div>

      <!-- Files -->
      <div class="flex-1 min-w-0 text-sm space-y-1">
        <div v-for="file in (upload.files || [])"
             :key="file.id"
             class="flex items-center justify-between gap-2"
             :class="{ 'opacity-50': file.status !== 'uploaded' }">
          <div class="flex items-center gap-1.5 min-w-0">
            <!-- Status badges -->
            <span v-if="file.status === 'missing'"
                  class="shrink-0 w-4 h-4 rounded-full bg-warning-500/15 text-warning-500 text-[10px] font-bold flex items-center justify-center cursor-default"
                  :title="$t('uploadCard.missing')">m</span>
            <span v-else-if="file.status === 'uploading'"
                  class="shrink-0 w-4 h-4 rounded-full bg-accent-500/15 text-accent-400 text-[10px] font-bold flex items-center justify-center cursor-default"
                  :title="$t('fileRow.uploading')">u</span>
            <span v-else-if="file.status === 'processing'"
                  class="shrink-0 w-4 h-4 rounded-full bg-accent-500/15 text-accent-400 text-[10px] font-bold flex items-center justify-center cursor-default"
                  :title="$t('fileRow.processing')">p</span>
            <span v-else-if="file.status === 'removed'"
                  class="shrink-0 w-4 h-4 rounded-full bg-danger-500/15 text-danger-500 text-[10px] font-bold flex items-center justify-center cursor-default"
                  :title="$t('fileRow.removed')">r</span>
            <span v-else-if="file.status === 'deleted'"
                  class="shrink-0 w-4 h-4 rounded-full bg-danger-500/15 text-danger-500 text-[10px] font-bold flex items-center justify-center cursor-default"
                  :title="$t('fileRow.deleted')">d</span>
            <!-- File name: link for uploaded, strikethrough for deleted/removed, plain otherwise -->
            <a v-if="file.status === 'uploaded'"
               :href="getFileURL(upload, file)"
               class="text-surface-300 hover:text-accent-400 transition-colors truncate">
              {{ file.fileName }}
            </a>
            <span v-else-if="file.status === 'removed' || file.status === 'deleted'"
                  class="text-surface-500 truncate line-through">
              {{ file.fileName }}
            </span>
            <span v-else class="text-surface-500 truncate">
              {{ file.fileName }}
            </span>
          </div>
          <div class="flex items-center gap-3 shrink-0">
            <DownloadCount :downloads="file.downloads" :last-downloaded-at="file.lastDownloadedAt" />
            <span class="w-20 text-right tabular-nums text-surface-500">{{ humanReadableSize(file.fileSize) }}</span>
          </div>
        </div>
        <p v-if="!upload.files || upload.files.length === 0"
           class="text-surface-500 italic">{{ $t('uploadCard.noFiles') }}</p>
      </div>

      <!-- Actions -->
      <div class="lg:w-20 flex lg:flex-col items-center lg:justify-center gap-2">
        <button @click="emit('delete', upload)"
                class="text-xs text-red-400 hover:text-red-300 border border-red-500/30
                       rounded-lg px-3 py-1.5 hover:bg-red-500/10 transition-colors">
          {{ $t('uploadCard.remove') }}
        </button>
      </div>
    </div>
  </div>
</template>
