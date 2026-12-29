<script setup>
import { ref, onMounted, computed, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { auth, logout } from '../authStore.js'
import { config, isFeatureEnabled } from '../config.js'
import ErrorBanner from '../components/ErrorBanner.vue'
import {
    deleteUserUploads,
    getUserTokens, createToken, revokeToken,
    deleteAccount, updateUser, getUserStatistics
} from '../api.js'
import {
    humanReadableSize, quotaLabel, ttlLabel,
    formatDate, buildEditForm, buildEditPayload,
} from '../utils.js'
import CopyButton from '../components/CopyButton.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import EditUserModal from '../components/EditUserModal.vue'
import UploadList from '../components/UploadList.vue'

const router = useRouter()
const route = useRoute()
const { t: $t } = useI18n()

// ── Uploads ──
const uploadList = ref(null)
const tokenFilter = ref('') // show only the uploads of this token

// ── Tokens ──
const tokens = ref([])
const tokensCursor = ref(null)
const tokensLoading = ref(false)
const newTokenComment = ref('')

// ── Confirmation state ──
const confirm = ref(null) // { message, action }

// ── Edit account ──
const showEditAccount = ref(false)
const editForm = ref({})
const editSaving = ref(false)
const editError = ref('')
const error = ref(null)
const successMessage = ref('')

// ── Helpers ──

const editTTLUnit = ref(60)

// ── Stats ──
const userStats = ref(null)
const statsLoading = ref(false)

async function loadUserStats() {
    statsLoading.value = true
    try {
        userStats.value = await getUserStatistics()
    } catch (e) {
        error.value = $t('homeView.failedToLoadStats')
    } finally {
        statsLoading.value = false
    }
}

// Effective default TTL = min(config.defaultTTL, user.maxTTL) when user has a limit
const effectiveDefaultTTL = computed(() => {
    const cfgTTL = config.defaultTTL || 0
    const userMaxTTL = auth.user?.maxTTL || 0
    if (userMaxTTL > 0 && cfgTTL > 0) return Math.min(cfgTTL, userMaxTTL)
    if (userMaxTTL > 0) return userMaxTTL
    return cfgTTL
})

// Comment of each token, shown on its uploads
const tokenComments = computed(() => Object.fromEntries(tokens.value.map(({ token, comment }) => [token, comment])))

// ── Uploads API ──
async function handleDeleteAllUploads() {
    const label = tokenFilter.value ? $t('homeView.allUploadsForToken', { token: tokenFilter.value }) : $t('homeView.allYourUploads')
    confirm.value = {
        message: $t('homeView.deleteAllUploadsConfirm', { label }),
        action: async () => {
            try {
                await deleteUserUploads(tokenFilter.value)
                uploadList.value?.loadUploads()
            } catch (err) {
                error.value = $t('homeView.failedToDeleteUploads')
            }
            confirm.value = null
        }
    }
}

// ── Tokens API ──
async function loadTokens(more = false) {
    tokensLoading.value = true
    try {
        const opts = { limit: 50 }
        if (more && tokensCursor.value) opts.after = tokensCursor.value
        const data = await getUserTokens(opts)
        if (more) {
            tokens.value = [...tokens.value, ...data.results]
        } else {
            tokens.value = data.results || []
        }
        tokensCursor.value = data.after || null
    } catch (err) {
        error.value = $t('homeView.failedToLoadTokens')
    } finally {
        tokensLoading.value = false
    }
}

async function handleCreateToken() {
    try {
        const token = await createToken(newTokenComment.value.trim() || undefined)
        tokens.value = [token, ...tokens.value]
        newTokenComment.value = ''
    } catch (err) {
        error.value = $t('homeView.failedToCreateToken')
    }
}

async function handleDeleteTokenUploads(token) {
    const label = token.comment || token.token
    confirm.value = {
        message: $t('homeView.deleteTokenUploadsConfirm', { label }),
        action: async () => {
            try {
                const result = await deleteUserUploads(token.token)
                confirm.value = null
                // Show feedback (backend returns "X uploads removed")
                successMessage.value = typeof result === 'string' ? result : $t('homeView.uploadsRemoved')
                setTimeout(() => { successMessage.value = '' }, 3000)
            } catch (err) {
                confirm.value = null
                error.value = $t('homeView.failedToDeleteTokenUploads')
            }
        }
    }
}

async function handleRevokeToken(token) {
    confirm.value = {
        message: $t('homeView.revokeTokenConfirm', { token: token.token }),
        action: async () => {
            try {
                await revokeToken(token.token)
                tokens.value = tokens.value.filter(t => t.token !== token.token)
            } catch (err) {
                error.value = $t('homeView.failedToRevokeToken')
            }
            confirm.value = null
        }
    }
}

// ── Account ──
async function handleLogout() {
    try {
        await logout()
        router.push('/')
    } catch (err) {
        error.value = err.message
    }
}

async function handleDeleteAccount() {
    confirm.value = {
        message: $t('homeView.deleteAccountConfirm'),
        action: async () => {
            try {
                await deleteAccount()
                await logout()
                router.push('/')
            } catch (err) {
                error.value = $t('homeView.failedToDeleteAccount')
            }
            confirm.value = null
        }
    }
}

function openEditAccount() {
    const { form, ttlUnit } = buildEditForm(auth.user)
    editForm.value = form
    editTTLUnit.value = ttlUnit
    editError.value = ''
    showEditAccount.value = true
}

async function saveEditAccount() {
    editSaving.value = true
    editError.value = ''
    try {
        const payload = buildEditPayload(editForm.value, editTTLUnit.value)
        const updated = await updateUser(payload)
        Object.assign(auth.user, updated)
        showEditAccount.value = false
    } catch (err) {
        editError.value = err.message || 'Failed to save'
    } finally {
        editSaving.value = false
    }
}

// ── Display switching (via route path) ──
const display = computed(() => route.params.tab || 'stats')

function showStats() {
    router.push('/home/stats')
}

/** Uploads of a token, or all of them */
function showUploads(token = '') {
    tokenFilter.value = token
    router.push('/home/uploads')
}

function showTokens() {
    router.push('/home/tokens')
}

watch(display, tab => {
    if (tab === 'stats') {
        loadUserStats()
    } else if (tab === 'tokens' && isFeatureEnabled('api_tokens')) {
        loadTokens()
    }
})

// ── Init ──
onMounted(() => {
    if (isFeatureEnabled('api_tokens')) {
        loadTokens() // for the tokens tab, and for the comments of the tokens in the uploads tab
    }
    if (display.value === 'stats') {
        loadUserStats()
    }
})
</script>

<template>
  <div class="w-full max-w-screen-2xl mx-auto px-4 sm:px-6 py-6">
    <div class="flex flex-col md:flex-row gap-6">

      <!-- ═══════ Sidebar ═══════ -->
      <aside class="w-full md:w-72 shrink-0 space-y-4">

        <!-- User Info Card -->
        <div class="glass-card p-5 text-center space-y-3">
          <div class="w-14 h-14 rounded-full bg-accent-500/20 flex items-center justify-center mx-auto overflow-hidden">
            <img v-if="auth.user?.profilePicture"
                 :src="auth.user.profilePicture"
                 alt="Profile"
                 class="w-full h-full object-cover"
                 referrerpolicy="no-referrer" />
            <svg v-else class="w-7 h-7 text-accent-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z" />
            </svg>
          </div>
          <div>
            <p class="text-surface-200 font-medium">{{ auth.user?.login || auth.user?.name }}</p>
            <p class="text-xs text-surface-500">{{ auth.user?.provider }}</p>
            <p v-if="auth.user?.name" class="text-xs text-surface-400 mt-1">{{ auth.user.name }}</p>
            <p v-if="auth.user?.email" class="text-xs text-surface-400">{{ auth.user.email }}</p>
            <span v-if="auth.user?.admin"
                  class="inline-block mt-1 text-xs bg-emerald-500/20 text-emerald-400 px-2 py-0.5 rounded-full">
              admin
            </span>
          </div>
        </div>

        <!-- Nav Buttons -->
        <div class="glass-card p-2 space-y-1">
          <button @click="showStats"
                  :class="display === 'stats'
                    ? 'bg-accent-500/10 text-accent-400 border-l-2 border-accent-400'
                    : 'text-surface-300 hover:text-surface-100 hover:bg-surface-700/50 border-l-2 border-transparent'"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z" />
            </svg>
            {{ $t('homeView.stats') }}
          </button>

          <button @click="showUploads()"
                  :class="display === 'uploads'
                    ? 'bg-accent-500/10 text-accent-400 border-l-2 border-accent-400'
                    : 'text-surface-300 hover:text-surface-100 hover:bg-surface-700/50 border-l-2 border-transparent'"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M3 7v10a2 2 0 002 2h14a2 2 0 002-2V9a2 2 0 00-2-2h-6l-2-2H5a2 2 0 00-2 2z" />
            </svg>
            {{ $t('homeView.uploads') }}
          </button>

          <button v-if="isFeatureEnabled('api_tokens')"
                  @click="showTokens"
                  :class="display === 'tokens'
                    ? 'bg-accent-500/10 text-accent-400 border-l-2 border-accent-400'
                    : 'text-surface-300 hover:text-surface-100 hover:bg-surface-700/50 border-l-2 border-transparent'"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M15 7a2 2 0 012 2m4 0a6 6 0 01-7.743 5.743L11 17H9v2H7v2H4a1 1 0 01-1-1v-2.586a1 1 0 01.293-.707l5.964-5.964A6 6 0 1121 9z" />
            </svg>
            {{ $t('homeView.tokens') }}
          </button>
        </div>

        <!-- Account Actions -->
        <div class="glass-card p-2 space-y-1">
          <button @click="handleLogout"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm
                         text-surface-300 hover:text-surface-100 hover:bg-surface-700/50 transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1" />
            </svg>
            {{ $t('homeView.signOut') }}
          </button>

          <button v-if="auth.user?.provider === 'local'"
                  @click="openEditAccount"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm
                         text-surface-300 hover:text-surface-100 hover:bg-surface-700/50 transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
            </svg>
            {{ $t('homeView.editAccount') }}
          </button>

          <button v-if="display === 'uploads'"
                  @click="handleDeleteAllUploads"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm
                         text-red-400/70 hover:text-red-400 hover:bg-red-500/10 transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
            </svg>
            {{ $t('homeView.deleteUploads') }}
          </button>

          <button v-if="isFeatureEnabled('delete_account')"
                  @click="handleDeleteAccount"
                  class="w-full py-2.5 rounded-lg flex items-center gap-3 px-3 text-sm
                         text-red-400/70 hover:text-red-400 hover:bg-red-500/10 transition-colors">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2"
                    d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-2.5L13.732 4c-.77-.833-1.964-.833-2.732 0L4.082 16.5c-.77.833.192 2.5 1.732 2.5z" />
            </svg>
            {{ $t('homeView.deleteAccount') }}
          </button>
        </div>
      </aside>

      <!-- ═══════ Main Content ═══════ -->
      <main class="flex-1 min-w-0">

        <!-- Error Banner -->
        <ErrorBanner v-if="error" :message="error" @dismiss="error = null" class="mb-4" />
        <div v-if="successMessage"
             class="mb-4 px-4 py-2.5 rounded-xl bg-green-500/15 border border-green-500/30
                    text-emerald-500 text-sm flex items-center gap-2">
          <svg class="w-4 h-4 shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7" />
          </svg>
          {{ successMessage }}
        </div>

        <!-- ─── Stats View ─── -->
        <template v-if="display === 'stats'">
          <div v-if="statsLoading" class="text-center py-12 text-surface-500">{{ $t('homeView.loadingStats') }}</div>

          <div v-else class="space-y-4">
            <!-- User Configuration -->
            <div class="glass-card p-5">
              <h3 class="text-sm text-surface-400 uppercase tracking-wider mb-4">{{ $t('homeView.userConfiguration') }}</h3>
              <div class="grid grid-cols-2 sm:grid-cols-4 gap-4 text-center">
                <div>
                  <p class="text-xs text-surface-500">{{ $t('homeView.maxFileSize') }}</p>
                  <p class="text-surface-200 font-medium">{{ quotaLabel(auth.user?.maxFileSize, $t) }}</p>
                  <p v-if="!auth.user?.maxFileSize && config.maxFileSize" class="text-xs text-surface-500">({{ quotaLabel(config.maxFileSize, $t) }})</p>
                </div>
                <div>
                  <p class="text-xs text-surface-500">{{ $t('homeView.maxUserSize') }}</p>
                  <p class="text-surface-200 font-medium">{{ quotaLabel(auth.user?.maxUserSize, $t) }}</p>
                  <p v-if="!auth.user?.maxUserSize && config.maxUserSize" class="text-xs text-surface-500">({{ quotaLabel(config.maxUserSize, $t) }})</p>
                </div>
                <div>
                  <p class="text-xs text-surface-500">{{ $t('homeView.defaultTTL') }}</p>
                  <p class="text-surface-200 font-medium">{{ ttlLabel(effectiveDefaultTTL, $t) }}</p>
                </div>
                <div>
                  <p class="text-xs text-surface-500">{{ $t('homeView.maxTTL') }}</p>
                  <p class="text-surface-200 font-medium">{{ ttlLabel(auth.user?.maxTTL, $t) }}</p>
                  <p v-if="!auth.user?.maxTTL && config.maxTTL" class="text-xs text-surface-500">({{ ttlLabel(config.maxTTL, $t) }})</p>
                </div>
              </div>
            </div>

            <!-- User Statistics -->
            <div class="glass-card p-5">
              <h3 class="text-sm text-surface-400 uppercase tracking-wider mb-4">{{ $t('homeView.userStatistics') }}</h3>
              <div v-if="userStats" class="grid grid-cols-3 gap-6 text-center">
                <div>
                  <p class="text-2xl font-bold text-surface-200">{{ userStats.uploads.toLocaleString() }}</p>
                  <p class="text-xs text-surface-500">{{ $t('homeView.uploads') }}</p>
                </div>
                <div>
                  <p class="text-2xl font-bold text-surface-200">{{ userStats.files.toLocaleString() }}</p>
                  <p class="text-xs text-surface-500">{{ $t('homeView.files') }}</p>
                </div>
                <div>
                  <p class="text-2xl font-bold text-surface-200">{{ humanReadableSize(userStats.totalSize) }}</p>
                  <p class="text-xs text-surface-500">{{ $t('homeView.totalSize') }}</p>
                </div>
              </div>
              <p v-else class="text-sm text-surface-500 text-center py-2">{{ $t('homeView.noStatsAvailable') }}</p>
            </div>
          </div>
        </template>

        <!-- ─── Uploads View ─── -->
        <UploadList v-if="display === 'uploads'"
                    ref="uploadList"
                    v-model:token="tokenFilter"
                    :token-comments="tokenComments"
                    @error="error = $event" />

        <!-- ─── Tokens View ─── -->
        <template v-if="display === 'tokens' && isFeatureEnabled('api_tokens')">

          <!-- Create token -->
          <div class="glass-card p-4 mb-4 space-y-3">
            <p class="text-sm text-surface-400 text-center">
              {{ $t('homeView.tokenDescription', { config: '~/.plikrc' }) }}
            </p>
            <div class="flex gap-2">
              <input type="text"
                     v-model="newTokenComment"
                     class="input-field flex-1"
                     :placeholder="$t('homeView.commentOptional')"
                     @keyup.enter="handleCreateToken" />
              <button @click="handleCreateToken"
                      class="btn-primary px-4 text-sm whitespace-nowrap">
                {{ $t('homeView.createToken') }}
              </button>
            </div>
          </div>

          <!-- Loading -->
          <div v-if="tokensLoading && tokens.length === 0"
               class="text-center py-12 text-surface-500">
            {{ $t('homeView.loadingTokens') }}
          </div>

          <!-- Empty state -->
          <div v-else-if="tokens.length === 0"
               class="text-center py-8 text-surface-500">
            {{ $t('homeView.noTokensYet') }}
          </div>

          <!-- Token list -->
          <div class="space-y-2">
            <div v-for="token in tokens" :key="token.token"
                 class="glass-card p-4 flex flex-col sm:flex-row items-start sm:items-center gap-3">
              <!-- Token value -->
              <div class="flex-1 min-w-0 space-y-1">
                <p v-if="token.comment" class="text-sm text-surface-200 truncate">{{ token.comment }}</p>
                <div class="flex items-center gap-2">
                  <button @click="showUploads(token.token)"
                          class="font-mono text-xs text-accent-400/70 hover:text-accent-300 transition-colors
                                 truncate text-left"
                          :title="$t('homeView.showUploadsForToken')">
                    {{ token.token }}
                  </button>
                  <CopyButton :text="token.token" size="sm" />
                </div>
              </div>
              <!-- Created date -->
              <span class="text-xs text-surface-500 shrink-0">{{ formatDate(token.createdAt) }}</span>
              <!-- Revoke -->
              <button @click="handleDeleteTokenUploads(token)"
                      class="text-xs text-orange-400 hover:text-orange-300
                             border border-orange-500/30
                             rounded-lg px-3 py-1.5 hover:bg-amber-500/10 transition-colors shrink-0"
                      :title="$t('homeView.deleteTokenUploads')">
                {{ $t('homeView.deleteTokenUploads') }}
              </button>
              <button @click="handleRevokeToken(token)"
                      class="text-xs text-red-400 hover:text-red-300 border border-red-500/30
                             rounded-lg px-3 py-1.5 hover:bg-red-500/10 transition-colors shrink-0">
                {{ $t('homeView.revokeToken') }}
              </button>
            </div>
          </div>

          <!-- Load more -->
          <div v-if="tokensCursor" class="mt-4">
            <button @click="loadTokens(true)"
                    class="w-full glass-card p-3 text-sm text-surface-400 hover:text-surface-100
                           hover:bg-surface-700/30 transition-colors text-center"
                    :disabled="tokensLoading">
              {{ tokensLoading ? $t('common.loading') : $t('homeView.loadMoreTokens') }}
            </button>
          </div>
        </template>
      </main>
    </div>

    <!-- ═══════ Confirm Dialog ═══════ -->
    <ConfirmDialog v-if="confirm"
                   :message="confirm.message"
                   @confirm="confirm.action()"
                   @cancel="confirm = null" />
    <!-- ═══════ Edit Account Modal ═══════ -->
    <EditUserModal v-model="showEditAccount"
                   v-model:form="editForm"
                   v-model:ttl-unit="editTTLUnit"
                   :error="editError"
                   :saving="editSaving"
                   :title="$t('homeView.editAccountTitle')"
                   :quota-header="$t('homeView.adminSettings')"
                   :show-quotas="auth.user?.admin"
                   @save="saveEditAccount" />
  </div>
</template>
