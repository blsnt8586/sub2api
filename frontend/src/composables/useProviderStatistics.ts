import { computed, ref, shallowRef } from 'vue'
import { listAll, getCachedRemoteOverviews } from '@/api/admin/sub2apiProviders'
import type { Sub2APIProvider, Sub2APIProviderRemoteOverview } from '@/api/admin/sub2apiProviders'
import { providerStatistics } from '@/utils/sub2apiProviderStatistics'

export function useProviderStatistics(onOverview: (overview: Sub2APIProviderRemoteOverview) => void) {
  const providers = shallowRef<Sub2APIProvider[]>([])
  const overviews = shallowRef<Record<number, Sub2APIProviderRemoteOverview>>({})
  const loaded = ref(false)
  const failed = ref(false)
  let inFlight: Promise<void> | null = null
  let lastLoadedAt = 0

  const refresh = () => {
    if (inFlight) return inFlight
    // Health polls every 15 seconds; financial totals follow the backend's
    // separate cadence and reuse the last complete response between polls.
    if (loaded.value && !failed.value && Date.now() - lastLoadedAt < 30_000) return Promise.resolve()
    inFlight = (async () => {
      try {
        // Explicit empty status includes paused platforms too; the endpoint
        // defaults to active when the query parameter is omitted.
        const all = await listAll({ status: '' })
        const snapshots: Record<number, Sub2APIProviderRemoteOverview> = {}
        // The existing endpoint accepts at most 100 IDs. Keep calls bounded
        // and sequential, and never contact upstream platforms for this view.
        for (let start = 0; start < all.length; start += 100) {
          const batch = await getCachedRemoteOverviews(all.slice(start, start + 100).map(provider => provider.id))
          for (const overview of batch) snapshots[overview.provider_id] = overview
        }
        // Publish a complete refresh atomically. A failed batch preserves the
        // last successful total rather than displaying an understated total.
        providers.value = all
        overviews.value = snapshots
        Object.values(snapshots).forEach(onOverview)
        loaded.value = true
        failed.value = false
        lastLoadedAt = Object.values(snapshots).some(overview => overview.local_statistics_refreshing && !overview.local_statistics_updated_at) ? 0 : Date.now()
      } catch {
        failed.value = true
      }
    })().finally(() => { inFlight = null })
    return inFlight
  }

  return {
    count: computed(() => providers.value.length),
    activeCount: computed(() => providers.value.filter(provider => provider.status === 'active').length),
    metrics: computed(() => providerStatistics(providers.value, overviews.value)),
    loaded,
    failed,
    refresh,
  }
}
