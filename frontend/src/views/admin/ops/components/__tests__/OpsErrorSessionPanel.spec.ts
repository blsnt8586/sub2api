import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, expect, it, vi } from 'vitest'
import OpsErrorSessionPanel from '../OpsErrorSessionPanel.vue'

const { load } = vi.hoisted(() => ({ load: vi.fn() }))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getErrorSessionSnapshot: load } }))
vi.mock('vue-i18n', async (original) => ({ ...await original<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))
afterEach(() => { vi.useRealTimers(); load.mockReset() })

it('loads excerpts only on click and removes them when the snapshot expires', async () => {
  vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
  load.mockResolvedValue({ expires_at: new Date(Date.now() + 1000).toISOString(), recent_items: [{ index: 1, role: 'user', type: 'message', text_preview: 'test excerpt' }] })
  const wrapper = mount(OpsErrorSessionPanel, { props: { errorId: 26 } })
  expect(load).not.toHaveBeenCalled()
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(load).toHaveBeenCalledWith(26)
  expect(wrapper.text()).toContain('test excerpt')
  await vi.advanceTimersByTimeAsync(1001)
  expect(wrapper.text()).not.toContain('test excerpt')
  expect(wrapper.text()).toContain('admin.ops.errorDetail.session.unavailable')
  wrapper.unmount()
})

it('handles eviction between loading the detail and viewing its snapshot', async () => {
  load.mockResolvedValue(null)
  const wrapper = mount(OpsErrorSessionPanel, { props: { errorId: 2 } })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.get('[role=status]').text()).toContain('admin.ops.errorDetail.session.unavailable')
  wrapper.unmount()
})

it('shows the first and last inputs across pages, with instructions and tool output', async () => {
  const items = Array.from({ length: 41 }, (_, i) => ({ type: 'function_call_output', output: `result-${i + 1}-end` }))
  load.mockResolvedValue({ expires_at: new Date(Date.now() + 60000).toISOString(), request_context: { instructions: 'diagnostic instructions', input: items } })
  const wrapper = mount(OpsErrorSessionPanel, { props: { errorId: 3 } })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('diagnostic instructions')
  expect(wrapper.findAll('li')).toHaveLength(20)
  expect(wrapper.text()).toContain('result-1-end')
  const [prev, next] = wrapper.findAll('nav button')
  await next.trigger('click')
  await next.trigger('click')
  expect(wrapper.findAll('li')).toHaveLength(1)
  expect(wrapper.text()).toContain('result-41-end')
  expect(next.attributes('disabled')).toBeDefined()
  await prev.trigger('click')
  expect(wrapper.text()).toContain('result-21-end')
  await wrapper.get('button').trigger('click')
  expect(wrapper.text()).not.toContain('result-21-end')
  wrapper.unmount()
})

it.each(['messages', 'contents', 'requests', 'prompt'])('renders the original %s context for non-Responses protocols', async (field) => {
  const input = field === 'prompt' ? 'complete-original-prompt' : [{ role: 'user', content: 'complete-original-input' }]
  load.mockResolvedValue({
    expires_at: new Date(Date.now() + 60000).toISOString(),
    input_field: field,
    request_context: { system: 'original-system-instruction', [field]: input }
  })
  const wrapper = mount(OpsErrorSessionPanel, { props: { errorId: 8 } })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.findAll('li')).toHaveLength(1)
  expect(wrapper.get('li').text()).toContain(field === 'prompt' ? 'complete-original-prompt' : 'complete-original-input')
  expect(wrapper.get('details').text()).toContain('original-system-instruction')
  expect(wrapper.get('details').text()).not.toContain('complete-original-')
  wrapper.unmount()
})

it.each([
  ['body_not_read', 'bodyNotRead'],
  ['no_body', 'noBody']
])('explains %s without pretending the full session was saved', async (reason, key) => {
  load.mockResolvedValue({ expires_at: new Date(Date.now() + 60000).toISOString(), omitted_reason: reason })
  const wrapper = mount(OpsErrorSessionPanel, { props: { errorId: 9 } })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain(`admin.ops.errorDetail.session.${key}`)
  expect(wrapper.find('li').exists()).toBe(false)
  wrapper.unmount()
})

it.each(['messages', 'contents'])('paginates %s contexts without duplicating them in request fields', async (field) => {
  load.mockResolvedValue({ expires_at: new Date(Date.now() + 60000).toISOString(), input_field: field, request_context: { system: 'instructions', [field]: Array.from({ length: 21 }, (_, i) => ({ content: `entry-${i + 1}-end` })) } })
  const wrapper = mount(OpsErrorSessionPanel, { props: { errorId: 4 } })
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.findAll('li')).toHaveLength(20)
  expect(wrapper.get('details').text()).toContain('instructions')
  expect(wrapper.get('details').text()).not.toContain('entry-1-end')
  await wrapper.findAll('nav button')[1].trigger('click')
  expect(wrapper.findAll('li')).toHaveLength(1)
  expect(wrapper.text()).toContain('entry-21-end')
  wrapper.unmount()
})
