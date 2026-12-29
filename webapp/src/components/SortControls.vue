<script setup>
defineProps({
    filters: { type: Object, required: true }, // { sort: 'date', order: 'desc', ... }
    sorts: { type: Array, required: true },    // ['date', 'size']
})

const emit = defineEmits(['set-filter']) // name, value
</script>

<template>
  <div class="flex flex-wrap items-center gap-4">
    <div v-for="(values, name) in { sort: sorts, order: ['desc', 'asc'] }" :key="name" class="flex flex-wrap items-center gap-2 text-surface-400">
      <span>{{ $t(`uploadControls.${name}`) }}</span>
      <template v-for="(value, index) in values" :key="value">
        <span v-if="index > 0" class="text-surface-600">|</span>
        <button @click="emit('set-filter', name, value)"
                :class="filters[name] === value ? 'text-accent-400' : 'text-surface-500 hover:text-surface-300'"
                class="transition-colors">{{ $t(`uploadControls.${value}`) }}</button>
      </template>
    </div>
  </div>
</template>
