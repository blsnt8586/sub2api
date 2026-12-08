import { describe, it, expect, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import CodexRadarView from '../CodexRadarView.vue'
import point from './fixtures/radarBenchSummary.json'
const mocks = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('@/api/codexradar', () => ({ getCodexRadarSummary: mocks.get }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
describe('RadarBench display', () => {
 it('keeps the previous RadarBench snapshot usable during a rolling upgrade', async () => {
  mocks.get.mockResolvedValue({data:{intelligence:{score_max:150,expected:1,fresh:1,points:[{...point,stale:false,observed_at:'2026-10-15T07:00:00Z'}]}}})
  const w=mount(CodexRadarView); await flushPromises()
  expect(w.text()).toContain('100.5')
  expect(w.find('.matrix-table').exists()).toBe(true)
  expect(w.findAll('.matrix-heading th')).toHaveLength(7)
  expect(mocks.get).toHaveBeenCalledTimes(1)
  w.unmount()
 })
 it('ranks models by all available effort scores and shows only the official totals', async () => {
  const now = new Date().toISOString()
  mocks.get.mockResolvedValue({ data: { intelligence: {
   benchmark: 'codex-four-weighted-150-v2', score_max: 150, expected: 4, fresh: 4,
   efforts: ['ultra', 'low'], task_weights: { combined: 60, pompeii: 45, pelican: 22.5, candy: 22.5 },
   points: [
    { model: 'gpt-6.1-sol', effort: 'low', score: 0, cost_usd: .37, model_elapsed_seconds: 554.4, observed_at: now,
     source_scores: { combined: { score: 58, cost_usd: .13, model_elapsed_seconds: 170, asset_path: '/assets/codex-four-task-sol.svg' }, candy: { score: 100, correct: true } } },
    { model: 'gpt-6.1-sol', effort: 'ultra', score: 149.78, observed_at: now },
    { model: 'gpt-6.2-astra', effort: 'ultra', score: 148.8375, cost_usd: 4.63, model_elapsed_seconds: 2126.4, observed_at: now,
     source_scores: { combined: { score: 99, cost_usd: 2, model_elapsed_seconds: 900 }, candy: { score: 0, correct: false } } },
    { model: 'gpt-6.2-astra', effort: 'low', score: null, observed_at: now },
   ],
  } } })
  const w = mount(CodexRadarView)
  await flushPromises()
  expect(w.find('.model-name').text()).toContain('GPT-6.2 Astra')
  expect(w.find('.score-tile').text()).toContain('148.84')
  expect(w.find('.top-score').text()).toContain('149.78')
  expect(w.findAll('.score-tile').at(-1)?.text()).toContain('0.00')
  expect(w.findAll('.score-tile').length).toBe(3)
  expect(w.find('.missing-score').attributes('title')).toBe('暂无评分')
  expect(w.text()).not.toMatch(/秦始皇|费用|耗时|原作|\$4\.63|35\.44/)
  w.unmount()
 })
 it('offers refresh on total failure', async () => {
  mocks.get.mockResolvedValue({data:null})
  const w=mount(CodexRadarView);await flushPromises()
  expect(w.text()).toContain('原站数据暂不可用')
  expect(w.find('.toolbar-button').attributes('aria-label')).toBe('刷新')
  w.unmount()
 })
 it('marks aged observations stale and preserves scores when refresh fails', async () => {
  mocks.get.mockResolvedValue({data:{intelligence:{score_max:150,expected:1,fresh:1,points:[{...point,stale:false,observed_at:new Date(Date.now()-7200000).toISOString()}]}}})
  const w=mount(CodexRadarView)
  await flushPromises()
  expect(w.find('.stale-status').text()).toContain('待更新')
  mocks.get.mockRejectedValueOnce(new Error('offline'))
  await w.find('.toolbar-button').trigger('click')
  await flushPromises()
  expect(w.text()).toContain('100.5')
  expect(w.find('[role="alert"]').text()).toContain('保留上次显示的数据')
  w.unmount()
 })

})
