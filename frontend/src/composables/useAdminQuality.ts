import { onScopeDispose, ref } from 'vue'
import { getQualityScores, type QualitySnapshot } from '@/api/admin/quality'

export function useAdminQuality(scope: 'account_ids' | 'provider_ids') {
  const snapshot = ref<QualitySnapshot | null>(null)
  const loading = ref(false)
  const failed = ref(false)
  let request: AbortController | undefined
  let scopeKey = ''

  async function load(ids: number[]) {
    const uniqueIDs = [...new Set(ids)].sort((a, b) => a - b)
    const key = uniqueIDs.join(',')
    request?.abort()
    if (key !== scopeKey) snapshot.value = null
    scopeKey = key
    failed.value = false
    loading.value = uniqueIDs.length > 0
    if (!uniqueIDs.length) return
    const current = new AbortController()
    request = current
    const batches = Array.from({ length: Math.ceil(uniqueIDs.length / 100) }, (_, i) => uniqueIDs.slice(i * 100, (i + 1) * 100))
    try {
      const [first, ...rest] = await Promise.all(batches.map(batch => getQualityScores(scope, batch, current.signal)))
      if (current.signal.aborted) return
      snapshot.value = {
        ...first,
        accounts: Object.assign({}, first.accounts, ...rest.map(batch => batch.accounts)),
        providers: Object.assign({}, first.providers, ...rest.map(batch => batch.providers)),
      }
    } catch {
      if (!current.signal.aborted) failed.value = true
    } finally {
      if (!current.signal.aborted) loading.value = false
    }
  }

  onScopeDispose(() => request?.abort())
  return { snapshot, loading, failed, load }
}
