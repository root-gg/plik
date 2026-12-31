<script setup>
import { ref } from 'vue'
import { auth } from '../authStore.js'
import { config } from '../config.js'
import { clampQuota, filterQuotaInput, defaultSizeHint, defaultTTLHint, TTL_UNITS, userToForm, formToUser } from '../utils.js'

// Dialog to edit a user, or to create one. Show it with v-if: it reads the user when it opens.
const props = defineProps({
    user: { type: Object, default: undefined },   // undefined to create one
    title: { type: String, required: true },
    quotaHeader: { type: String, default: '' },   // title of the quotas, without it they are hidden
    save: { type: Function, required: true },     // sends the user to the server, the form shows its error
})

const emit = defineEmits(['close'])

const form = ref(userToForm(props.user))
const changePassword = ref(!props.user)
const saving = ref(false)
const error = ref('')

async function submit() {
    saving.value = true
    error.value = ''
    try {
        await props.save(formToUser(form.value))
        emit('close')
    } catch (err) {
        error.value = err.message
    } finally {
        saving.value = false
    }
}
</script>

<template>
  <Teleport to="body">
    <div class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4"
         @mousedown.self="$emit('close')">
      <div class="glass-card p-4 sm:p-6 max-w-md w-full space-y-5 animate-fade-in max-h-[90vh] overflow-y-auto">
        <h2 class="text-lg font-semibold text-surface-200">{{ title }}</h2>

        <!-- Provider & Login (only chosen at the creation) -->
        <div class="grid grid-cols-2 gap-4">
          <div>
            <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.provider') }}</label>
            <div v-if="user" class="input-field bg-surface-800/50 text-surface-400 cursor-not-allowed">{{ form.provider }}</div>
            <select v-else v-model="form.provider" class="input-field w-full">
              <option v-for="provider in ['local', 'google', 'github', 'ovh', 'oidc']" :key="provider">{{ provider }}</option>
            </select>
          </div>
          <div>
            <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.login') }}</label>
            <div v-if="user" class="input-field bg-surface-800/50 text-surface-400 cursor-not-allowed">{{ form.login }}</div>
            <input v-else type="text" v-model="form.login" class="input-field w-full" :placeholder="form.provider === 'local' ? $t('adminView.loginPlaceholder') : ''" />
          </div>
        </div>

        <!-- Name -->
        <div>
          <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.name') }}</label>
          <input type="text" v-model="form.name" class="input-field w-full" :placeholder="$t('adminView.optional')" />
        </div>

        <!-- Email -->
        <div>
          <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.email') }}</label>
          <input type="email" v-model="form.email" class="input-field w-full" :placeholder="$t('adminView.optional')" />
        </div>

        <!-- Password (local only) -->
        <template v-if="form.provider === 'local'">
          <button v-if="!changePassword" @click="changePassword = true" class="btn-ghost w-full border border-surface-700">
            {{ $t('editUser.changePassword') }}
          </button>
          <template v-else>
            <!-- Tells the browser whose passwords these are, or it takes the email for the login -->
            <input type="text" autocomplete="username" :value="form.login" class="hidden" />
            <!-- Admins don't need the current password of another user -->
            <div v-if="user && user.id === auth.originalUser?.id">
              <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.currentPassword') }}</label>
              <input type="password" autocomplete="current-password" v-model="form.currentPassword"
                     class="input-field w-full" :placeholder="$t('editUser.currentPassword')" />
            </div>
            <div>
              <label class="block text-xs text-surface-500 mb-1">{{ user ? $t('editUser.newPassword') : $t('editUser.password') }}</label>
              <input type="password" autocomplete="new-password" v-model="form.password"
                     class="input-field w-full" :placeholder="user ? $t('editUser.newPassword') : $t('adminView.passwordPlaceholder')" />
            </div>
          </template>
        </template>

        <!-- Quotas -->
        <div v-if="quotaHeader" class="border-t border-surface-700/50 pt-4 space-y-4">
          <p class="text-xs text-surface-500 uppercase tracking-wider">{{ quotaHeader }}</p>
          <div class="grid grid-cols-2 gap-4">
            <div>
              <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.maxFileSizeGB') }}</label>
              <input type="text" inputmode="decimal" v-model="form.maxFileSize"
                     @input="form.maxFileSize = filterQuotaInput($event.target.value, true)"
                     @blur="form.maxFileSize = clampQuota(form.maxFileSize)"
                     class="input-field w-full" />
              <p class="text-xs text-surface-600 mt-0.5">{{ defaultSizeHint(config.maxFileSize, $t) }}</p>
            </div>
            <div>
              <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.maxUserSizeGB') }}</label>
              <input type="text" inputmode="decimal" v-model="form.maxUserSize"
                     @input="form.maxUserSize = filterQuotaInput($event.target.value, true)"
                     @blur="form.maxUserSize = clampQuota(form.maxUserSize)"
                     class="input-field w-full" />
              <p class="text-xs text-surface-600 mt-0.5">{{ defaultSizeHint(config.maxUserSize, $t) }}</p>
            </div>
          </div>
          <div>
            <label class="block text-xs text-surface-500 mb-1">{{ $t('editUser.maxTTL') }}</label>
            <div class="flex gap-2">
              <input type="text" inputmode="numeric" v-model="form.maxTTL"
                     @input="form.maxTTL = filterQuotaInput($event.target.value, false)"
                     @blur="form.maxTTL = clampQuota(form.maxTTL)"
                     class="input-field flex-1" />
              <select v-model.number="form.ttlUnit" class="input-field w-28">
                <option v-for="u in TTL_UNITS" :key="u.seconds" :value="u.seconds">{{ $t(u.i18nKey) }}</option>
              </select>
            </div>
            <p class="text-xs text-surface-600 mt-0.5">{{ defaultTTLHint(config.maxTTL, $t) }}</p>
          </div>

          <!-- Admin -->
          <label class="flex items-center gap-2 text-sm text-surface-300 cursor-pointer">
            <input type="checkbox" v-model="form.admin"
                   class="w-4 h-4 rounded border-surface-600 bg-surface-800
                          text-accent-500 focus:ring-accent-500/30" />
            {{ $t('common.admin') }}
          </label>
        </div>

        <!-- Error -->
        <div v-if="error" class="text-sm text-red-400 bg-red-500/10 rounded-lg px-3 py-2">
          {{ error }}
        </div>

        <!-- Actions -->
        <div class="flex justify-end gap-2 pt-2">
          <button @click="$emit('close')" class="btn-ghost text-sm px-4 py-2">{{ $t('common.cancel') }}</button>
          <button @click="submit" :disabled="saving || (!!form.currentPassword && !form.password)" class="btn-primary px-4 py-2 text-sm">
            <template v-if="user">{{ saving ? $t('common.saving') : $t('common.save') }}</template>
            <template v-else>{{ saving ? $t('adminView.creating') : $t('adminView.create') }}</template>
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
