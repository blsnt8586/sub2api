<template>
  <section class="rounded-xl bg-gray-50 p-6 dark:bg-dark-900">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="text-sm font-bold">{{ t('admin.ops.errorDetail.session.title') }}</h3>
      <button type="button" class="btn btn-secondary" :disabled="loading" @click="toggle">
        {{ t(loading ? 'common.loading' : snapshot ? 'admin.ops.errorDetail.session.hide' : 'admin.ops.errorDetail.session.view') }}
      </button>
    </div>
    <p v-if="notice" role="status" class="mt-3 text-sm">{{ t(notice) }}</p>
    <div v-if="snapshot" class="mt-4 space-y-2 text-sm">
      <p>{{ snapshot.error_code }} · {{ t('admin.ops.errorDetail.session.expires', { time: formatDateTime(snapshot.expires_at), bytes: snapshot.body_bytes }) }}</p>
      <p v-if="snapshot.omitted_reason">{{ t(omissionLabel[snapshot.omitted_reason] || 'admin.ops.errorDetail.session.busy') }}</p>
      <p v-else>{{ t('admin.ops.errorDetail.session.counts', { total: snapshot.input_items, encrypted: snapshot.encrypted_items }) }}</p>
      <p v-if="snapshot.session_fingerprint">{{ t('admin.ops.errorDetail.session.sessionId') }} <code>{{ snapshot.session_fingerprint }}</code></p>
      <p v-if="snapshot.previous_response_fingerprint">{{ t('admin.ops.errorDetail.session.previous') }} <code>{{ snapshot.previous_response_fingerprint }}</code></p>
      <p v-if="snapshot.last_encrypted_fingerprint">{{ t('admin.ops.errorDetail.session.lastEncrypted') }} <code>{{ snapshot.last_encrypted_fingerprint }}</code></p>
      <template v-if="snapshot.request_context">
        <details v-if="Object.keys(requestFields).length" class="rounded-lg bg-white p-3 dark:bg-dark-800">
          <summary class="cursor-pointer">{{ t('admin.ops.errorDetail.session.requestFields') }}</summary>
          <pre class="mt-2 max-h-96 overflow-auto whitespace-pre-wrap break-all">{{ JSON.stringify(requestFields, null, 2) }}</pre>
        </details>
        <nav v-if="pageCount > 1" class="flex items-center gap-3">
          <button class="btn btn-secondary" :disabled="page === 1" @click="page--">{{ t('admin.ops.errorDetail.session.prevPage') }}</button>
          <span>{{ page }} / {{ pageCount }}</span>
          <button class="btn btn-secondary" :disabled="page === pageCount" @click="page++">{{ t('admin.ops.errorDetail.session.nextPage') }}</button>
        </nav>
        <ol class="space-y-2">
          <li v-for="(item, i) in pageItems" :key="pageStart + i" class="rounded-lg bg-white p-3 dark:bg-dark-800">
            <span class="font-mono">#{{ pageStart + i + 1 }}</span>
            <pre class="mt-1 max-h-96 overflow-auto whitespace-pre-wrap break-all">{{ JSON.stringify(item, null, 2) }}</pre>
          </li>
        </ol>
      </template>
      <ol v-else class="space-y-2">
        <li v-for="item in snapshot.recent_items" :key="item.index" class="rounded-lg bg-white p-3 dark:bg-dark-800">
          <span class="font-mono">#{{ item.index }} {{ item.type }} {{ item.role }}</span>
          <p v-if="item.text_preview" class="mt-1 whitespace-pre-wrap break-words">{{ item.text_preview }}</p>
          <p v-if="item.call_fingerprint">{{ t('admin.ops.errorDetail.session.call') }} <code>{{ item.call_fingerprint }}</code></p>
          <p v-if="item.encrypted_fingerprint">{{ t('admin.ops.errorDetail.session.encrypted') }} <code>{{ item.encrypted_fingerprint }}</code></p>
        </li>
      </ol>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsErrorSessionSnapshot } from '@/api/admin/ops'
import { formatDateTime } from '@/utils/format'

const omissionLabel: Record<string, string> = {
  body_size_limit: 'admin.ops.errorDetail.session.sizeLimit',
  context_size_limit: 'admin.ops.errorDetail.session.sizeLimit',
  context_depth_limit: 'admin.ops.errorDetail.session.invalidContext',
  invalid_context: 'admin.ops.errorDetail.session.invalidContext',
  body_not_read: 'admin.ops.errorDetail.session.bodyNotRead',
  no_body: 'admin.ops.errorDetail.session.noBody',
  queue_pressure: 'admin.ops.errorDetail.session.busy',
  item_limit: 'admin.ops.errorDetail.session.itemLimit'
}
const props = defineProps<{ errorId: number }>()
const { t } = useI18n()
const snapshot = shallowRef<OpsErrorSessionSnapshot | null>(null)
const page = ref(1)
const pageSize = 20
const inputField = computed(() => snapshot.value?.input_field || ['input', 'messages', 'contents', 'requests', 'prompt'].find(field => snapshot.value?.request_context?.[field] != null) || 'input')
const requestFields = computed(() => {
  const fields = { ...snapshot.value?.request_context }
  delete fields[inputField.value]
  return fields
})
const items = computed(() => {
  const input = snapshot.value?.request_context?.[inputField.value]
  return Array.isArray(input) ? input : input == null ? [] : [input]
})
const pageCount = computed(() => Math.ceil(items.value.length / pageSize))
const pageStart = computed(() => (page.value - 1) * pageSize)
const pageItems = computed(() => items.value.slice(pageStart.value, pageStart.value + pageSize))
const loading = ref(false)
const notice = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false
onBeforeUnmount(() => { disposed = true; clearTimeout(timer) })

async function toggle() {
  notice.value = ''
  if (snapshot.value) {
    clearTimeout(timer)
    snapshot.value = null
    return
  }
  loading.value = true
  try {
    const result = await opsAPI.getErrorSessionSnapshot(props.errorId)
    if (disposed) return
    const remaining = result ? Date.parse(result.expires_at) - Date.now() : 0
    if (!result || !(remaining > 0)) {
      notice.value = 'admin.ops.errorDetail.session.unavailable'
      return
    }
    page.value = 1
    snapshot.value = result
    timer = setTimeout(() => {
      snapshot.value = null
      notice.value = 'admin.ops.errorDetail.session.unavailable'
    }, remaining)
  } catch {
    notice.value = 'admin.ops.errorDetail.session.failed'
  } finally {
    loading.value = false
  }
}
</script>
