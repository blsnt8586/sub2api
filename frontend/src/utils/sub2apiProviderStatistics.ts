import type { Sub2APIProvider, Sub2APIProviderRemoteOverview } from '@/api/admin/sub2apiProviders'

export const providerUsage = (overview?: Sub2APIProviderRemoteOverview | null) => {
  if (overview?.usage?.dashboard_available) return overview.usage
  if (overview?.local_usage?.dashboard_available) return overview.local_usage
  return null
}

export type ProviderStatisticKey = 'todayConsumed' | 'todayTokens' | 'totalRecharged' | 'balance' | 'todayProfit' | 'monthProfit' | 'cumulativeProfit'
export type ProviderStatistic = { key: ProviderStatisticKey; value: number | null; available: number; total: number }

export function providerStatistics(providers: Sub2APIProvider[], overviews: Record<number, Sub2APIProviderRemoteOverview | null>) {
  const keys: ProviderStatisticKey[] = ['todayConsumed', 'todayTokens', 'totalRecharged', 'balance', 'todayProfit', 'monthProfit', 'cumulativeProfit']
  return keys.map((key): ProviderStatistic => {
    let sum = 0
    let available = 0
    for (const provider of providers) {
      const overview = overviews[provider.id]
      const usage = providerUsage(overview)
      const profit = overview?.profit
      // Keep the card's availability flags and cost sources. Missing values
      // must not silently become zero, especially for unsupported recharge APIs.
      const value = {
        todayConsumed: usage?.today_actual_cost,
        todayTokens: usage?.today_tokens,
        totalRecharged: overview?.usage?.funding_summary_available ? overview.usage.total_recharged : null,
        balance: overview?.available ? overview.balance : null,
        todayProfit: profit?.available ? profit.today_gross_profit : null,
        monthProfit: profit?.month_profit_available ? profit.month_gross_profit : null,
        cumulativeProfit: profit?.cumulative_profit_available ? profit.cumulative_gross_profit : null,
      }[key]
      if (value != null && Number.isFinite(value)) {
        sum += value
        available++
      }
    }
    return { key, value: available > 0 || providers.length === 0 ? sum : null, available, total: providers.length }
  })
}

export function providerMetricColor(key: string, value: number | null) {
  if (value == null || !Number.isFinite(value)) return 'text-gray-400 dark:text-dark-400'
  if (value < 0) return 'text-red-700 dark:text-red-400'
  if (key.toLowerCase().includes('profit')) return 'text-emerald-700 dark:text-emerald-400'
  if (key === 'balance') return 'text-blue-700 dark:text-blue-400'
  if (key === 'totalRecharged' || key === 'total-recharged') return 'text-indigo-700 dark:text-indigo-400'
  if (key === 'todayConsumed' || key === 'today-consumed') return 'text-amber-700 dark:text-amber-400'
  return 'text-violet-700 dark:text-violet-400'
}
