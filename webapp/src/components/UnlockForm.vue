<script setup>
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { unlockUpload } from '../api.js'

const props = defineProps({ id: { type: String, required: true } })
const emit = defineEmits(['unlocked'])
const { t } = useI18n()
const password = ref('')
const login = ref('')
const customLogin = ref(false)
const busy = ref(false)
const error = ref('')
const input = ref(null)

async function submit() {
  if (busy.value || !password.value) return
  busy.value = true
  error.value = ''
  try {
    await unlockUpload(props.id, { login: customLogin.value ? login.value : 'plik', password: password.value })
    password.value = ''
    emit('unlocked', props.id)
  } catch (e) {
    error.value = t(e.status === 401 ? 'loginView.invalidCredentials' : 'downloadView.failedToLoadUpload')
    input.value?.select()
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="w-full min-h-[calc(100vh-3.5rem)] flex items-center justify-center p-4">
    <div class="w-full max-w-sm">
      <h1 class="text-surface-400 text-sm text-center mb-4">{{ t('downloadView.protectedUpload') }}</h1>

      <form class="glass-card p-6 space-y-4" @submit.prevent="submit">
        <p v-if="error" id="unlock-error" role="alert" class="rounded-lg border-s-4 border-danger-500 bg-danger-500/10 px-3 py-2 text-sm text-surface-100">
          {{ error }}
        </p>
        <label v-if="customLogin" class="block">
          <span class="text-xs text-surface-400 block mb-1.5">{{ t('downloadSidebar.login') }}</span>
          <input v-model="login" class="input-field w-full" autocomplete="username" autocapitalize="off" required />
        </label>
        <label class="block">
          <span class="text-xs text-surface-400 block mb-1.5">{{ t('downloadSidebar.password') }}</span>
          <input ref="input" v-model="password" class="input-field w-full" type="password"
                 autocomplete="current-password" required autofocus :aria-invalid="!!error" aria-describedby="unlock-error" />
        </label>
        <label class="flex items-center gap-2 text-sm cursor-pointer">
          <input v-model="customLogin" type="checkbox" class="accent-accent-500" />
          {{ t('downloadView.customLogin') }}
        </label>
        <button type="submit" class="btn-primary w-full py-2.5" :disabled="busy">
          {{ busy ? t('common.loading') : t('downloadView.unlock') }}
        </button>
      </form>
    </div>
  </div>
</template>
