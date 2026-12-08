import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { ref } from 'vue'
import Sub2APIProvidersView from '../Sub2APIProvidersView.vue'

const { list, health, statisticsRefresh, showError } = vi.hoisted(() => ({
  list: vi.fn(), health: vi.fn(), statisticsRefresh: vi.fn(), showError: vi.fn(),
}))
vi.mock('@/api/admin', () => ({ adminAPI: {
  sub2apiProviders: { list, getHealthOverview: health },
  proxies: { getAll: vi.fn().mockResolvedValue([]) },
} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key }),
}))
vi.mock('@/composables/useAdminQuality', () => ({ useAdminQuality: () => ({
  snapshot: ref(null), loading: ref(false), failed: ref(false), load: vi.fn(),
}) }))
vi.mock('@/composables/useProviderStatistics', () => ({ useProviderStatistics: () => ({
  count: ref(0), activeCount: ref(0), metrics: ref([]), loaded: ref(false), failed: ref(false), refresh: statisticsRefresh,
}) }))

const page = (id: number) => ({ items: [{ id, name: `provider-${id}`, status: 'active' }], total: 1, pages: 1 })
const mountView = () => shallowMount(Sub2APIProvidersView, { global: { stubs: {
  AppLayout: { template: '<div><slot /></div>' },
  Sub2APIProviderCard: { props: ['provider'], template: '<div data-test="provider-card">{{ provider.name }}</div>' },
} } })

describe('provider page loading', () => {
  let wrapper: ReturnType<typeof mountView> | undefined
  beforeEach(() => {
    vi.clearAllMocks()
    list.mockResolvedValue(page(1))
    health.mockReturnValue(new Promise(() => {}))
    statisticsRefresh.mockReturnValue(new Promise(() => {}))
  })
  afterEach(() => { wrapper?.unmount(); wrapper = undefined })

  it('renders cards as soon as the list arrives while health and financial statistics remain pending', async () => {
    wrapper = mountView()
    await flushPromises()
    expect(wrapper.get('[data-test="provider-card"]').text()).toBe('provider-1')
    expect(wrapper.find('[aria-busy="true"]').exists()).toBe(false)
    expect(health).toHaveBeenCalledWith([1])
    expect(statisticsRefresh).toHaveBeenCalledTimes(1)
  })

  it('keeps the newest list when a slower previous request finishes later', async () => {
    let resolveFirst!: (value: ReturnType<typeof page>) => void
    list.mockReturnValueOnce(new Promise(resolve => { resolveFirst = resolve }))
    wrapper = mountView()
    await flushPromises()
    // A filter change starts a second request while the first is still pending.
    wrapper.findComponent({ name: 'Select' }).vm.$emit('change')
    await flushPromises()
    expect(wrapper.get('[data-test="provider-card"]').text()).toBe('provider-1')
    resolveFirst(page(2))
    await flushPromises()
    expect(wrapper.get('[data-test="provider-card"]').text()).toBe('provider-1')
    expect(health).toHaveBeenCalledTimes(1)
  })
})
