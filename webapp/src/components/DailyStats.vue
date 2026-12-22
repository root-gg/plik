<script setup>
import { computed, ref } from 'vue'
import { humanReadableSize, lastDailyStats } from '../utils.js'

const DAYS = 30

const props = defineProps({
    dailyStats: { type: Array, required: true }, // only the days with some activity
})

const hoveredDay = ref(null)

const lastDays = computed(() => lastDailyStats(props.dailyStats, DAYS))

const metrics = computed(() => [
    { key: 'files', label: 'dailyStats.files', format: n => n.toLocaleString() },
    { key: 'totalSize', label: 'dailyStats.totalSize', format: humanReadableSize },
    { key: 'downloads', label: 'dailyStats.downloads', format: n => n.toLocaleString() },
].map(metric => ({
    ...metric,
    total: lastDays.value.reduce((total, stats) => total + stats[metric.key], 0),
    max: Math.max(...lastDays.value.map(stats => stats[metric.key])),
})))

function formatDay(stats) {
    return new Date(stats.day).toLocaleDateString(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' })
}
</script>

<template>
  <div class="glass-card p-5">
    <h3 class="text-sm text-surface-400 uppercase tracking-wider mb-4">{{ $t('dailyStats.lastDays', { days: DAYS }) }}</h3>
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-6 text-center">
      <div v-for="metric in metrics" :key="metric.key">
        <p class="text-2xl font-bold text-surface-200">{{ metric.format(metric.total) }}</p>
        <p class="text-xs text-surface-500">{{ $t(metric.label) }}</p>

        <!-- One bar per day, hovering a day shows its value in the caption of the three charts -->
        <div class="flex h-20 mt-4 border-b border-surface-700/50" @mouseleave="hoveredDay = null">
          <div v-for="stats in lastDays" :key="stats.day"
               class="flex-1 flex items-end px-px"
               @mouseenter="hoveredDay = stats">
            <div v-if="stats[metric.key]"
                 class="w-full min-h-0.5 rounded-t bg-accent-500 transition-opacity"
                 :class="{ 'opacity-40': hoveredDay && hoveredDay.day !== stats.day }"
                 :style="{ height: `${100 * stats[metric.key] / metric.max}%` }" />
          </div>
        </div>
        <p class="text-xs text-surface-500 mt-1 tabular-nums">
          <template v-if="hoveredDay">{{ formatDay(hoveredDay) }}: {{ metric.format(hoveredDay[metric.key]) }}</template>
          <template v-else>{{ formatDay(lastDays[0]) }} – {{ formatDay(lastDays.at(-1)) }}</template>
        </p>
      </div>
    </div>
  </div>
</template>
