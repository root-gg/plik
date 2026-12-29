<script setup>
import { computed } from 'vue'
import { config, isFeatureEnabled, isFeatureForced } from '../config.js'
import { secondsToTTL } from '../utils.js'
import CopyButton from './CopyButton.vue'
import SettingToggle from './SettingToggle.vue'

const props = defineProps({
  settings: {
    type: Object,
    required: true,
  },
  effectiveMaxTTL: {
    type: Number,
    default: 0,
  },
})

const emit = defineEmits(['update:settings'])

function updateSetting(key, value) {
  emit('update:settings', { ...props.settings, [key]: value })
}

function toggleSetting(key) {
  updateSetting(key, !props.settings[key])
}

// TTL handling
const ttlValue = computed({
  get: () => props.settings.ttlValue,
  set: (v) => updateSetting('ttlValue', Number(v)),
})
const ttlUnit = computed({
  get: () => props.settings.ttlUnit,
  set: (v) => updateSetting('ttlUnit', v),
})
const maxTTL = computed(() => {
  const val = props.effectiveMaxTTL || config.maxTTL
  return val && val > 0 ? secondsToTTL(val) : null
})

// "Never expires" is allowed when there is no maxTTL limit
const canNeverExpire = computed(() => {
  const val = props.effectiveMaxTTL || config.maxTTL
  return !val || val <= 0
})

const hasAnySettings = computed(() =>
  isFeatureEnabled('one_shot') ||
  isFeatureEnabled('stream') ||
  isFeatureEnabled('removable') ||
  isFeatureEnabled('password') ||
  isFeatureEnabled('comments') ||
  isFeatureEnabled('extend_ttl') ||
  isFeatureEnabled('short_link') ||
  isFeatureEnabled('set_ttl') ||
  isFeatureEnabled('e2ee')
)
</script>

<template>
  <aside v-if="hasAnySettings" class="w-full md:w-80 md:shrink-0 p-4 space-y-3 animate-slide-in">
    <!-- Upload Settings -->
    <div class="sidebar-section relative z-10">
      <h3 class="text-xs font-semibold text-surface-400 uppercase tracking-wider mb-2">{{ $t('uploadSidebar.uploadSettings') }}</h3>

      <SettingToggle v-if="isFeatureEnabled('one_shot')"
                     :label="$t('uploadSidebar.destructAfterDownload')"
                     :help="$t('uploadSidebar.destructHelp')"
                     :active="settings.oneShot"
                     :forced="isFeatureForced('one_shot')"
                     color="text-red-400"
                     icon="M18 14a7 7 0 11-14 0 7 7 0 0114 0zM15.5 8.5L17 7m0 0l1.5-1.5M17 7l1.5 1.5M17 7l-1.5-1.5M14 9l2-2"
                     @toggle="toggleSetting('oneShot')" />

      <SettingToggle v-if="isFeatureEnabled('stream')"
                     :label="$t('uploadSidebar.streaming')"
                     :help="$t('uploadSidebar.streamingHelp')"
                     :active="settings.stream"
                     :forced="isFeatureForced('stream')"
                     color="text-blue-400"
                     icon="M5.636 18.364a9 9 0 010-12.728m12.728 0a9 9 0 010 12.728M9.172 15.828a5 5 0 010-7.072m5.656 0a5 5 0 010 7.072M12 12h.01"
                     @toggle="toggleSetting('stream')" />

      <SettingToggle v-if="isFeatureEnabled('removable')"
                     :label="$t('uploadSidebar.removable')"
                     :help="$t('uploadSidebar.removableHelp')"
                     :active="settings.removable"
                     :forced="isFeatureForced('removable')"
                     color="text-orange-400"
                     icon="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"
                     @toggle="toggleSetting('removable')" />

      <div v-if="isFeatureEnabled('e2ee')">
        <SettingToggle :label="$t('uploadSidebar.e2ee')"
                       :help="$t('uploadSidebar.e2eeHelp')"
                       :active="settings.e2eeEnabled"
                       :forced="isFeatureForced('e2ee')"
                       color="text-accent-400"
                       icon="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"
                       @toggle="toggleSetting('e2eeEnabled')" />
        <div v-if="settings.e2eeEnabled" class="mt-2">
          <label class="text-xs text-surface-500 mb-1 block">{{ $t('uploadSidebar.passphrase') }}</label>
          <div class="relative">
            <input type="text"
                   class="input-field pr-10 font-mono text-xs"
                   :class="{ 'ring-1 ring-danger-500/50 border-danger-500/50': !settings.e2eePassphrase.trim() }"
                   :value="settings.e2eePassphrase"
                   @input="updateSetting('e2eePassphrase', $event.target.value)" />
            <CopyButton :text="settings.e2eePassphrase" class="absolute right-1 top-1/2 -translate-y-1/2" />
          </div>
          <p v-if="!settings.e2eePassphrase.trim()" class="text-xs text-danger-400 mt-1">{{ $t('uploadSidebar.passphraseEmpty') }}</p>
        </div>
      </div>

      <div v-if="isFeatureEnabled('password')">
        <SettingToggle :label="$t('uploadSidebar.password')"
                       :help="$t('uploadSidebar.passwordHelp')"
                       :active="settings.passwordEnabled"
                       :forced="isFeatureForced('password')"
                       color="text-yellow-400"
                       icon="M15 7a2 2 0 012 2m4 0a6 6 0 01-7.743 5.743L11 17H9v2H7v2H4a1 1 0 01-1-1v-2.586a1 1 0 01.293-.707l5.964-5.964A6 6 0 1121 9z"
                       @toggle="toggleSetting('passwordEnabled')" />
        <div v-if="settings.passwordEnabled" class="mt-2 relative">
          <input type="text"
                 class="input-field pr-10 font-mono text-xs"
                 :placeholder="$t('uploadSidebar.passwordPlaceholder')"
                 :value="settings.password"
                 @input="updateSetting('password', $event.target.value)" />
          <CopyButton :text="settings.password" class="absolute right-1 top-1/2 -translate-y-1/2" />
        </div>
      </div>

      <SettingToggle v-if="isFeatureEnabled('short_link')"
                     :label="$t('uploadSidebar.shortLink')"
                     :help="$t('uploadSidebar.shortLinkHelp')"
                     :active="settings.shortLink"
                     :forced="isFeatureForced('short_link')"
                     color="text-teal-400"
                     icon="M13.828 10.172a4 4 0 00-5.656 0l-4 4a4 4 0 105.656 5.656l1.102-1.101m-.758-4.899a4 4 0 005.656 0l4-4a4 4 0 00-5.656-5.656l-1.1 1.1"
                     @toggle="toggleSetting('shortLink')" />

      <SettingToggle v-if="isFeatureEnabled('comments')"
                     :label="$t('uploadSidebar.comment')"
                     :help="$t('uploadSidebar.commentHelp')"
                     :active="settings.commentEnabled"
                     :forced="isFeatureForced('comments')"
                     color="text-purple-400"
                     icon="M7 8h10M7 12h4m1 8l-4-4H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-3l-4 4z"
                     @toggle="toggleSetting('commentEnabled')" />

      <SettingToggle v-if="isFeatureEnabled('extend_ttl')"
                     :label="$t('uploadSidebar.extendTTL')"
                     :help="$t('uploadSidebar.extendTTLHelp')"
                     :active="settings.extendTTL"
                     :forced="isFeatureForced('extend_ttl')"
                     color="text-teal-400"
                     icon="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"
                     @toggle="toggleSetting('extendTTL')" />
    </div>

    <!-- TTL Section -->
    <div v-if="isFeatureEnabled('set_ttl')" class="sidebar-section">
      <div class="flex items-center gap-1 mb-2">
        <h3 class="text-xs font-semibold text-surface-400 uppercase tracking-wider">{{ $t('uploadSidebar.expiration') }}</h3>
        <span class="setting-help-wrap relative shrink-0" @click.prevent.stop>
          <span class="setting-help" tabindex="0" role="button" aria-label="Help">?</span>
          <span class="setting-tooltip setting-tooltip-left-anchor">{{ $t('uploadSidebar.expirationHelp') }}</span>
        </span>
      </div>

      <SettingToggle v-if="canNeverExpire"
                     class="mb-2"
                     :label="$t('uploadSidebar.neverExpires')"
                     :help="$t('uploadSidebar.neverExpiresHelp')"
                     :active="settings.neverExpires"
                     color="text-emerald-400"
                     icon="M18.178 8c5.096 0 5.096 8 0 8-5.095 0-7.133-8-12.739-8-4.585 0-4.585 8 0 8 5.606 0 7.644-8 12.74-8z"
                     @toggle="toggleSetting('neverExpires')" />

      <div v-if="!settings.neverExpires" class="flex items-center gap-2">
        <input type="number"
               class="input-field w-20"
               min="1"
               :value="ttlValue"
               :disabled="isFeatureForced('set_ttl')"
               @input="ttlValue = $event.target.value" />
        <select class="input-field flex-1"
                :value="ttlUnit"
                :disabled="isFeatureForced('set_ttl')"
                @change="ttlUnit = $event.target.value">
          <option value="minutes">{{ $t('uploadSidebar.minutes') }}</option>
          <option value="hours">{{ $t('uploadSidebar.hours') }}</option>
          <option value="days">{{ $t('uploadSidebar.days') }}</option>
        </select>
      </div>
      <p v-if="maxTTL && !settings.neverExpires" class="text-xs text-surface-500 mt-1">
        {{ $t('uploadSidebar.maxTTL', { value: maxTTL.value, unit: $t('uploadSidebar.' + maxTTL.unit) }) }}
      </p>
    </div>
  </aside>
</template>
