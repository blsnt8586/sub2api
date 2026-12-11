import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import type { OpsErrorDetail } from '@/api/admin/ops'
import OpsSchedulingDiagnostics from '../OpsSchedulingDiagnostics.vue'

vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key, te: () => false }) }))
const detail = (overrides: Partial<OpsErrorDetail> = {}) => ({ ...overrides } as OpsErrorDetail)

describe('OpsSchedulingDiagnostics', () => {
  it('does not invent missing historical evidence', () => {
    const wrapper = mount(OpsSchedulingDiagnostics, { props: { detail: detail() } })
    expect(wrapper.find('section').exists()).toBe(false)
  })
  it('renders bounded scheduling decisions and final completion separately', () => {
    const wrapper = mount(OpsSchedulingDiagnostics, { props: { detail: detail({
      duration_ms: 12345, provider_error_code: 'upstream_stream_read_error',
      scheduling_diagnostics: { gateway_first_output_ms: 96000, candidate_pool_size: 5, candidates: [{ account_id: 21, reason: 'user_health_avoidance' }, { account_id: 22, reason: 'unknown_future_reason' }], failed_upstream_attempts: 2, last_account_id: 24, final_account_id: 24, outcome: 'completed', truncated: true }
    }) } })
    expect(wrapper.text()).toContain('12345 ms')
    expect(wrapper.text()).toContain('96000 ms')
    expect(wrapper.text()).toContain('upstream_stream_read_error')
    expect(wrapper.text()).toContain('#21')
    expect(wrapper.text()).toContain('user_health_avoidance')
    expect(wrapper.text()).toContain('unknown_future_reason')
    expect(wrapper.text()).toContain('scheduling.unknownExpiry')
    expect(wrapper.text()).toContain('scheduling.truncated')
    expect(wrapper.text()).toContain('scheduling.outcomes.completed')
  })
  it('renders total timing without requiring session capture', () => {
    const wrapper = mount(OpsSchedulingDiagnostics, { props: { detail: detail({ duration_ms: 0 }) } })
    expect(wrapper.text()).toContain('0 ms')
    expect(wrapper.find('table').exists()).toBe(false)
  })
})
