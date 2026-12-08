import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ShrineRitual from '../ShrineRitual.vue'
import zh from '@/i18n/locales/zh/shrine'
import type { ShrineStatus } from '@/api/cyberShrine'

const { getStatus, offer, refreshUser } = vi.hoisted(() => ({
  getStatus: vi.fn(), offer: vi.fn(), refreshUser: vi.fn(),
}))
vi.mock('@/api/cyberShrine', async () => ({
  ...await vi.importActual('@/api/cyberShrine'),
  getShrineStatus: getStatus, lightIncense: offer,
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ refreshUser }) }))

const initial = (): ShrineStatus => ({
  day: '2026-11-30', next_reset: new Date(Date.now() + 3600_000).toISOString(),
  min_usd: 0.1, max_usd: 0.5, weekly_cap_usd: 3, weekly_earned_usd: 0,
  weekly_remaining_usd: 3, weekly_cap_reached: false,
  weekly_reset: '2026-12-07T00:00:00+08:00', offering: null,
})
const wrappers: ReturnType<typeof mount>[] = []
function render() {
  const wrapper = mount(ShrineRitual, {
    props: { open: true },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { shrine: zh } } })],
      stubs: { GuardianGallery: true, Icon: true },
    },
  })
  wrappers.push(wrapper)
  return wrapper
}
beforeEach(() => {
  vi.resetAllMocks()
  getStatus.mockResolvedValue(initial())
  refreshUser.mockResolvedValue(undefined)
})
afterEach(() => wrappers.splice(0).forEach(w => w.unmount()))

describe('shrine weekly credit budget', () => {
  it('shows the range and a remaining amount below the configured minimum', async () => {
    getStatus.mockResolvedValue({ ...initial(), weekly_earned_usd: 2.95, weekly_remaining_usd: 0.05 })
    const w = render()
    await flushPromises()
    expect(w.text()).toContain('$0.05～$0.05')
    expect(w.text()).toContain('本周已领 $2.95 / $3.00')
  })

  it('disables claiming when the weekly cap is reached', async () => {
    getStatus.mockResolvedValue({ ...initial(), weekly_earned_usd: 3, weekly_remaining_usd: 0, weekly_cap_reached: true })
    const w = render()
    await flushPromises()
    const button = w.findAll('button').find(b => b.text().includes('本周赠送额度已领完'))!
    expect(button.attributes('disabled')).toBeDefined()
    await button.trigger('click')
    expect(offer).not.toHaveBeenCalled()
    expect(w.text()).toContain('下周一再来领额度')
  })

  it('shows a paused message when the administrator sets the weekly cap to zero', async () => {
    getStatus.mockResolvedValue({ ...initial(), weekly_cap_usd: 0, weekly_remaining_usd: 0, weekly_cap_reached: true })
    const w = render()
    await flushPromises()
    const button = w.findAll('button').find(b => b.text().includes('赠送额度暂时关闭'))!
    expect(button.attributes('disabled')).toBeDefined()
    expect(w.text()).not.toContain('下周一再来领额度')
    await button.trigger('click')
    expect(offer).not.toHaveBeenCalled()
  })

  it('shows exhaustion when another request consumed the remaining credit', async () => {
    offer.mockResolvedValue({ ...initial(), weekly_earned_usd: 3, weekly_remaining_usd: 0, weekly_cap_reached: true })
    const w = render()
    await flushPromises()
    await w.findAll('button').find(b => b.text().includes('点一炷香'))!.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('本周赠送额度已领完')
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })

  it('recovers a lost response without issuing another award', async () => {
    const received: ShrineStatus = {
      ...initial(), weekly_earned_usd: 3, weekly_remaining_usd: 0, weekly_cap_reached: true,
      offering: { guardian: 'gpt', fortune: 0, amount_usd: 0.2 },
    }
    getStatus.mockResolvedValueOnce(initial()).mockResolvedValue(received)
    offer.mockRejectedValue(new Error('response lost'))
    const w = render()
    await flushPromises()
    await w.findAll('button').find(b => b.text().includes('点一炷香'))!.trigger('click')
    await flushPromises()
    expect(w.text()).toContain('$0.20 额度已到账')
    expect(w.text()).toContain('本周已领 $3.00 / $3.00')
    expect(offer).toHaveBeenCalledTimes(1)
  })
})
