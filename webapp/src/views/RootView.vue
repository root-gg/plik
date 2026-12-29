<template>
  <!-- The key gives each upload its own view: nothing is kept from the previous one -->
  <DownloadView v-if="uploadId" :id="uploadId" :key="uploadId" />
  <UploadView v-else />
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import UploadView from './UploadView.vue'
import DownloadView from './DownloadView.vue'

const route = useRoute()

const uploadId = computed(() => route.query.id)
</script>
