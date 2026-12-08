<template>
  <span class="inline-flex min-w-0 items-center gap-1.5 text-xs font-medium" :class="tone">
    <Icon name="chart" size="xs" class="shrink-0" aria-hidden="true" />
    <span v-if="score?.score != null" class="whitespace-nowrap tabular-nums"><strong class="font-semibold">{{ score.score }}</strong><span class="opacity-75"> / 100</span></span>
    <span v-else>{{ t(`adminQuality.${loading ? 'loading' : failed ? 'unavailable' : score?.stability != null ? 'stabilityOnly' : 'insufficient'}`) }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { QualityScore } from '@/api/admin/quality'

const props = defineProps<{ score?: QualityScore; loading?: boolean; failed?: boolean }>()
const { t } = useI18n()
const tone = computed(() => {
  const value = props.score?.score
  if (value == null) return 'text-gray-600 dark:text-dark-300'
  if (value >= 90) return 'text-emerald-700 dark:text-emerald-300'
  if (value >= 75) return 'text-amber-700 dark:text-amber-300'
  return 'text-red-700 dark:text-red-300'
})
</script>
