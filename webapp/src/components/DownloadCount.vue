<script setup>
import { formatDate } from '../utils.js'

defineProps({
    downloads: { type: Number, default: 0 },
    lastDownloadedAt: { type: String, default: '' },
})
</script>

<template>
  <span class="inline-flex items-center gap-1 shrink-0 text-surface-500 tabular-nums"
        :title="lastDownloadedAt ? `${$t('downloadCount.lastDownload')} ${formatDate(lastDownloadedAt)}` : $t('downloadCount.downloads')">
    <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
            d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4" />
    </svg>
    {{ downloads.toLocaleString() }}
  </span>
</template>
