import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import FarmLeaderboard from '../FarmLeaderboard.vue'
import type { FarmLeaderboard as Leaderboard } from '@/api/tokenPark'
import { demoFarmLeaderboard } from '../leaderboardDemo'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/tokenPark', () => ({ getFarmLeaderboard: get }))
afterEach(() => vi.resetAllMocks())
const response = { entries: [{ rank: 1, display_name: '匿名账户-1234', score: 10, plots: 6, level: 1, harvested: 3, upgrades: 0, is_current_user: true }], my_rank: 1, total_players: 1, week: 3000 }

describe('farm leaderboard', () => {
  it('loads the weekly board and switches to estate and harvest', async () => {
    get.mockResolvedValue(response)
    const w = mount(FarmLeaderboard)
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('weekly')
    expect(w.find('.leaderboard-summary').text()).toContain('我的名次 #1')
    expect(w.find('.leaderboard-rows .me').text()).toContain('我')
    await w.findAll('.leaderboard-tabs button')[1]!.trigger('click')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('estate')
    expect(w.find('.leaderboard-value').text()).toBe('6块')
    await w.findAll('.leaderboard-tabs button')[2]!.trigger('click')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('harvest')
    expect(w.find('.leaderboard-value').text()).toBe('3次')
    w.unmount()
  })
  it('shows a retry after failure and handles an empty board', async () => {
    get.mockRejectedValueOnce(new Error('offline'))
    const w = mount(FarmLeaderboard)
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(true)
    get.mockResolvedValue({ entries: [], my_rank: 0, total_players: 0, week: 3000 })
    await w.find('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('本周还没有上榜')
    w.unmount()
  })
  it('explains a missing backend route and keeps samples separate from cloud scores', async () => {
    get.mockRejectedValueOnce({ status: 404 })
    const w = mount(FarmLeaderboard, { props: { saveStatus: 'pending' } })
    await flushPromises()
    expect(w.find('[role="alert"]').text()).toContain('排行榜服务尚未更新')
    expect(w.find('[role="alert"]').text()).toContain('重启后端')
    expect(w.find('.leaderboard-rows').exists()).toBe(false)
    await w.find('.leaderboard-demo-toggle').trigger('click')
    await flushPromises()
    expect(w.find('.leaderboard-source').text()).toContain('示例排行 · 模拟数据')
    expect(w.find('.leaderboard-demo-notice').text()).toContain('不会保存或参与真实排名')
    expect(w.find('.leaderboard-sync').exists()).toBe(false)
    expect(w.find('.leaderboard-refresh').exists()).toBe(false)
    expect(w.findAll('.leaderboard-rows li')).toHaveLength(8)
    expect(w.find('.leaderboard-rows .me').text()).toContain('我的示例农场')
    expect(w.find('.leaderboard-summary').text()).toContain('示例名次')
    expect(get).toHaveBeenCalledTimes(1)
    await w.findAll('.leaderboard-tabs button')[1]!.trigger('click')
    expect(w.find('.leaderboard-rows li').text()).toContain('青禾庄园')
    expect(w.find('.leaderboard-value').text()).toBe('400块')
    expect(get).toHaveBeenCalledTimes(1)
    get.mockResolvedValue(response)
    await w.find('.leaderboard-demo-toggle').trigger('click')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('estate')
    expect(w.find('.leaderboard-demo-notice').exists()).toBe(false)
    expect(w.findAll('.leaderboard-rows li')).toHaveLength(1)
    expect(w.find('.leaderboard-rows').text()).not.toContain('青禾庄园')
    expect(w.find('.leaderboard-summary').text()).toContain('我的名次 #1')
    expect(w.find('.leaderboard-sync').exists()).toBe(true)
    w.unmount()
  })
  it('keeps late API results from replacing an explicitly selected demo', async () => {
    let resolve!: (data: Leaderboard) => void
    get.mockReturnValueOnce(new Promise<Leaderboard>(done => { resolve = done }))
    const w = mount(FarmLeaderboard)
    await w.find('.leaderboard-demo-toggle').trigger('click')
    resolve(response)
    await flushPromises()
    expect(w.findAll('.leaderboard-rows li')).toHaveLength(8)
    expect(w.find('.leaderboard-source').text()).toContain('示例排行')
    expect(w.text()).not.toContain('匿名账户-1234')
    w.unmount()
  })
  it('keeps sample scores within the elapsed week and applies each ranking order', () => {
    for (const now of [Date.parse('2026-11-15T15:59:59Z'), Date.parse('2026-11-15T16:00:00Z'), Date.parse('2026-11-16T16:00:00Z')]) {
      const weekly = demoFarmLeaderboard('weekly', now)
      const elapsedDays = Math.floor((now + 8 * 3600000) / 86400000) + 3 - weekly.week * 7 + 1
      expect(weekly.entries.every(p => p.score > 0 && p.score <= 170 * elapsedDays)).toBe(true)
      for (const board of ['weekly', 'estate', 'harvest'] as const) {
        const demo = demoFarmLeaderboard(board, now)
        const metric = board === 'weekly' ? 'score' : board === 'estate' ? 'plots' : 'harvested'
        expect(demo.entries.map(p => p[metric])).toEqual(demo.entries.map(p => p[metric]).sort((a, b) => b - a))
        expect(demo.entries.map(p => p.rank)).toEqual([1, 2, 3, 4, 5, 6, 7, 8])
        expect(demo.my_rank).toBe(demo.entries.find(p => p.is_current_user)!.rank)
        expect(demo.total_players).toBe(8)
      }
    }
    const estate = demoFarmLeaderboard('estate')
    expect(estate.entries.filter(p => p.plots === 96).map(p => p.upgrades)).toEqual([7, 5])
  })
  it('ignores an older response after switching boards and shows unsaved progress', async () => {
    let resolve!: (data: Leaderboard) => void
    get.mockReturnValueOnce(new Promise<Leaderboard>(done => { resolve = done }))
    const w = mount(FarmLeaderboard, { props: { saveStatus: 'pending' } })
    expect(w.find('.leaderboard-sync').text()).toContain('尚未同步')
    get.mockResolvedValue({ ...response, total_players: 7 })
    await w.findAll('.leaderboard-tabs button')[1]!.trigger('click')
    await flushPromises()
    resolve(response)
    await flushPromises()
    expect(w.find('.leaderboard-summary').text()).toContain('7 位农场主')
    expect(w.find('.leaderboard-summary').text()).toContain('庄园成长')
    await w.setProps({ saveStatus: 'conflict' })
    expect(w.find('.leaderboard-sync').text()).toContain('载入最新云端')
    w.unmount()
  })
})
