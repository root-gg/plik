<script setup>
defineProps({
    filters: { type: Object, required: true }, // { sort: 'date', order: 'desc', oneShot: false, ... }
})

const emit = defineEmits(['set-filter']) // name, value

const CHOICES = { sort: ['date', 'size', 'downloads'], order: ['desc', 'asc'] }

const BADGE_COLORS = {
    oneShot: 'bg-amber-500/20 text-amber-400 ring-amber-500/50',
    removable: 'bg-sky-500/20 text-sky-400 ring-sky-500/50',
    stream: 'bg-violet-500/20 text-violet-400 ring-violet-500/50',
    extendTTL: 'bg-emerald-500/20 text-emerald-400 ring-emerald-500/50',
    password: 'bg-rose-500/20 text-rose-400 ring-rose-500/50',
    e2ee: 'bg-fuchsia-500/20 text-fuchsia-400 ring-fuchsia-500/50',
}
</script>

<template>
  <div class="glass-card p-3 mb-4 space-y-2 text-sm">
    <div class="flex flex-wrap items-center gap-4">
      <div v-for="(values, name) in CHOICES" :key="name" class="flex flex-wrap items-center gap-2 text-surface-400">
        <span>{{ $t(`uploadControls.${name}`) }}</span>
        <template v-for="(value, index) in values" :key="value">
          <span v-if="index > 0" class="text-surface-600">|</span>
          <button @click="emit('set-filter', name, value)"
                  :class="filters[name] === value ? 'text-accent-400' : 'text-surface-500 hover:text-surface-300'"
                  class="transition-colors">{{ $t(`uploadControls.${value}`) }}</button>
        </template>
      </div>
    </div>
    <div class="flex flex-wrap items-center gap-2 text-surface-400">
      <span>{{ $t('uploadControls.filter') }}</span>
      <button v-for="(color, badge) in BADGE_COLORS" :key="badge"
              @click="emit('set-filter', badge, !filters[badge])"
              :class="filters[badge] ? `${color} ring-1` : 'text-surface-500 hover:text-surface-300'"
              class="px-2 py-0.5 rounded text-xs transition-all">{{ $t(`uploadControls.${badge}`) }}</button>
    </div>
    <!-- Active filter chips (token, user, etc.) -->
    <slot name="active-filters" />
  </div>
</template>
