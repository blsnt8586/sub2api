import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { createI18n } from 'vue-i18n'
import AnthropicCacheTTLField from '../AnthropicCacheTTLField.vue'
import zh from '@/i18n/locales/zh/admin/overview'

describe('AnthropicCacheTTLField', () => {
  it('renders the current setting and emits all three policy values', async () => {
    const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh: { admin: zh } } })
    const wrapper = mount(AnthropicCacheTTLField, {
      props: { id: 'group-ttl', modelValue: '1h' },
      global: { plugins: [i18n] },
    })
    const select = wrapper.get<HTMLSelectElement>('select')
    expect(select.element.value).toBe('1h')
    expect(select.findAll('option').map(option => option.text())).toEqual([
      '跟随请求（不覆写）', '5 分钟', '1 小时',
    ])
    for (const option of ['5m', '', '1h']) {
      await select.setValue(option)
    }
    expect(wrapper.emitted('update:modelValue')).toEqual([['5m'], [''], ['1h']])
  })
})
