import { flushPromises, mount } from '@vue/test-utils'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  appStore: {
    apiBaseUrl: 'https://api.example.test/v1',
    publicSettingsLoaded: true,
    fetchPublicSettings: vi.fn(),
  },
}))

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mocks.push }),
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => mocks.appStore,
}))

vi.mock('@/components/layout/AppLayout.vue', () => ({
  default: defineComponent({
    name: 'AppLayout',
    setup(_props, { slots }) {
      return () => h('div', { 'data-test': 'app-layout' }, slots.default?.())
    },
  }),
}))

const sourceDocument = readFileSync(resolve(process.cwd(), 'public/usage-docs/index.html'), 'utf8')

describe('UsageDocsView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('fetch', vi.fn(async () => ({ ok: true, text: async () => sourceDocument })))
  })

  it('renders the existing API guide inside the application layout', async () => {
    const { default: UsageDocsView } = await import('../UsageDocsView.vue')
    const wrapper = mount(UsageDocsView)
    await flushPromises()

    expect(wrapper.get('[data-test="app-layout"] .api-docs-page').exists()).toBe(true)
    expect(wrapper.find('#quickstart').exists()).toBe(true)
    expect(wrapper.find('#chat').exists()).toBe(true)
    expect(wrapper.find('#images').exists()).toBe(true)
    expect(wrapper.find('#videos').exists()).toBe(true)
    expect(wrapper.find('.topbar').exists()).toBe(false)
    expect(wrapper.find('iframe').exists()).toBe(false)
    expect(wrapper.get('[data-api-base]').text()).toBe('https://api.example.test/v1')
  })

  it('updates the video request example for the selected model', async () => {
    const { default: UsageDocsView } = await import('../UsageDocsView.vue')
    const wrapper = mount(UsageDocsView)
    await flushPromises()

    await wrapper.get<HTMLSelectElement>('#video-model').setValue('h3')

    const example = wrapper.get('#video-create').text()
    expect(example).toContain('"model": "MiniMax-H3"')
    expect(example).toContain('"seconds": "5"')
    expect(example).toContain('"resolution": "768P"')
    expect(example).not.toContain('"aspect_ratio"')
  })

  it('keeps documentation links within the SPA', async () => {
    const { default: UsageDocsView } = await import('../UsageDocsView.vue')
    const wrapper = mount(UsageDocsView)
    await flushPromises()

    await wrapper.get('a[href="/keys"]').trigger('click')

    expect(mocks.push).toHaveBeenCalledWith('/keys')
  })
})
