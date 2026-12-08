import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Sub2APIProvider, Sub2APIProviderRemoteOverview } from '@/api/admin/sub2apiProviders'
import { useProviderStatistics } from '../useProviderStatistics'
import { providerStatistics, providerMetricColor, providerTodayConsumed, providerTodayUsage, providerUsage } from '@/utils/sub2apiProviderStatistics'

const { listAll, getCachedRemoteOverviews } = vi.hoisted(() => ({ listAll: vi.fn(), getCachedRemoteOverviews: vi.fn() }))
vi.mock('@/api/admin/sub2apiProviders', () => ({ listAll, getCachedRemoteOverviews }))

const provider = (id: number, status = 'active') => ({ id, status }) as Sub2APIProvider
const overview = (id: number, fields: Partial<Sub2APIProviderRemoteOverview> = {}) => ({
  provider_id: id, available: true, remote_today_available: true, balance: 20, ...fields,
}) as Sub2APIProviderRemoteOverview
const usage = (fields = {}) => ({
  dashboard_available: true, today_actual_cost: 3, today_estimated_upstream_cost: 2, today_estimated_cost_available: true, today_tokens: 1000, total_recharged: 50,
  funding_summary_available: true, ...fields,
}) as NonNullable<Sub2APIProviderRemoteOverview['usage']>
const profit = (fields = {}) => ({
  available: true, month_profit_available: true, cumulative_profit_available: true,
  today_gross_profit: 2, month_gross_profit: 10, cumulative_gross_profit: 30, ...fields,
}) as NonNullable<Sub2APIProviderRemoteOverview['profit']>

describe('provider statistics', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    listAll.mockReset()
    getCachedRemoteOverviews.mockReset()
  })

  it('includes paused platforms and sums amounts with the same remote/local fallback as cards', () => {
    const metrics = providerStatistics([provider(1), provider(2, 'inactive')], {
      1: overview(1, { usage: usage(), profit: profit() }),
      2: overview(2, {
        balance: -1,
        usage: usage({ dashboard_available: false, funding_summary_available: false, today_actual_cost: 999 }),
        local_usage: usage({ today_actual_cost: 99, today_estimated_upstream_cost: 4, today_estimated_cost_available: true, today_tokens: 3000 }),
        profit: profit({ today_gross_profit: -5, month_gross_profit: -3, cumulative_gross_profit: 4 }),
      }),
    })
    expect(Object.fromEntries(metrics.map(metric => [metric.key, metric.value]))).toEqual({
      todayConsumed: 7, todayTokens: 4000, totalRecharged: 50, balance: 19,
      todayProfit: -3, monthProfit: 7, cumulativeProfit: 34,
    })
    expect(metrics.find(metric => metric.key === 'totalRecharged')).toMatchObject({ available: 1, total: 2 })
    expect(metrics.find(metric => metric.key === 'todayConsumed')).toMatchObject({ value: 7, estimated: 1, available: 2, total: 2 })
    expect(providerTodayConsumed(overview(2, { usage: usage({ dashboard_available: false }), local_usage: usage({ today_actual_cost: 999, today_estimated_upstream_cost: 4, today_estimated_cost_available: true }) }))).toEqual({ value: 4, estimated: true })
  })

  it('keeps unavailable totals distinct from zero and checks each profit period independently', () => {
    const metrics = providerStatistics([provider(1), provider(2)], {
      1: overview(1, {
        available: false, balance: 999,
        usage: usage({ dashboard_available: false, funding_summary_available: false }),
        profit: profit({ available: false, month_gross_profit: 0, cumulative_profit_available: false }),
      }),
      2: overview(2, { balance: Number.NaN }),
    })
    for (const metric of metrics) {
      if (metric.key === 'monthProfit') expect(metric).toMatchObject({ value: 0, available: 1, total: 2 })
      else expect(metric).toMatchObject({ value: null, available: 0, total: 2 })
    }
    expect(providerStatistics([], {}).every(metric => metric.value === 0)).toBe(true)
    expect(providerMetricColor('balance', -1)).toContain('text-red-700')
    expect(providerMetricColor('todayProfit', 0)).toContain('text-emerald-700')
    expect(providerMetricColor('todayProfit', null)).toContain('text-gray-400')
  })

  it('uses current local usage for today while retaining dated remote lifetime assets', () => {
    const stale = overview(27, {
      remote_today_available: false,
      sampled_at: '2026-11-14T04:09:12Z',
      usage: usage({ today_actual_cost: 0.016731394, today_tokens: 119163, total_tokens: 9104831 }),
      local_usage: usage({ today_estimated_upstream_cost: 4.01394846, today_tokens: 7082101 }),
    })
    expect(providerTodayConsumed(stale)).toEqual({ value: 4.01394846, estimated: true })
    expect(providerTodayUsage(stale)?.today_tokens).toBe(7082101)
    expect(providerUsage(stale)?.total_tokens).toBe(9104831)
    const metrics = providerStatistics([provider(27)], { 27: stale })
    expect(metrics.find(item => item.key === 'todayConsumed')).toMatchObject({ value: 4.01394846, estimated: 1 })
    expect(metrics.find(item => item.key === 'todayTokens')?.value).toBe(7082101)
    expect(metrics.find(item => item.key === 'balance')).toMatchObject({ value: 20, stale: 1 })
    expect(metrics.find(item => item.key === 'todayConsumed')).toMatchObject({ stale: 0 })
    const noLocal = { ...stale, local_usage: null }
    expect(providerTodayConsumed(noLocal)).toBeNull()
    expect(providerTodayUsage(noLocal)).toBeNull()
    expect(providerStatistics([provider(27)], { 27: noLocal }).find(item => item.key === 'todayTokens')).toMatchObject({ value: null, available: 0 })
  })

  it('includes New API wallet funding in the total independently of request statistics', () => {
    const metrics = providerStatistics([provider(1), { ...provider(2), provider_type: 'newapi' }], {
      1: overview(1, { usage: usage() }),
      2: overview(2, {
        balance: 20.04,
        usage: usage({
          total_recharged: 160, total_consumed: 139.96,
          funding_summary_available: true, funding_summary_source: 'balance_plus_consumed',
          dashboard_available: false,
        }),
      }),
    })
    expect(metrics.find(metric => metric.key === 'totalRecharged')).toMatchObject({ value: 210, available: 2, total: 2 })
  })

  it('loads all platforms with an explicit empty status and batches more than 100 IDs', async () => {
    listAll.mockResolvedValue(Array.from({ length: 205 }, (_, i) => provider(i + 1, i === 0 ? 'inactive' : 'active')))
    getCachedRemoteOverviews.mockImplementation(async (ids: number[]) => ids.map(id => overview(id)))
    const onOverview = vi.fn()
    const state = useProviderStatistics(onOverview)
    await state.refresh()

    expect(listAll).toHaveBeenCalledWith({ status: '' })
    expect(getCachedRemoteOverviews.mock.calls.map(([ids]) => ids.length)).toEqual([100, 100, 5])
    expect(state.count.value).toBe(205)
    expect(state.activeCount.value).toBe(204)
    expect(state.metrics.value.find(metric => metric.key === 'balance')?.value).toBe(4100)
    expect(onOverview).toHaveBeenCalledTimes(205)
    expect(state.failed.value).toBe(false)
  })

  it('preserves the last complete totals when a later batch fails, then recovers and removes deleted platforms', async () => {
    listAll.mockResolvedValueOnce([provider(1)])
    getCachedRemoteOverviews.mockResolvedValueOnce([overview(1)])
    const state = useProviderStatistics(vi.fn())
    await state.refresh()
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 31_000)
    listAll.mockResolvedValueOnce(Array.from({ length: 101 }, (_, i) => provider(i + 1)))
    getCachedRemoteOverviews.mockResolvedValueOnce([overview(1, { balance: 100 })]).mockRejectedValueOnce(new Error('offline'))
    await state.refresh()
    expect(state.failed.value).toBe(true)
    expect(state.loaded.value).toBe(true)
    expect(state.count.value).toBe(1)
    expect(state.metrics.value.find(metric => metric.key === 'balance')?.value).toBe(20)

    listAll.mockResolvedValueOnce([])
    await state.refresh()
    expect(state.failed.value).toBe(false)
    expect(state.count.value).toBe(0)
    expect(state.metrics.value.every(metric => metric.value === 0)).toBe(true)
  })

  it('reuses a complete response for 30 seconds and retries pending cold statistics on the next poll', async () => {
    const clock = vi.spyOn(Date, 'now').mockReturnValue(1_800_000_000_000)
    listAll.mockResolvedValue([provider(1)])
    getCachedRemoteOverviews.mockResolvedValue([overview(1)])
    const state = useProviderStatistics(vi.fn())
    await state.refresh()
    clock.mockReturnValue(1_800_000_015_000)
    await state.refresh()
    expect(listAll).toHaveBeenCalledTimes(1)
    clock.mockReturnValue(1_800_000_031_000)
    getCachedRemoteOverviews.mockResolvedValue([overview(1, { local_statistics_refreshing: true })])
    await state.refresh()
    expect(listAll).toHaveBeenCalledTimes(2)
    await state.refresh()
    expect(listAll).toHaveBeenCalledTimes(3)
  })

  it('coalesces overlapping polling and manual refreshes and retries initial failures', async () => {
    listAll.mockRejectedValueOnce(new Error('offline'))
    const state = useProviderStatistics(vi.fn())
    await state.refresh()
    expect(state.loaded.value).toBe(false)
    expect(state.failed.value).toBe(true)
    listAll.mockResolvedValueOnce([provider(1)])
    getCachedRemoteOverviews.mockResolvedValueOnce([overview(1)])
    const first = state.refresh()
    const second = state.refresh()
    expect(first).toBe(second)
    await first
    expect(listAll).toHaveBeenCalledTimes(2)
    expect(state.loaded.value).toBe(true)
    expect(state.failed.value).toBe(false)
  })
})
