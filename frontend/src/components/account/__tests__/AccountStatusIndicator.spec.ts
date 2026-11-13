import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AccountStatusIndicator from '../AccountStatusIndicator.vue'
import type { Account } from '@/types'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

vi.mock('@/utils/format', async () => {
  const actual = await vi.importActual<typeof import('@/utils/format')>('@/utils/format')
  return {
    ...actual,
    formatCountdown: () => '1h'
  }
})

function makeAccount(overrides: Partial<Account>): Account {
  return {
    id: 1,
    name: 'account',
    platform: 'antigravity',
    type: 'oauth',
    proxy_id: null,
    concurrency: 1,
    priority: 1,
    status: 'active',
    error_message: null,
    last_used_at: null,
    expires_at: null,
    auto_pause_on_expired: true,
    created_at: '2026-03-15T00:00:00Z',
    updated_at: '2026-03-15T00:00:00Z',
    schedulable: true,
    rate_limited_at: null,
    rate_limit_reset_at: null,
    overload_until: null,
    temp_unschedulable_until: null,
    temp_unschedulable_reason: null,
    session_window_start: null,
    session_window_end: null,
    session_window_status: null,
    ...overrides,
  }
}

describe('AccountStatusIndicator', () => {
  it.each([
    'upstream_404_model_not_found',
    'upstream_401_model_not_found',
    'upstream_400_codex_plan_gated_model',
  ])('shows unavailable without a rate-limit countdown or credits fallback for %s', (reason) => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          platform: 'openai',
          type: 'apikey',
          extra: {
            allow_overages: true,
            model_rate_limits: {
              'gpt-6.1-terra': {
                rate_limited_at: '2026-11-09T15:27:00Z',
                rate_limit_reset_at: '2099-11-09T15:57:00Z',
                reason,
              },
            },
          },
        }),
      },
      global: { stubs: { Icon: true } },
    })

    const badge = wrapper.get('[data-test="model-unavailable"]')
    expect(badge.text()).toContain('gpt-6.1-terra')
    expect(badge.text()).toContain('admin.accounts.status.modelUnavailable')
    expect(badge.text()).not.toContain('1h')
    expect(wrapper.text()).toContain('admin.accounts.status.modelUnavailableHint')
    expect(wrapper.text()).not.toContain('admin.accounts.status.modelRateLimitedUntil')
    expect(wrapper.text()).not.toContain('admin.accounts.status.modelCreditOveragesUntil')
    expect(wrapper.text()).not.toContain('⚡')
  })

  it('keeps genuine rate-limit countdowns and hides expired unavailable models', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          extra: {
            model_rate_limits: {
              'gpt-6.1-terra': {
                rate_limited_at: '2020-01-01T00:00:00Z',
                rate_limit_reset_at: '2020-01-01T00:30:00Z',
                reason: 'upstream_404_model_not_found',
              },
              'gpt-6.1-sol': {
                rate_limited_at: '2026-11-09T15:27:00Z',
                rate_limit_reset_at: '2099-11-09T15:57:00Z',
                reason: 'upstream_429',
              },
            },
          },
        }),
      },
      global: { stubs: { Icon: true } },
    })
    expect(wrapper.find('[data-test="model-unavailable"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('gpt-6.1-terra')
    expect(wrapper.text()).toContain('gpt-6.1-sol')
    expect(wrapper.text()).toContain('1h')
    expect(wrapper.text()).toContain('admin.accounts.status.modelRateLimitedUntil')
  })

  it('shows model recovery instead of the internal isolation expiry and keeps details accessible', async () => {
    const account = makeAccount({
      status: 'error',
      schedulable: false,
      error_message: 'Custom error code 503: Service temporarily unavailable',
      temp_unschedulable_until: '9999-01-01T00:00:00Z',
      temp_unschedulable_reason: 'hybrid health: incident-token'
    })
    const wrapper = mount(AccountStatusIndicator, { props: { account }, global: { stubs: { Icon: true } } })
    expect(wrapper.get('button.badge').text()).toBe('admin.accounts.status.recoveryProbing')
    expect(wrapper.text()).toContain('admin.accounts.status.recoveryProbeHint')
    expect(wrapper.text()).not.toContain('admin.accounts.status.tempUnschedulableUntil')
    expect(wrapper.text()).not.toContain('9999')
    await wrapper.get('button.badge').trigger('click')
    expect(wrapper.emitted('show-temp-unsched')?.[0]).toEqual([account])

    await wrapper.setProps({ account: makeAccount({ temp_unschedulable_until: '2099-01-01T00:00:00Z', temp_unschedulable_reason: 'ordinary cooldown' }) })
    expect(wrapper.text()).toContain('admin.accounts.status.tempUnschedulableUntil')
    expect(wrapper.text()).not.toContain('admin.accounts.status.recoveryProbing')
  })

  it('Claude 5 系列模型限流时显示 Opus 和 Sonnet 的短别名', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          extra: {
            model_rate_limits: {
              'claude-opus-5': {
                rate_limited_at: '2026-07-28T00:00:00Z',
                rate_limit_reset_at: '2099-07-28T00:00:00Z'
              },
              'claude-sonnet-5': {
                rate_limited_at: '2026-07-28T00:00:00Z',
                rate_limit_reset_at: '2099-07-28T00:00:00Z'
              },
              'claude-sonnet-5-5': {
                rate_limited_at: '2026-09-28T00:00:00Z',
                rate_limit_reset_at: '2099-09-28T00:00:00Z'
              }
            }
          }
        })
      },
      global: {
        stubs: {
          Icon: true
        }
      }
    })

    expect(wrapper.text()).toContain('COpus5')
    expect(wrapper.text()).toContain('CSon5')
    expect(wrapper.text()).toContain('CSon55')
    expect(wrapper.text()).not.toContain('claude-sonnet-5')
  })

  it.each([
    ['claude-fable-5-2', 'CFable52'],
    ['claude-mythos-5-2', 'CMythos52']
  ])('shows a short rate-limit badge for %s', (model, alias) => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          platform: 'anthropic',
          extra: {
            model_rate_limits: {
              [model]: {
                rate_limited_at: '2026-11-10T00:00:00Z',
                rate_limit_reset_at: '2099-11-10T00:00:00Z'
              }
            }
          }
        })
      },
      global: { stubs: { Icon: true } }
    })
    expect(wrapper.text()).toContain(alias)
    expect(wrapper.text()).not.toContain(model)
  })

  it('Grok 账号额度限流时显示自动恢复时间而非临时不可调度', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          id: 5,
          name: 'grok-free-1',
          platform: 'grok',
          rate_limited_at: '2026-07-11T12:00:00Z',
          rate_limit_reset_at: '2099-07-11T13:00:00Z',
          temp_unschedulable_until: '2099-07-11T12:30:00Z',
          temp_unschedulable_reason: 'legacy grok rate limited'
        })
      },
      global: {
        stubs: {
          Icon: true
        }
      }
    })

    expect(wrapper.find('.badge-warning').text()).toBe('admin.accounts.status.rateLimited')
    expect(wrapper.text()).toContain('admin.accounts.status.rateLimitedAutoResume')
    expect(wrapper.text()).not.toContain('admin.accounts.status.tempUnschedulable')
  })

  it('模型限流 + overages 启用 + 无 AICredits key → 显示 ⚡ (credits_active)', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          id: 1,
          name: 'ag-1',
          extra: {
            allow_overages: true,
            model_rate_limits: {
              'claude-sonnet-4-5': {
                rate_limited_at: '2026-03-15T00:00:00Z',
                rate_limit_reset_at: '2099-03-15T00:00:00Z'
              }
            }
          }
        })
      },
      global: {
        stubs: {
          Icon: true
        }
      }
    })

    expect(wrapper.text()).toContain('⚡')
    expect(wrapper.text()).toContain('CSon45')
  })

  it('模型限流 + overages 未启用 → 普通限流样式（无 ⚡）', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          id: 2,
          name: 'ag-2',
          extra: {
            model_rate_limits: {
              'claude-sonnet-4-5': {
                rate_limited_at: '2026-03-15T00:00:00Z',
                rate_limit_reset_at: '2099-03-15T00:00:00Z'
              }
            }
          }
        })
      },
      global: {
        stubs: {
          Icon: true
        }
      }
    })

    expect(wrapper.text()).toContain('CSon45')
    expect(wrapper.text()).not.toContain('⚡')
  })

  it('AICredits key 生效 → 显示积分已用尽 (credits_exhausted)', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          id: 3,
          name: 'ag-3',
          extra: {
            allow_overages: true,
            model_rate_limits: {
              'AICredits': {
                rate_limited_at: '2026-03-15T00:00:00Z',
                rate_limit_reset_at: '2099-03-15T00:00:00Z'
              }
            }
          }
        })
      },
      global: {
        stubs: {
          Icon: true
        }
      }
    })

    expect(wrapper.text()).toContain('admin.accounts.status.creditsExhausted')
  })

  it('模型限流 + overages 启用 + AICredits key 生效 → 普通限流样式（积分耗尽，无 ⚡）', () => {
    const wrapper = mount(AccountStatusIndicator, {
      props: {
        account: makeAccount({
          id: 4,
          name: 'ag-4',
          extra: {
            allow_overages: true,
            model_rate_limits: {
              'claude-sonnet-4-5': {
                rate_limited_at: '2026-03-15T00:00:00Z',
                rate_limit_reset_at: '2099-03-15T00:00:00Z'
              },
              'AICredits': {
                rate_limited_at: '2026-03-15T00:00:00Z',
                rate_limit_reset_at: '2099-03-15T00:00:00Z'
              }
            }
          }
        })
      },
      global: {
        stubs: {
          Icon: true
        }
      }
    })

    // 模型限流 + 积分耗尽 → 不应显示 ⚡
    expect(wrapper.text()).toContain('CSon45')
    expect(wrapper.text()).not.toContain('⚡')
    // AICredits 积分耗尽状态应显示
    expect(wrapper.text()).toContain('admin.accounts.status.creditsExhausted')
  })
})
