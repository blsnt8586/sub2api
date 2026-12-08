import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AccountHealthPolicyBadge from '../AccountHealthPolicyBadge.vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string, params?: Record<string, unknown>) => `${key}${params ? JSON.stringify(params) : ''}` })
}))

describe('AccountHealthPolicyBadge', () => {
  it('keeps manual accounts separate from the managed health lane', () => {
    const wrapper = mount(AccountHealthPolicyBadge, { props: { account: { provider_id: null } } })
    expect(wrapper.text()).toContain('healthPolicy.manual')
    expect(wrapper.attributes('title')).toContain('manualHint')
    expect(wrapper.attributes('title')).not.toContain('enabledHint')
  })
  it('shows the actual configured distinct-user policy', () => {
    const wrapper = mount(AccountHealthPolicyBadge, { props: { account: {
      provider_id: 18,
      provider_health: { provider_name: 'synthetic-provider', state: 'enabled', account_failure_users: 3, window_seconds: 300 }
    } } })
    expect(wrapper.text()).toContain('synthetic-provider')
    expect(wrapper.attributes('title')).toContain('enabledHint')
    expect(wrapper.attributes('title')).toContain('"users":3')
  })
  it.each(['disabled', 'unconfigured', 'unavailable', 'unknown', undefined] as const)('never claims enabled monitoring for %s', (state) => {
    const wrapper = mount(AccountHealthPolicyBadge, { props: { account: { provider_id: 18, provider_health: state ? { provider_name: '', state } : undefined } } })
    expect(wrapper.text()).toContain('#18')
    expect(wrapper.attributes('title')).not.toContain('enabledHint')
    expect(wrapper.attributes('title')).not.toContain('manualHint')
  })
})
