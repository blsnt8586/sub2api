<template>
  <BaseDialog :show="show" :title="`${t('adminQuality.title')} · ${name}`" width="wide" @close="$emit('close')">
    <div data-test="quality-detail" class="space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-200 pb-3 dark:border-dark-700">
        <QualityBadge :score="score" :loading="loading" :failed="failed" />
        <span class="text-xs text-gray-600 dark:text-dark-300">{{ t('adminQuality.window') }}<template v-if="asOf"> · {{ formatDateTime(asOf) }}</template></span>
      </div>
      <p v-if="failed" class="text-sm text-amber-700 dark:text-amber-300" role="status">{{ t(`adminQuality.${score ? 'stale' : 'unavailable'}`) }}</p>
      <dl class="grid grid-cols-2 gap-x-4 gap-y-4 sm:grid-cols-4">
        <div v-for="metric in metrics" :key="metric.key" class="min-w-0">
          <dt class="text-xs font-medium text-gray-600 dark:text-dark-300">{{ t(`adminQuality.${metric.key}`) }}</dt>
          <dd class="mt-1.5 text-lg font-semibold leading-6 tabular-nums text-gray-900 dark:text-white">{{ metric.value }}</dd>
          <dd class="mt-1 text-xs text-gray-600 dark:text-dark-300">{{ metric.detail }}</dd>
        </div>
      </dl>
      <div v-if="score?.failures" class="flex flex-wrap gap-x-5 gap-y-1 border-t border-gray-200 pt-3 text-sm text-gray-700 dark:border-dark-700 dark:text-dark-200">
        <span>{{ t('adminQuality.auth', { count: score.auth_failures }) }}</span>
        <span>{{ t('adminQuality.transport', { count: score.transport_failures }) }}</span>
      </div>
      <p v-if="score?.score == null && !loading && !failed" class="text-sm text-gray-600 dark:text-dark-300">{{ t('adminQuality.minimum', { count: minSamples }) }}</p>
      <div v-if="accounts?.length" class="border-t border-gray-200 pt-3 dark:border-dark-700">
        <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('adminQuality.accounts') }}</h4>
        <ul class="mt-2 divide-y divide-gray-100 dark:divide-dark-700">
          <li v-for="item in accounts" :key="item.id" class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 py-2 text-sm">
            <span class="min-w-0 break-words text-gray-800 dark:text-dark-100">{{ item.name }} <span v-if="item.score" class="text-xs tabular-nums text-gray-500 dark:text-dark-400">· {{ t('adminQuality.sampleCount', { count: item.score.requests }) }}</span></span>
            <QualityBadge :score="item.score" :loading="loading" :failed="failed" />
          </li>
        </ul>
      </div>
      <details class="border-t border-gray-200 pt-3 text-xs leading-5 text-gray-600 dark:border-dark-700 dark:text-dark-300">
        <summary class="cursor-pointer font-medium focus-visible:outline-primary-500">{{ t('adminQuality.method') }}</summary>
        <p class="mt-2">{{ t('adminQuality.methodDetail') }}</p>
      </details>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import QualityBadge from './QualityBadge.vue'
import { formatDateTime } from '@/utils/format'
import type { QualityScore } from '@/api/admin/quality'

const props = withDefaults(defineProps<{
  show: boolean
  name: string
  score?: QualityScore
  asOf?: string
  loading?: boolean
  failed?: boolean
  minSamples?: number
  accounts?: { id: number; name: string; score?: QualityScore }[]
}>(), { minSamples: 30 })
defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const percentage = (n: number) => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 2 }).format(n)
const metrics = computed(() => {
  const s = props.score
  const samples = (count: number | undefined) => count == null ? '—' : t('adminQuality.sampleCount', { count })
  return [
    { key: 'success', value: s?.requests ? percentage(1 - s.failures / s.requests) : '—', detail: s ? t('adminQuality.failedCount', { count: s.failures, total: s.requests }) : '—' },
    { key: 'stability', value: s?.stability == null ? '—' : `${s.stability} / 100`, detail: samples(s?.requests) },
    { key: 'firstP95', value: s?.first_p95_ms == null ? '—' : `${(s.first_p95_ms / 1000).toFixed(2)} s`, detail: samples(s?.first_samples) },
    { key: 'cache', value: s?.cache_rate == null ? '—' : percentage(s.cache_rate), detail: samples(s?.cache_samples) },
  ]
})
</script>
