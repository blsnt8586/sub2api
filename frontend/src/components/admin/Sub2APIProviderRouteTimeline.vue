<template>
  <div class="min-w-0" :data-test="`route-timeline-${route.id}`">
    <div v-if="!compact" class="mb-1 flex min-w-0 items-center justify-between gap-3 text-xs text-gray-500 dark:text-dark-300">
      <span class="min-w-0 truncate">
        {{ t(route.monitoring_source === 'user_requests' ? 'admin.sub2apiProviders.health.routes.requestHistory' : (route.monitoring_source === 'recovery_probes' ? 'admin.sub2apiProviders.health.routes.recoveryHistory' : 'admin.sub2apiProviders.health.routes.probeHistory')) }}
        <span class="ml-1 text-gray-300 dark:text-dark-400">·</span>
        <span class="ml-1 tabular-nums">{{ t('admin.sub2apiProviders.health.routes.slowThreshold', { count: route.degraded_latency_ms }) }}</span>
      </span>
      <span v-if="displayBuckets.length" class="flex-shrink-0 tabular-nums">
        {{ t('admin.sub2apiProviders.health.routes.timelineWindow', { count: bucketMinutes }) }}
      </span>
      <span v-else class="flex-shrink-0">
        {{ route.status === 'disabled' ? t('admin.sub2apiProviders.health.status.disabled') : t(route.monitoring_source === 'user_requests' ? 'admin.sub2apiProviders.health.routes.noRequestResults' : (route.monitoring_source === 'recovery_probes' ? 'admin.sub2apiProviders.health.routes.noRecoveryHistory' : 'admin.sub2apiProviders.health.routes.noProbeResults')) }}
      </span>
    </div>
    <div
      v-if="displayBuckets.length"
      class="rounded-[2px] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-1 dark:focus-visible:ring-offset-dark-800"
      :aria-label="activeBucketAriaLabel"
      :role="interactive ? 'img' : undefined"
      :tabindex="interactive ? 0 : undefined"
      @keydown.left.prevent="interactive && moveSelection(-1)"
      @keydown.right.prevent="interactive && moveSelection(1)"
      @keydown.home.prevent="interactive && selectBucket(0)"
      @keydown.end.prevent="interactive && selectBucket(displayBuckets.length - 1)"
    >
      <div class="route-probe-timeline grid h-3 min-w-0 gap-px overflow-hidden rounded-[2px] border border-gray-100 dark:border-dark-700" :style="timelineGridStyle" aria-hidden="true">
        <span
          v-for="(bucket, index) in displayBuckets"
          :key="`${route.id}-${bucket.started_at || index}`"
          class="route-probe-timeline__bucket min-w-0 transition-[filter,opacity,transform] duration-150 motion-reduce:transition-none"
          :class="[
            statusBucketClass(bucket.status),
            index === selectedIndex ? 'scale-y-125 saturate-150' : 'opacity-80 hover:opacity-100',
          ]"
          :data-start="bucket.started_at" :data-samples="bucket.sample_count"
          :title="bucketTitle(bucket)"
          data-test="route-timeline-bucket"
          @pointerenter="interactive && selectBucket(index)"
          @click="interactive && selectBucket(index)"
        />
      </div>
    </div>
    <div
      v-else
      class="flex min-h-7 items-center justify-center rounded-[2px] border border-dashed border-gray-200 px-3 text-xs text-gray-500 dark:border-dark-600 dark:text-dark-400"
      data-test="route-timeline-empty"
    >
      {{ route.status === 'disabled' ? t('admin.sub2apiProviders.health.status.disabled') : t(route.monitoring_source === 'user_requests' ? 'admin.sub2apiProviders.health.routes.noRequestResults' : (route.monitoring_source === 'recovery_probes' ? 'admin.sub2apiProviders.health.routes.noRecoveryHistory' : 'admin.sub2apiProviders.health.routes.noProbeResults')) }}
    </div>

    <div v-if="!compact && activeBucket" class="mt-1 flex min-h-5 min-w-0 items-center gap-2 text-xs text-gray-500 dark:text-dark-300" aria-live="polite" data-test="route-timeline-detail">
      <span class="inline-flex flex-shrink-0 items-center gap-1 font-medium" :class="statusTextClass(activeBucket.status)">
        <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass(activeBucket.status)"></span>
        {{ bucketStatusLabel(activeBucket) }}
      </span>
      <span class="flex-shrink-0 tabular-nums">{{ formatProbeTime(activeBucket) }}</span>
      <span class="min-w-0 truncate font-medium tabular-nums text-gray-600 dark:text-dark-300">
        {{ activeBucket.max_health_latency_ms != null ? `${activeBucket.max_health_latency_ms} ms` : t('admin.sub2apiProviders.health.routes.noLatency') }}
      </span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProviderHealthStatus, Sub2APIProviderHealthBucket, Sub2APIProviderProbeTargetHealth } from '@/api/admin/sub2apiProviders'

const props = withDefaults(defineProps<{
  route: Sub2APIProviderProbeTargetHealth
  compact?: boolean
  interactive?: boolean
}>(), {
  compact: false,
  interactive: true,
})

const { t, locale } = useI18n()
const selectedIndex = ref(0)

const now = ref(Date.now())
let clock: ReturnType<typeof setInterval> | undefined
const tick = () => {
  const current = Date.now()
  if (Math.floor(current / 60_000) !== Math.floor(now.value / 60_000)) now.value = current
}
onMounted(() => {
  clock = setInterval(tick, 1000)
  document.addEventListener('visibilitychange', tick)
})
onUnmounted(() => {
  if (clock) clearInterval(clock)
  document.removeEventListener('visibilitychange', tick)
})
const bucketMinutes = computed(() => {
  const value = props.route.hybrid_health?.policy.timeline_bucket_minutes ?? 1
  return Number.isInteger(value) && value >= 1 && value <= 60 && 60 % value === 0 ? value : 1
})
const timelineCapacity = computed(() => 60 / bucketMinutes.value)
const displayBuckets = computed<Sub2APIProviderHealthBucket[]>(() => {
  const width = bucketMinutes.value * 60_000
  const latest = Math.floor(now.value / width) * width
  const start = latest - (timelineCapacity.value - 1) * width
  const buckets: Sub2APIProviderHealthBucket[] = Array.from({ length: timelineCapacity.value }, (_, i) => ({
    started_at: new Date(start + i * width).toISOString(),
    ended_at: new Date(start + (i + 1) * width).toISOString(),
    status: 'unknown', sample_count: 0, healthy_samples: 0,
    degraded_samples: 0, unhealthy_samples: 0, max_health_latency_ms: null,
  }))
  for (const sample of props.route.buckets ?? []) {
    const at = Date.parse(sample.started_at || sample.ended_at)
    if (!Number.isFinite(at) || at > Date.now() || sample.sample_count <= 0) continue
    const index = Math.floor((at - start) / width)
    const bucket = buckets[index]
    if (!bucket) continue
    bucket.sample_count += sample.sample_count
    bucket.healthy_samples += sample.healthy_samples
    bucket.degraded_samples += sample.degraded_samples
    bucket.unhealthy_samples += sample.unhealthy_samples
    if (sample.max_health_latency_ms != null) {
      bucket.max_health_latency_ms = Math.max(bucket.max_health_latency_ms ?? 0, sample.max_health_latency_ms)
    }
    bucket.status = bucket.unhealthy_samples > 0 ? 'unhealthy' : bucket.degraded_samples > 0 ? 'degraded' : bucket.healthy_samples > 0 ? 'healthy' : 'unknown'
  }
  return buckets
})
const timelineGridStyle = computed(() => ({ gridTemplateColumns: `repeat(${timelineCapacity.value}, minmax(1px, 1fr))` }))
const activeBucket = computed<Sub2APIProviderHealthBucket | null>(() => displayBuckets.value[selectedIndex.value] ?? null)

const statusBucketClass = (status: string) => ({
  healthy: 'bg-green-500 dark:bg-green-400',
  degraded: 'bg-amber-400',
  unhealthy: 'bg-red-500',
  unknown: 'bg-gray-200 dark:bg-dark-600',
}[status] || 'bg-gray-200 dark:bg-dark-600')

const statusTextClass = (status: ProviderHealthStatus) => ({
  healthy: 'text-green-600 dark:text-green-400',
  degraded: 'text-amber-600 dark:text-amber-400',
  unhealthy: 'text-red-600 dark:text-red-400',
  unknown: 'text-gray-500 dark:text-dark-400',
}[status])

const statusDotClass = (status: ProviderHealthStatus) => ({
  healthy: 'bg-green-500',
  degraded: 'bg-amber-400',
  unhealthy: 'bg-red-500',
  unknown: 'border border-gray-300 bg-transparent dark:border-dark-500',
}[status])

watch(displayBuckets, (buckets, previous) => {
  const selected = previous?.[selectedIndex.value]?.started_at
  const wasLatest = !previous || selectedIndex.value === previous.length - 1
  const index = selected ? buckets.findIndex(bucket => bucket.started_at === selected) : -1
  selectedIndex.value = wasLatest || index < 0 ? buckets.length - 1 : index
}, { immediate: true })

const selectBucket = (index: number) => {
  if (!displayBuckets.value.length) return
  selectedIndex.value = Math.max(0, Math.min(displayBuckets.value.length - 1, index))
}

const moveSelection = (offset: number) => selectBucket(selectedIndex.value + offset)

const formatProbeTime = (bucket: Sub2APIProviderHealthBucket) => {
  const format = (at: string) => new Intl.DateTimeFormat(locale.value, {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  }).format(new Date(at))
  return `${format(bucket.started_at)} – ${format(bucket.ended_at)}`
}

const bucketStatusLabel = (bucket: Sub2APIProviderHealthBucket) => bucket.sample_count === 0 ? t('admin.sub2apiProviders.health.routes.timelineIdle') : t(`admin.sub2apiProviders.health.status.${bucket.status}`)

const bucketTitle = (bucket: Sub2APIProviderHealthBucket) => {
  const parts = [
    formatProbeTime(bucket),
    bucketStatusLabel(bucket),
  ]
  if (bucket.sample_count > 0) parts.push(t('admin.sub2apiProviders.health.routes.timelineCounts', {
    total: bucket.sample_count, healthy: bucket.healthy_samples,
    degraded: bucket.degraded_samples, unhealthy: bucket.unhealthy_samples,
  }))
  if (bucket.max_health_latency_ms != null) parts.push(`${bucket.max_health_latency_ms} ms`)
  return parts.join(' · ')
}

const activeBucketAriaLabel = computed(() => {
  if (!activeBucket.value) {
    return [props.route.account_name, props.route.test_model, t(props.route.monitoring_source === 'user_requests' ? 'admin.sub2apiProviders.health.routes.noRequestResults' : (props.route.monitoring_source === 'recovery_probes' ? 'admin.sub2apiProviders.health.routes.noRecoveryHistory' : 'admin.sub2apiProviders.health.routes.noProbeResults'))].filter(Boolean).join(' · ')
  }
  return [
    props.route.account_name,
    props.route.test_model,
    t('admin.sub2apiProviders.health.routes.timelineWindow', { count: bucketMinutes.value }),
    bucketTitle(activeBucket.value),
  ].filter(Boolean).join(' · ')
})
</script>

<style scoped>
.route-probe-timeline__bucket {
  border-radius: 1px;
}
</style>
