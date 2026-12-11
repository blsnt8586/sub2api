<template>
  <section v-if="hasDiagnostics" class="rounded-xl bg-gray-50 p-4 text-sm dark:bg-dark-900">
    <h3 class="font-bold">{{ t('admin.ops.errorDetail.scheduling.title') }}</h3>
    <dl class="mt-3 grid grid-cols-2 gap-3 md:grid-cols-4">
      <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.duration') }}</dt><dd>{{ detail.duration_ms == null ? '—' : `${detail.duration_ms} ms` }}</dd></div>
      <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.code') }}</dt><dd class="break-all font-mono">{{ detail.provider_error_code || '—' }}</dd></div>
      <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.type') }}</dt><dd class="break-all font-mono">{{ detail.provider_error_type || '—' }}</dd></div>
      <template v-if="trace">
        <div v-if="trace.gateway_first_output_ms != null"><dt>{{ t('admin.ops.errorDetail.scheduling.gatewayFirstOutput') }}</dt><dd>{{ trace.gateway_first_output_ms }} ms</dd></div>
        <div v-if="trace.application_http_status"><dt>{{ t('admin.ops.errorDetail.scheduling.appStatus') }}</dt><dd>{{ trace.application_http_status }}</dd></div>
        <div v-if="trace.downstream_bytes_written != null"><dt>{{ t('admin.ops.errorDetail.scheduling.downstreamBytes') }}</dt><dd>{{ trace.downstream_bytes_written }} B</dd></div>
        <div v-if="trace.downstream_write_failure"><dt>{{ t('admin.ops.errorDetail.scheduling.downstreamWriteError') }}</dt><dd>{{ trace.downstream_write_failure }}</dd></div>
        <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.outcome') }}</dt><dd>{{ t(`admin.ops.errorDetail.scheduling.outcomes.${trace.outcome}`) }}</dd></div>
        <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.pool') }}</dt><dd>{{ trace.candidate_pool_size }}</dd></div>
        <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.failures') }}</dt><dd>{{ trace.failed_upstream_attempts }}</dd></div>
        <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.lastAccount') }}</dt><dd>{{ trace.last_account_id || '—' }}</dd></div>
        <div><dt class="text-gray-500">{{ t('admin.ops.errorDetail.scheduling.finalAccount') }}</dt><dd>{{ trace.final_account_id || '—' }}</dd></div>
      </template>
    </dl>
    <template v-if="trace">
      <p class="mt-3 text-xs text-gray-500">{{ t('admin.ops.errorDetail.scheduling.hint') }}</p>
      <p v-if="trace.candidate_pool_size === 0 && trace.failed_upstream_attempts === 0 && !trace.last_account_id && !trace.candidates.length && trace.outcome === 'failed'" class="mt-2 text-xs text-amber-600">{{ t('admin.ops.errorDetail.scheduling.emptyPoolNoEvidence') }}</p>
      <div v-if="trace.candidates.length" class="mt-3 max-h-64 overflow-auto">
        <table class="w-full text-left text-xs">
          <thead><tr><th class="py-2">{{ t('admin.ops.errorDetail.account') }}</th><th>{{ t('admin.ops.errorDetail.scheduling.reason') }}</th><th>{{ t('admin.ops.errorDetail.scheduling.expires') }}</th><th>{{ t('admin.ops.errorDetail.scheduling.attemptEvidence') }}</th></tr></thead>
          <tbody><tr v-for="(candidate, index) in trace.candidates" :key="index" class="border-t border-gray-200 dark:border-dark-700">
            <td class="py-2">#{{ candidate.account_id }}</td>
            <td>{{ reasonLabel(candidate.reason) }} <span class="font-mono text-gray-500">({{ candidate.reason }})</span></td>
            <td>{{ candidate.expires_at ? formatDateTime(candidate.expires_at) : t('admin.ops.errorDetail.scheduling.unknownExpiry') }}<span v-if="candidate.remaining_ttl_seconds != null" class="ml-1">({{ candidate.remaining_ttl_seconds }} s)</span></td>
            <td>{{ t(`admin.ops.errorDetail.scheduling.${candidate.failed_attempt_recorded ? 'failureRecorded' : 'noFailureRecorded'}`) }}</td>
          </tr></tbody>
        </table>
      </div>
      <p v-if="trace.truncated" class="mt-2 text-xs text-amber-600">{{ t('admin.ops.errorDetail.scheduling.truncated') }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { OpsErrorDetail } from '@/api/admin/ops'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ detail: OpsErrorDetail }>()
const { t, te } = useI18n()
const trace = computed(() => props.detail.scheduling_diagnostics)
const hasDiagnostics = computed(() => trace.value || props.detail.duration_ms != null || props.detail.provider_error_code || props.detail.provider_error_type)
function reasonLabel(reason: string) {
  const key = `admin.ops.errorDetail.scheduling.reasons.${reason}`
  return te(key) ? t(key) : t('admin.ops.errorDetail.scheduling.otherReason')
}
</script>
