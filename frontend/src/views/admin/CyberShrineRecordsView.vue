<template>
  <AppLayout>
    <TablePageLayout>
      <template #filters>
        <div class="space-y-4">
          <dl class="grid grid-cols-2 gap-3">
            <div class="card px-4 py-3 sm:px-5 sm:py-4">
              <dt class="text-sm text-gray-600 dark:text-dark-300">{{ t('shrine.records.matched') }}</dt>
              <dd class="mt-1 text-2xl font-semibold tabular-nums text-gray-900 dark:text-gray-100">{{ result?.total.toLocaleString(locale) ?? '—' }}</dd>
            </div>
            <div class="card px-4 py-3 sm:px-5 sm:py-4">
              <dt class="text-sm text-gray-600 dark:text-dark-300">{{ t('shrine.records.amountTotal') }}</dt>
              <dd class="mt-1 text-2xl font-semibold tabular-nums text-emerald-700 dark:text-emerald-300">{{ result ? formatCurrency(result.total_amount_usd) : '—' }}</dd>
            </div>
          </dl>
          <form class="card flex flex-wrap items-end gap-3 p-4" @submit.prevent="applyFilters">
            <label class="min-w-[8rem] flex-1 sm:flex-none">
              <span class="input-label">{{ t('shrine.records.userId') }}</span>
              <input v-model.trim="draft.user_id" class="input min-h-11 w-full sm:w-32" type="text" inputmode="numeric" pattern="[1-9][0-9]*" />
            </label>
            <div class="min-w-[8rem] flex-1 sm:flex-none">
              <label for="shrine-record-guardian" class="input-label">{{ t('shrine.records.guardian') }}</label>
              <select id="shrine-record-guardian" v-model="draft.guardian" class="input min-h-11 w-full sm:w-36">
                <option value="">{{ t('shrine.records.allGuardians') }}</option>
                <option v-for="(brand, id) in guardians" :key="id" :value="id">{{ brand }}</option>
              </select>
            </div>
            <label class="min-w-[8rem] flex-1 sm:flex-none">
              <span class="input-label">{{ t('shrine.records.fromDay') }}</span>
              <input v-model="draft.from_day" :max="draft.to_day || undefined" class="input min-h-11 w-full sm:w-40" type="date" />
            </label>
            <label class="min-w-[8rem] flex-1 sm:flex-none">
              <span class="input-label">{{ t('shrine.records.toDay') }}</span>
              <input v-model="draft.to_day" :min="draft.from_day || undefined" class="input min-h-11 w-full sm:w-40" type="date" />
            </label>
            <div class="flex gap-2">
              <button type="submit" class="btn btn-primary min-h-11"><Icon name="search" size="sm" class="mr-1.5" />{{ t('common.search') }}</button>
              <button type="button" class="btn btn-secondary min-h-11" @click="clearFilters">{{ t('common.reset') }}</button>
            </div>
          </form>
          <p v-if="failed" role="alert" class="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-800 dark:bg-red-900/30 dark:text-red-200">
            {{ t('shrine.records.loadError') }}
            <button type="button" class="ml-1 font-semibold underline" @click="load">{{ t('common.refresh') }}</button>
          </p>
        </div>
      </template>
      <template #table>
        <DataTable :columns="columns" :data="result?.items ?? []" :loading="loading" :row-key="recordKey">
          <template #cell-user_id="{ row }">
            <span class="block break-all font-medium text-gray-900 dark:text-gray-100">{{ row.username || row.email }}</span>
            <span class="block break-all text-xs text-gray-600 dark:text-dark-300">#{{ row.user_id }}<template v-if="row.username && row.email"> · {{ row.email }}</template></span>
          </template>
          <template #cell-guardian="{ row }">
            <span class="font-semibold">{{ guardianBrand(row.guardian) }}</span>
            <span class="mt-0.5 block text-xs text-gray-600 dark:text-dark-300">{{ t(`shrine.${row.guardian}.name`) }}</span>
          </template>
          <template #cell-fortune="{ row }">
            <p class="max-w-[14rem] whitespace-normal sm:max-w-sm">{{ fortuneText(row) }}</p>
          </template>
          <template #cell-amount_usd="{ row }">
            <span class="font-semibold tabular-nums text-emerald-700 dark:text-emerald-300">+{{ formatCurrency(row.amount_usd) }}</span>
          </template>
          <template #cell-created_at="{ row }">
            <time class="whitespace-nowrap tabular-nums" :datetime="row.created_at">{{ createdAt(row.created_at) }}</time>
          </template>
          <template #empty>
            <EmptyState v-if="!failed" :title="t('shrine.records.empty')" />
          </template>
        </DataTable>
      </template>
      <template #pagination>
        <Pagination
          v-if="result?.total"
          :page="page"
          :page-size="pageSize"
          :total="result.total"
          @update:page="changePage"
          @update:pageSize="changePageSize"
        />
      </template>
    </TablePageLayout>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listShrineRecords, type ShrineRecord } from '@/api/admin/cyberShrine'
import { guardians, type Guardian } from '@/api/cyberShrine'
import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { useShrineVerse } from '@/components/shrine/useShrineVerse'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import { getPersistedPageSize } from '@/composables/usePersistedPageSize'
import { formatCurrency, formatDate } from '@/utils/format'

const { t, locale } = useI18n()
const verseFor = useShrineVerse()
const emptyFilters = { guardian: '' as Guardian | '', user_id: '', from_day: '', to_day: '' }
const draft = reactive({ ...emptyFilters })
let filters = { ...emptyFilters }
const page = ref(1)
const pageSize = ref(getPersistedPageSize())
const loading = ref(true)
const failed = ref(false)
const result = ref<Awaited<ReturnType<typeof listShrineRecords>>>()
let request: AbortController | undefined

const columns = computed(() => [
  { key: 'user_id', label: t('shrine.records.user') },
  { key: 'guardian', label: t('shrine.records.guardian') },
  { key: 'fortune', label: t('shrine.records.fortune') },
  { key: 'amount_usd', label: t('shrine.records.amount') },
  { key: 'day', label: t('shrine.records.day') },
  { key: 'created_at', label: t('shrine.records.time') },
])
const recordKey = (row: ShrineRecord) => `${row.user_id}-${row.day}`
const guardianBrand = (id: Guardian) => guardians[id]
const createdAt = (value: string) => formatDate(value, {
  timeZone: 'Asia/Shanghai', hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit',
}, locale.value)

function fortuneText(row: ShrineRecord) {
  const { text, seal, source } = verseFor(row.guardian, row.fortune)
  const poem = text.replace('\n', '')
  return [seal, poem, source].filter(Boolean).join(' · ')
}

async function load() {
  request?.abort()
  const { signal } = (request = new AbortController())
  loading.value = true
  failed.value = false
  try {
    const next = await listShrineRecords({
      page: page.value, page_size: pageSize.value, guardian: filters.guardian || undefined,
      user_id: filters.user_id || undefined, from_day: filters.from_day || undefined, to_day: filters.to_day || undefined,
    }, signal)
    if (signal.aborted) return
    const lastPage = Math.max(1, Math.ceil(next.total / pageSize.value))
    if (page.value > lastPage) {
      page.value = lastPage
      void load()
      return
    }
    result.value = next
  } catch {
    if (!signal.aborted) {
      failed.value = true
      result.value = undefined
    }
  } finally {
    if (!signal.aborted) loading.value = false
  }
}

function applyFilters() {
  filters = { ...draft }
  result.value = undefined
  changePage(1)
}
function clearFilters() {
  Object.assign(draft, emptyFilters)
  applyFilters()
}
function changePage(next: number) {
  page.value = next
  void load()
}
function changePageSize(next: number) {
  pageSize.value = next
  changePage(1)
}

onMounted(load)
onBeforeUnmount(() => request?.abort())
</script>
