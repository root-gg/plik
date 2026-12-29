<script setup>
// List of uploads of the Home and Admin pages, with its sort, its filters and its pages.

import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getAdminUploads, getUserUploads, removeUpload } from '../api.js'
import ConfirmDialog from './ConfirmDialog.vue'
import UploadCard from './UploadCard.vue'
import UploadControls from './UploadControls.vue'

const props = defineProps({
    allUsers: { type: Boolean, default: false }, // the uploads of all the users (admins only) instead of mine
    tokenComments: { type: Object, default: () => ({}) }, // shown instead of the tokens, { <token>: 'my laptop' }
})

const emit = defineEmits(['error', 'view-user'])

const route = useRoute()
const router = useRouter()
const { t: $t } = useI18n()

// ── Filters ──
// They are in the address, like /#/admin/uploads?user=local:bob&sort=size&oneShot=true
// A click changes the address, and the list loads when the address changes.

// Never in the address: a token is a secret, and addresses are shared and stay in the browser history
const token = defineModel('token', { type: String, required: true })

const BADGES = ['oneShot', 'removable', 'stream', 'extendTTL', 'password', 'e2ee']

const filters = computed(() => ({
    user: props.allUsers ? route.query.user : '',
    token: token.value,
    sort: route.query.sort || 'date',
    order: route.query.order || 'desc',
    ...Object.fromEntries(BADGES.map(badge => [badge, route.query[badge] === 'true'])),
}))

/** setFilter('sort', 'size') adds ?sort=size to the address, a default value is removed from it */
function setFilter(name, value) {
    const isDefault = !value || value === 'date' || value === 'desc'
    router.push({ query: { ...route.query, [name]: isDefault ? undefined : value } })
}

// The uploads of a token are all from one user: another user would show nothing
watch(() => filters.value.user, user => { if (user) token.value = '' })

// ── Uploads ──
const list = ref(null)

/** Starts a new list. A late answer goes to the old one, that is no longer shown. */
function loadUploads() {
    list.value = { uploads: [], total: null, after: null, loading: false }
    loadNextPage()
}

async function loadNextPage() {
    const current = list.value
    const getUploads = props.allUsers ? getAdminUploads : getUserUploads
    current.loading = true
    try {
        const { results, total, after } = await getUploads({ ...filters.value, after: current.after, limit: 50 })
        current.uploads.push(...results)
        current.total = total
        current.after = after
    } catch {
        emit('error', $t('uploadList.failedToLoadUploads'))
    } finally {
        current.loading = false
    }
}

watch(filters, loadUploads, { immediate: true })

defineExpose({ loadUploads }) // to call after deleting uploads from elsewhere

// ── Delete ──
const uploadToDelete = ref(null)

async function deleteUpload() {
    const { id, uploadToken } = uploadToDelete.value
    try {
        await removeUpload(id, uploadToken)
        list.value.uploads = list.value.uploads.filter(upload => upload.id !== id)
        list.value.total--
    } catch {
        emit('error', $t('uploadList.failedToDeleteUpload'))
    }
    uploadToDelete.value = null
}
</script>

<template>
  <UploadControls :filters="filters" @set-filter="setFilter">
    <template #active-filters v-if="filters.user || token">
      <div class="flex flex-wrap items-center gap-3">
        <div v-if="filters.user" class="flex items-center gap-1.5 text-surface-300">
          <svg class="w-3.5 h-3.5 text-accent-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z" />
          </svg>
          user: <span class="font-mono text-accent-400">{{ filters.user }}</span>
          <button @click="emit('view-user', filters.user)"
                  class="text-surface-400 hover:text-accent-400 transition-colors"
                  :title="$t('uploadList.viewUserInUsersTab')">🔍</button>
          <button @click="setFilter('user', '')" class="text-surface-500 hover:text-surface-100">×</button>
        </div>
        <div v-if="token" class="flex items-center gap-1.5 text-surface-300">
          <svg class="w-3.5 h-3.5 text-accent-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                  d="M3 4a1 1 0 011-1h16a1 1 0 011 1v2.586a1 1 0 01-.293.707l-6.414 6.414a1 1 0 00-.293.707V17l-4 4v-6.586a1 1 0 00-.293-.707L3.293 7.293A1 1 0 013 6.586V4z" />
          </svg>
          token: <span class="font-mono text-accent-400 truncate max-w-[20ch] inline-block align-bottom" :title="token">{{ token }}</span>
          <button @click="token = ''" class="text-surface-500 hover:text-surface-100">×</button>
        </div>
      </div>
    </template>
  </UploadControls>

  <p v-if="list.total > 0" class="text-xs text-surface-500 mb-2">
    {{ $t('uploadList.showingUploadsOf', { shown: list.uploads.length, total: list.total }) }}
  </p>

  <div v-if="list.uploads.length === 0" class="text-center py-12 text-surface-500">
    {{ list.loading ? $t('uploadList.loadingUploads') : $t('uploadList.noUploads') }}
  </div>

  <div class="space-y-3">
    <UploadCard v-for="upload in list.uploads" :key="upload.id"
                :upload="upload"
                :token-label="tokenComments[upload.token]"
                :show-user="allUsers"
                @delete="uploadToDelete = upload"
                @filter-token="token = $event"
                @filter-user="setFilter('user', $event)" />
  </div>

  <button v-if="list.after"
          @click="loadNextPage"
          class="w-full glass-card mt-4 p-3 text-sm text-surface-400 hover:text-surface-100
                 hover:bg-surface-700/30 transition-colors text-center"
          :disabled="list.loading">
    {{ list.loading ? $t('common.loading') : $t('uploadList.loadMoreUploads') }}
  </button>

  <ConfirmDialog v-if="uploadToDelete"
                 :message="$t('uploadList.deleteUploadConfirm', { id: uploadToDelete.id })"
                 @confirm="deleteUpload"
                 @cancel="uploadToDelete = null" />
</template>
