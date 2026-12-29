<script setup>
// One option in the sidebar of the upload page: its icon, name, switch and help
defineProps({
  icon: { type: String, required: true },   // the "d" of an SVG path
  color: { type: String, required: true },  // of the icon, such as text-red-400
  label: { type: String, required: true },
  help: { type: String, required: true },
  active: { type: Boolean, required: true },
  forced: { type: Boolean, default: false }, // by the server: it can't be changed
})

defineEmits(['toggle'])
</script>

<template>
  <label class="flex items-center gap-1 py-1 cursor-pointer group">
    <svg class="w-3.5 h-3.5 shrink-0" :class="color" fill="none" stroke="currentColor" viewBox="0 0 24 24">
      <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" :d="icon" />
    </svg>
    <span class="flex-1 text-sm text-surface-200 group-hover:text-surface-100 transition-colors">{{ label }}</span>
    <button type="button"
            class="toggle-switch shrink-0"
            :data-active="active"
            :disabled="forced"
            @click="$emit('toggle')">
      <span class="toggle-dot" />
    </button>
    <span class="setting-help-wrap relative shrink-0" @click.prevent.stop>
      <span class="setting-help" tabindex="0" role="button" aria-label="Help">?</span>
      <span class="setting-tooltip">{{ help }}</span>
    </span>
  </label>
</template>
