import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import CyberShrineRecordsView from '../CyberShrineRecordsView.vue'
import shrine from '@/i18n/locales/zh/shrine'
import common from '@/i18n/locales/zh/common'
import { listShrineRecords } from '@/api/admin/cyberShrine'

vi.mock('@/api/admin/cyberShrine', () => ({ listShrineRecords: vi.fn() }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('@/api/client', () => ({ apiClient: {} }))
const list = vi.mocked(listShrineRecords)
const result = {
  items: [{ user_id: 42, username: 'Reader', email: 'reader@example.test', day: '2026-12-14', guardian: 'gemini' as const,
    fortune: 0, amount_usd: 0.27, created_at: '2026-12-13T16:10:02Z' }],
  total: 82, total_amount_usd: 21.23,
}
function render() {
  return mount(CyberShrineRecordsView, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...common, shrine } } })],
      stubs: {
        TablePageLayout: { template: '<div><slot name="filters"/><slot name="table"/><slot name="pagination"/></div>' },
        DataTable: {
          props: ['data', 'columns', 'loading', 'rowKey'],
          template: '<div v-if="data.length"><slot name="cell-user_id" :row="data[0]"/><slot name="cell-fortune" :row="data[0]"/><slot name="cell-created_at" :row="data[0]"/></div><slot v-else name="empty" />',
        },
        Pagination: { template: `<button id="next" @click="$emit('update:page', 2)">Next</button>` },
        Icon: true,
      },
    },
  })
}
let wrapper: ReturnType<typeof render>
beforeEach(() => { list.mockReset().mockResolvedValue(result) })
afterEach(() => wrapper.unmount())

describe('shrine records', () => {
  it('shows matching totals, Beijing time and the original fortune, and keeps applied filters while paging', async () => {
    wrapper = render()
    await flushPromises()
    expect(wrapper.get('dl').text()).toContain('21.23')
    expect(wrapper.text()).toContain('reader@example.test')
    expect(wrapper.text()).toContain(shrine.gemini.fortunes.f0)
    expect(wrapper.get('time').text()).toContain('00:10:02')
    await wrapper.get('select').setValue('gemini')
    await wrapper.get('input[type="text"]').setValue('42')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    await wrapper.get('select').setValue('claude')
    await wrapper.get('#next').trigger('click')
    expect(list.mock.lastCall?.[0]).toMatchObject({ page: 2, guardian: 'gemini', user_id: '42' })
  })

  it('shows the same original text and source as the user scroll', async () => {
    list.mockResolvedValueOnce({ ...result, items: [{ ...result.items[0], fortune: 12 }] })
    wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('星河 · 醉后不知天在水，满船清梦压星河。 · 唐珙《题龙阳县青草湖》')
  })

  it('resolves a modern reading by its stored ID rather than the current rotation', async () => {
    list.mockResolvedValueOnce({ ...result, items: [{ ...result.items[0], fortune: 51 }] })
    wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('心愿 · 小小的愿望，也值得装进行囊。 · 听歌随想 ·《蜗牛》')
  })

  it('ignores superseded requests and offers a retry when loading fails', async () => {
    let finish: (data: typeof result) => void = () => {}
    list.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    list.mockRejectedValueOnce(new Error('unavailable'))
    wrapper = render()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(list.mock.calls[0][1].aborted).toBe(true)
    finish(result)
    await flushPromises()
    expect(wrapper.text()).not.toContain('reader@example.test')
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('reader@example.test')
  })
})
