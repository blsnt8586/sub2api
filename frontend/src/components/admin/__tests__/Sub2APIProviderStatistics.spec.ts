import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import Sub2APIProviderStatistics from '../Sub2APIProviderStatistics.vue'
import zh from '@/i18n/locales/zh'

const props = {
  count: 4, activeCount: 3, loaded: true, failed: false,
  metrics: [
    { key: 'balance' as const, value: 125.5, available: 3, total: 4 },
    { key: 'todayProfit' as const, value: -2, available: 4, total: 4 },
    { key: 'totalRecharged' as const, value: null, available: 0, total: 4 },
  ],
}
const render = (overrides = {}) => mount(Sub2APIProviderStatistics, {
  props: { ...props, ...overrides },
  global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] },
})

describe('provider statistics overview', () => {
  it('labels partial totals, renders unavailable values as dashes and keeps losses red', () => {
    const wrapper = render()
    expect(wrapper.text()).toContain('启用 3 · 停用 1')
    expect(wrapper.get('[data-test="statistics-balance"]').text()).toContain('部分数据 · 3/4 个平台')
    expect(wrapper.get('[data-test="statistics-todayProfit"] dd').classes()).toContain('text-red-700')
    expect(wrapper.get('[data-test="statistics-totalRecharged"]').text()).toContain('—')
    expect(wrapper.text()).toContain('全部平台（含停用）')
  })

  it('shows initial loading and reports stale statistics after refresh failures', async () => {
    const wrapper = render({ loaded: false })
    expect(wrapper.attributes('aria-busy')).toBe('true')
    expect(wrapper.get('[data-test="statistics-platform-count"]').text()).not.toContain('启用 3')
    await wrapper.setProps({ loaded: true, failed: true })
    expect(wrapper.text()).toContain('刷新失败，保留上次统计')
    expect(wrapper.get('[data-test="statistics-balance"]').text()).toContain('125.50')
  })
})
