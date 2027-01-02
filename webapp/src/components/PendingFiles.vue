<script setup>
import FileRow from './FileRow.vue'

defineProps({
  pending: { type: Object, required: true }, // from usePendingFiles()
})
</script>

<template>
  <div v-if="pending.files.length" class="space-y-2">
    <div class="flex items-center justify-between px-1">
      <h3 class="text-sm font-medium text-surface-400">
        <template v-if="pending.allFailed">
          {{ $t('downloadView.filesFailed', { count: pending.files.length }, pending.files.length) }}
        </template>
        <template v-else-if="pending.sending">
          {{ $t('downloadView.filesLeftToUpload', { count: pending.files.length }, pending.files.length) }}
        </template>
        <template v-else>
          {{ $t('downloadView.filesToAdd', { count: pending.files.length }, pending.files.length) }}
        </template>
      </h3>
      <div class="flex items-center gap-3">
        <button v-if="pending.allFailed"
                class="text-xs text-accent-400 hover:text-accent-300 transition-colors"
                @click="pending.retry(pending.files)">
          {{ $t('downloadView.retryFailed') }}
        </button>
        <button v-if="pending.sending"
                class="text-xs text-danger-500 hover:text-danger-400 transition-colors"
                @click="pending.cancel([...pending.files])">
          {{ $t('downloadView.cancelAll') }}
        </button>
      </div>
    </div>

    <FileRow v-for="file in pending.files"
             :key="file.reference"
             :file="file"
             :mode="pending.sending ? 'uploading' : 'upload'"
             @update-name="name => pending.rename(file, name)"
             @remove="pending.sending ? pending.cancel([file]) : pending.remove(file)"
             @cancel="pending.cancel([file])"
             @retry="pending.retry([file])" />
  </div>

  <div v-if="pending.files.length && !pending.sending" class="flex justify-end">
    <button class="btn-success px-8 py-3 text-base" @click="pending.send">
      <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
              d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12" />
      </svg>
      {{ $t('common.upload') }}
    </button>
  </div>

  <div v-if="pending.sending && !pending.allFailed" class="flex items-center justify-center py-2">
    <div class="animate-spin rounded-full h-4 w-4 border-2 border-accent-400 border-t-transparent" />
    <span class="ml-2 text-xs text-surface-400">{{ $t('downloadView.uploadingFiles') }}</span>
  </div>
</template>
