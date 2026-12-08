<template>
  <section class="border-t border-gray-100 pt-5 dark:border-dark-700" :aria-label="text('accountProbes')">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ text('accountProbes') }}</h3>
      <span class="text-xs text-gray-500 dark:text-dark-400">{{ text('count', { count: routes.length }) }}</span>
    </div>
    <p class="mt-1 text-sm leading-6 text-gray-500 dark:text-dark-400">{{ text('hybridDescription') }}</p>
    <div class="mt-3 divide-y divide-gray-100 dark:divide-dark-700">
      <article v-for="route in routes" :key="route.id" class="py-3">
        <button type="button" class="flex min-h-11 w-full items-start justify-between gap-3 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500" :aria-expanded="expanded === route.id" :data-test="`passive-account-${route.id}`" @click="toggle(route.id)">
          <span class="min-w-0">
            <span class="flex min-w-0 items-center gap-2 text-sm font-semibold text-gray-900 dark:text-white">
              <span class="min-w-0 truncate">{{ route.account_name }}</span>
              <span v-if="route.account_status && route.account_status !== 'active'" class="flex-shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-medium" :class="accountStatusClass(route.account_status)">{{ accountStatusLabel(route.account_status) }}</span>
              <span class="flex-shrink-0 text-xs font-normal text-gray-500 dark:text-dark-400">{{ route.platform }}</span>
            </span>
            <span class="mt-1 block text-xs text-gray-500 dark:text-dark-400">{{ route.remote_group_name || text('unboundGroup') }}<span v-if="route.remote_group_multiplier != null" class="ml-2 tabular-nums">×{{ route.remote_group_multiplier }}</span></span>
          </span>
          <span class="flex shrink-0 items-center gap-2 text-xs" :class="statusClass(route.status)">{{ route.hybrid_health?.phase === 'recovering' ? text(route.hybrid_health.last_probe_status ? 'recovering' : 'paused') : route.hybrid_health?.health_probation ? text('healthProbation') : t(`admin.sub2apiProviders.health.status.${route.status}`) }}<Icon name="chevronDown" size="xs" :class="expanded === route.id ? 'rotate-180' : ''" /></span>
        </button>
        <dl class="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 sm:grid-cols-4">
          <div class="flex min-w-0 items-center justify-between gap-2 py-1"><dt class="text-xs text-gray-500 dark:text-dark-400">{{ text('requestCount') }}</dt><dd class="shrink-0 text-sm font-medium tabular-nums text-gray-800 dark:text-dark-100">{{ route.traffic_request_count }}</dd></div>
          <div class="flex min-w-0 items-center justify-between gap-2 py-1"><dt class="text-xs text-gray-500 dark:text-dark-400">{{ text('failureCount') }}</dt><dd class="shrink-0 text-sm font-medium tabular-nums text-gray-800 dark:text-dark-100">{{ route.traffic_failure_count ?? 0 }}</dd></div>
          <div class="flex min-w-0 items-center justify-between gap-2 py-1"><dt class="text-xs text-gray-500 dark:text-dark-400">{{ text('successRate') }}</dt><dd class="shrink-0 text-sm font-medium tabular-nums text-gray-800 dark:text-dark-100">{{ route.traffic_success_rate == null ? '—' : `${route.traffic_success_rate.toFixed(1)}%` }}</dd></div>
          <div class="flex min-w-0 items-center justify-between gap-2 py-1"><dt class="text-xs text-gray-500 dark:text-dark-400">{{ text('requestP95') }}</dt><dd class="shrink-0 text-sm font-medium tabular-nums text-gray-800 dark:text-dark-100">{{ route.traffic_p95_latency_ms == null ? '—' : `${route.traffic_p95_latency_ms} ms` }}</dd></div>
        </dl>
        <p v-if="route.hybrid_health?.health_probation && route.hybrid_health?.phase === 'observing'" class="mt-3 text-sm text-amber-700 dark:text-amber-300">{{ text('healthProbationHint') }}</p>
        <p v-if="route.hybrid_health?.phase === 'recovering'" class="mt-3 text-sm text-amber-700 dark:text-amber-300"><span v-if="route.hybrid_health.last_probe_status">{{ text('recoveryProgress', { count: route.hybrid_health.recovery_successes, total: route.hybrid_health.policy.recovery_successes }) }}</span><span v-if="route.hybrid_health.probe_failures" class="ml-2 text-xs">{{ text('recoveryBackoff', { count: route.hybrid_health.probe_failures, reason: route.hybrid_health.probe_failure_class || 'unknown' }) }}</span><span v-if="route.hybrid_health.next_probe_at" class="ml-2 text-xs">{{ text(route.hybrid_health.last_probe_status ? 'nextRecoveryProbe' : 'firstRecoveryProbe', { time: formatDateTime(route.hybrid_health.next_probe_at) }) }}</span></p>
        <Sub2APIProviderRouteTimeline class="mt-3" :route="route" :interactive="false" />
        <Sub2APIProviderAnswerTimeline class="mt-1.5" :route="route" />
        <div v-if="expanded === route.id" class="mt-3 rounded-lg border border-gray-100 p-3 dark:border-dark-700">
          <div class="mb-4 border-b border-gray-100 pb-4 dark:border-dark-700">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ text('answerProbeTitle') }}</h4>
              <div class="ml-auto flex flex-wrap items-center justify-end gap-x-4 gap-y-1">
                <span v-if="answerProbeDirty(route)" class="text-xs text-amber-700 dark:text-amber-300">{{ text('unsaved') }}</span>
                <label class="inline-flex min-h-11 items-center gap-2 text-xs text-gray-600 dark:text-dark-300">
                  <span>{{ text('answerProbeInterval') }}</span>
                  <input v-model.number="answerDraft(route).interval_seconds" type="number" min="30" max="86400" step="1" class="input min-h-10 w-24 px-2.5 py-2 text-sm tabular-nums" data-test="answer-probe-interval" />
                  <span>{{ text('answerProbeIntervalUnit') }}</span>
                </label>
                <label class="inline-flex min-h-11 items-center gap-2 text-xs text-gray-600 dark:text-dark-300">
                  <span>{{ text('answerProbeEnabled') }}</span>
                  <input v-model="answerDraft(route).enabled" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" />
                </label>
              </div>
            </div>
            <textarea
              class="input mt-2 min-h-24 w-full resize-y text-sm"
              v-model="answerDraft(route).prompt"
              :placeholder="text('answerProbePromptPlaceholder')"
            ></textarea>
            <div class="mt-2 flex justify-end">
              <button type="button" data-test="answer-probe-save" class="btn btn-secondary btn-sm" :disabled="!answerProbeDirty(route) || (answerDraft(route).enabled && !answerDraft(route).prompt.trim())" @click="saveAnswerProbe(route)">{{ text('answerProbeSave') }}</button>
            </div>
          </div>
          <p v-if="route.hybrid_health?.phase === 'recovering' && route.hybrid_health.reason" class="break-words text-sm text-amber-700 dark:text-amber-300">{{ route.hybrid_health.reason }}</p>
          <div v-if="route.hybrid_health" class="health-policy-panel min-w-0 space-y-2">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h4 class="text-sm font-semibold text-gray-900 dark:text-white">{{ text('accountPolicy') }}</h4>
              <span v-if="draftPolicies?.[route.account_id]" class="text-xs text-amber-700 dark:text-amber-300">{{ text('unsaved') }}</span>
            </div>
            <label class="flex min-h-11 items-center gap-2 text-sm text-gray-800 dark:text-dark-100"><input type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" :checked="policyFor(route).enabled" @change="updatePolicy(route, 'enabled', ($event.target as HTMLInputElement).checked)" />{{ text('hybridEnabled') }}</label>
            <label class="block text-xs text-gray-600 dark:text-dark-300">
              {{ text('timelineBucketMinutes') }}
              <select class="input mt-1 min-h-11 w-full" :data-test="`timeline-interval-${route.account_id}`" :value="policyFor(route).timeline_bucket_minutes || 1" @change="updatePolicy(route, 'timeline_bucket_minutes', Number(($event.target as HTMLSelectElement).value))">
                <option v-for="minutes in [1, 2, 3, 5, 10, 15, 20, 30, 60]" :key="minutes" :value="minutes">{{ text('timelineMinutes', { count: minutes }) }}</option>
              </select>
              <span class="mt-1 block">{{ text('timelineHint') }}</span>
            </label>
            <div class="health-policy-grid gap-x-3 gap-y-2">
              <label v-for="field in policyFields" :key="field.key" class="health-policy-field flex min-w-0 flex-col justify-end text-xs leading-5 text-gray-600 dark:text-dark-300" :class="{ 'health-policy-field--recovery': recoveryPolicyFields.has(field.key) }">
                <span>{{ text(field.label) }}</span>
                <input type="number" class="input mt-1 min-h-11 w-full px-2.5 py-2 text-sm tabular-nums" :data-test="`health-policy-${route.account_id}-${field.key}`" :min="field.min" :max="field.max" :disabled="!policyFor(route).enabled" :value="policyFor(route)[field.key]" @input="updatePolicy(route, field.key, Number(($event.target as HTMLInputElement).value))" />
              </label>
            </div>
            <div class="mt-4 rounded-lg border border-blue-100 bg-blue-50/40 p-3 dark:border-blue-900/50 dark:bg-blue-950/15">
              <label class="flex min-h-11 items-center justify-between gap-3 text-sm font-semibold text-gray-900 dark:text-white">
                {{ text('cacheProtectionTitle') }}
                <input type="checkbox" class="h-4 w-4 rounded border-gray-300 text-primary-600" :checked="cachePolicy(route).enabled" :data-test="`cache-enabled-${route.account_id}`" @change="updateCachePolicy(route, 'enabled', ($event.target as HTMLInputElement).checked)" />
              </label>
              <p class="text-xs leading-6 text-gray-500 dark:text-dark-400">{{ text('cacheProtectionHint') }}</p>
              <div class="mt-2 grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
                <label v-for="field in cacheFields" :key="field.key" class="min-w-0 text-xs leading-5 text-gray-600 dark:text-dark-300">
                  {{ text(field.label) }}
                  <input type="number" class="input mt-1 min-h-11 w-full tabular-nums" :data-test="`cache-policy-${route.account_id}-${field.key}`" :min="field.min" :max="field.max" :step="field.step || 1" :disabled="!cachePolicy(route).enabled" :value="cachePolicy(route)[field.key]" @input="updateCachePolicy(route, field.key, Number(($event.target as HTMLInputElement).value))" />
                </label>
              </div>
              <p v-if="route.cache_protection" class="mt-3 text-xs leading-6 text-gray-600 dark:text-dark-300">
                {{ text(`cachePhase.${route.cache_protection.phase}`) }} · {{ text('cacheEvidence', { requests: route.cache_protection.sample_count, sessions: route.cache_protection.session_count, tokens: route.cache_protection.input_tokens.toLocaleString() }) }}
                <span v-if="route.cache_protection.hit_rate != null" class="font-semibold tabular-nums"> · {{ (route.cache_protection.hit_rate * 100).toFixed(1) }}%</span>
                <span v-if="route.cache_protection.cooldown_until"> · {{ text('cacheCooldownUntil', { time: formatDateTime(route.cache_protection.cooldown_until) }) }}</span>
              </p>
            </div>
            <details class="text-xs text-gray-500 dark:text-dark-400">
              <summary class="cursor-pointer py-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500">{{ text('policyDetails') }}</summary>
              <p class="mt-1 leading-6">{{ text('hybridPolicyHint') }}</p>
            </details>
          </div>
        </div>
      </article>
    </div>
    <p v-if="!routes.length" class="py-4 text-center text-sm text-gray-500 dark:text-dark-400">{{ text('empty') }}</p>
  </section>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProviderAccountHealthPolicy, ProviderCacheProtectionPolicy, Sub2APIProviderProbeTargetHealth } from '@/api/admin/sub2apiProviders'
import { formatDateTime } from '@/utils/format'
import Icon from '@/components/icons/Icon.vue'
import Sub2APIProviderRouteTimeline from './Sub2APIProviderRouteTimeline.vue'
import Sub2APIProviderAnswerTimeline from './Sub2APIProviderAnswerTimeline.vue'
const props = defineProps<{ routes: Sub2APIProviderProbeTargetHealth[]; draftPolicies?: Record<number, ProviderAccountHealthPolicy> }>()
const emit = defineEmits<{ 'update-policy': [accountID: number, policy: ProviderAccountHealthPolicy]; 'update-answer': [targetID: number, payload: { answer_probe_enabled: boolean; answer_probe_prompt: string; answer_probe_interval_seconds: number }] }>()
const { t } = useI18n()
const text = (key: string, values: Record<string, string | number> = {}) => t(`admin.sub2apiProviders.health.routes.${key}`, values)
const expanded = ref<number | null>(null)
const answerDrafts = reactive<Record<number, { enabled: boolean; prompt: string; interval_seconds: number }>>({})
watch(() => props.routes, routes => {
  for (const route of routes) {
    answerDrafts[route.id] = { enabled: route.answer_probe_enabled, prompt: route.answer_probe_prompt || '', interval_seconds: route.answer_probe_interval_seconds || 300 }
  }
}, { immediate: true })
const answerDraft = (route: Sub2APIProviderProbeTargetHealth) => answerDrafts[route.id] ??= { enabled: route.answer_probe_enabled, prompt: route.answer_probe_prompt || '', interval_seconds: route.answer_probe_interval_seconds || 300 }
const answerProbeDirty = (route: Sub2APIProviderProbeTargetHealth) => {
  const draft = answerDraft(route)
  return draft.enabled !== route.answer_probe_enabled
    || draft.prompt.trim() !== (route.answer_probe_prompt || '').trim()
    || Math.round(draft.interval_seconds || 300) !== (route.answer_probe_interval_seconds || 300)
}
const saveAnswerProbe = (route: Sub2APIProviderProbeTargetHealth) => emit('update-answer', route.id, {
  answer_probe_enabled: answerDraft(route).enabled,
  answer_probe_prompt: answerDraft(route).prompt,
  answer_probe_interval_seconds: Math.max(30, Math.min(86400, Math.round(answerDraft(route).interval_seconds || 300))),
})
const toggle = (id: number) => { expanded.value = expanded.value === id ? null : id }
const statusClass = (status: string) => ({ healthy: 'text-green-700 dark:text-green-400', degraded: 'text-amber-700 dark:text-amber-300', unhealthy: 'text-red-700 dark:text-red-300' }[status] ?? 'text-gray-500 dark:text-dark-400')
const accountStatusLabel = (status: string) => ({ inactive: t('admin.accounts.status.inactive'), error: t('admin.accounts.status.error'), disabled: t('admin.accounts.status.paused') }[status] || status)
const accountStatusClass = (status: string) => status === 'error'
  ? 'border-red-200 bg-red-50 text-red-700 dark:border-red-800 dark:bg-red-900/20 dark:text-red-300'
  : 'border-gray-200 bg-gray-50 text-gray-600 dark:border-dark-600 dark:bg-dark-700 dark:text-dark-300'
const policyFields: { key: Exclude<keyof ProviderAccountHealthPolicy, 'enabled' | 'cache_protection'>; label: string; min: number; max: number }[] = [
  { key: 'account_failure_threshold', label: 'accountRequestFailureThreshold', min: 1, max: 10000 },
  { key: 'degraded_threshold', label: 'accountDegradedThreshold', min: 0, max: 100 },
  { key: 'account_degraded_threshold', label: 'accountRequestDegradedThreshold', min: 0, max: 10000 },
  { key: 'timeout_ms', label: 'accountTimeout', min: 100, max: 600000 },
  { key: 'first_output_timeout_ms', label: 'accountFirstOutputTimeout', min: 100, max: 600000 },
  { key: 'degraded_latency_ms', label: 'accountDegradedLatency', min: 100, max: 600000 },
  { key: 'window_seconds', label: 'accountWindow', min: 60, max: 86400 },
  { key: 'minimum_samples', label: 'accountMinimumSamples', min: 1, max: 10000 },
  { key: 'recovery_delay_seconds', label: 'recoveryDelay', min: 30, max: 86400 },
  { key: 'probe_interval_seconds', label: 'recoveryProbeInterval', min: 30, max: 86400 },
  { key: 'probe_timeout_seconds', label: 'recoveryProbeTimeout', min: 3, max: 120 },
  { key: 'recovery_successes', label: 'recoveryRequiredSuccesses', min: 1, max: 20 },
]
const recoveryPolicyFields = new Set<keyof ProviderAccountHealthPolicy>(['recovery_delay_seconds', 'probe_interval_seconds', 'probe_timeout_seconds', 'recovery_successes'])
const policyFor = (route: Sub2APIProviderProbeTargetHealth) => props.draftPolicies?.[route.account_id] ?? route.hybrid_health!.policy
const updatePolicy = (route: Sub2APIProviderProbeTargetHealth, key: keyof ProviderAccountHealthPolicy, value: number | boolean) => emit('update-policy', route.account_id, { ...policyFor(route), [key]: value })
const cachePolicy = (route: Sub2APIProviderProbeTargetHealth): ProviderCacheProtectionPolicy => ({
  enabled: false, threshold_percent: 70, recovery_percent: 80, window_seconds: 1800,
  minimum_requests: 10, minimum_input_tokens: 500000, minimum_sessions: 2, confirmation_batches: 2, cooldown_seconds: 600,
  ...policyFor(route).cache_protection,
  // Older backend policies may not have this field yet, or return zero.
  max_idle_seconds: policyFor(route).cache_protection?.max_idle_seconds || 240,
})
const cacheFields: { key: Exclude<keyof ProviderCacheProtectionPolicy, 'enabled'>; label: string; min: number; max: number; step?: number }[] = [
  { key: 'threshold_percent', label: 'cacheThreshold', min: 1, max: 100, step: 0.1 },
  { key: 'recovery_percent', label: 'cacheRecovery', min: 1, max: 100, step: 0.1 },
  { key: 'window_seconds', label: 'cacheWindow', min: 60, max: 86400 },
  { key: 'max_idle_seconds', label: 'cacheMaxIdle', min: 30, max: 86400 },
  { key: 'minimum_requests', label: 'cacheMinimumRequests', min: 2, max: 10000 },
  { key: 'minimum_input_tokens', label: 'cacheMinimumTokens', min: 2048, max: 1000000000 },
  { key: 'minimum_sessions', label: 'cacheMinimumSessions', min: 1, max: 100 },
  { key: 'confirmation_batches', label: 'cacheConfirmation', min: 2, max: 10 },
  { key: 'cooldown_seconds', label: 'cacheCooldown', min: 60, max: 86400 },
]
const updateCachePolicy = (route: Sub2APIProviderProbeTargetHealth, key: keyof ProviderCacheProtectionPolicy, value: number | boolean) => emit('update-policy', route.account_id, {
  ...policyFor(route), cache_protection: { ...cachePolicy(route), [key]: value },
})
</script>

<style scoped>
.health-policy-panel {
  container: account-health / inline-size;
}

.health-policy-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}

@container account-health (min-width: 420px) {
  .health-policy-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .health-policy-field:last-child {
    grid-column: 1 / -1;
  }
}

@container account-health (min-width: 760px) {
  /* Four trigger counts, four observation settings, then five recovery settings. */
  .health-policy-grid {
    grid-template-columns: repeat(20, minmax(0, 1fr));
  }

  .health-policy-field {
    grid-column: span 5;
  }

  .health-policy-field--recovery,
  .health-policy-field:last-child {
    grid-column: span 4;
  }
}
</style>
