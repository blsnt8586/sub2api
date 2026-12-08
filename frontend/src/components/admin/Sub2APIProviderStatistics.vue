<template>
  <section class="rounded-xl border border-gray-200 bg-white shadow-sm dark:border-dark-700 dark:bg-dark-800" :aria-label="t('admin.sub2apiProviders.statistics.title')" :aria-busy="!loaded && !failed">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 px-4 py-3 dark:border-dark-700">
      <h2 class="flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
        <Icon name="chart" size="sm" class="text-primary-600 dark:text-primary-400" />
        {{ t('admin.sub2apiProviders.statistics.title') }}
      </h2>
      <span class="text-xs" :class="failed ? 'text-amber-700 dark:text-amber-400' : 'text-gray-500 dark:text-dark-400'" role="status">
        {{ t(`admin.sub2apiProviders.statistics.${failed ? (loaded ? 'stale' : 'loadFailed') : 'scope'}`) }}
      </span>
    </div>
    <dl class="grid grid-cols-2 gap-px overflow-hidden rounded-b-xl bg-gray-100 sm:grid-cols-4 2xl:grid-cols-8 dark:bg-dark-700">
      <div class="min-w-0 bg-white px-4 py-4 dark:bg-dark-800" data-test="statistics-platform-count">
        <dt class="text-xs font-medium text-gray-500 dark:text-dark-400">{{ t('admin.sub2apiProviders.statistics.platforms') }}</dt>
        <dd class="mt-2 text-2xl font-bold tabular-nums text-gray-900 dark:text-white">{{ loaded ? count : '—' }}</dd>
        <dd class="mt-1 min-h-4 text-xs text-gray-500 dark:text-dark-400">
          {{ loaded ? t('admin.sub2apiProviders.statistics.statusCount', { active: activeCount, inactive: count - activeCount }) : failed ? '—' : t('common.loading') }}
        </dd>
      </div>
      <div v-for="metric in metrics" :key="metric.key" class="min-w-0 bg-white px-4 py-4 dark:bg-dark-800" :data-test="`statistics-${metric.key}`">
        <dt class="text-xs font-medium text-gray-500 dark:text-dark-400">{{ t(`admin.sub2apiProviders.remoteOverview.${metric.key}`) }}</dt>
        <dd class="mt-2 truncate text-xl font-bold leading-8 tabular-nums" :class="providerMetricColor(metric.key, loaded ? metric.value : null)" :title="formatValue(metric)">
          {{ formatValue(metric) }}
        </dd>
        <dd class="mt-1 min-h-4 text-xs" :class="metric.available < metric.total ? 'text-amber-700 dark:text-amber-400' : 'text-gray-500 dark:text-dark-400'">
          <template v-if="loaded && metric.key === 'todayConsumed' && metric.estimated > 0">{{ t('admin.sub2apiProviders.statistics.consumptionSources', { remote: metric.available - metric.estimated, estimated: metric.estimated, total: metric.total }) }}</template>
          <template v-else-if="loaded && metric.available < metric.total">{{ t('admin.sub2apiProviders.statistics.partial', { count: metric.available, total: metric.total }) }}</template>
          <template v-else-if="loaded">{{ t(`admin.sub2apiProviders.statistics.${metric.key.endsWith('Profit') ? 'estimated' : 'combined'}`) }}</template>
          <span v-if="loaded && metric.stale > 0" class="block text-amber-700 dark:text-amber-400">{{ t('admin.sub2apiProviders.statistics.staleSources', { count: metric.stale }) }}</span>
        </dd>
      </div>
    </dl>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { providerMetricColor, type ProviderStatistic } from '@/utils/sub2apiProviderStatistics'

const props = defineProps<{
  count: number
  activeCount: number
  metrics: ProviderStatistic[]
  loaded: boolean
  failed: boolean
}>()
const { t, locale } = useI18n()
const formatValue = (metric: ProviderStatistic) => {
  if (!props.loaded || metric.value == null) return '—'
  if (metric.key === 'todayTokens') {
    if (Math.abs(metric.value) >= 1_000_000) return `${(metric.value / 1_000_000).toFixed(1)}M`
    if (Math.abs(metric.value) >= 1_000) return `${(metric.value / 1_000).toFixed(1)}K`
    return new Intl.NumberFormat(locale.value, { maximumFractionDigits: 0 }).format(metric.value)
  }
  return `$${new Intl.NumberFormat(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(metric.value)}`
}
</script>
