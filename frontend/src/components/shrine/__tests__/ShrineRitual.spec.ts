import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ShrineRitual from '../ShrineRitual.vue'
import { anthology, dailyVerseId, firstVerseId, verseCount } from '../anthology'
import zh from '@/i18n/locales/zh/shrine'
import en from '@/i18n/locales/en/shrine'
import type { ShrineStatus } from '@/api/cyberShrine'

const roles = ['gpt', 'claude', 'gemini', 'deepseek'] as const

const { getStatus, offer, auth } = vi.hoisted(() => ({
  getStatus: vi.fn(),
  offer: vi.fn(),
  auth: { isAdmin: false, refreshUser: vi.fn() },
}))
vi.mock('@/api/cyberShrine', async () => ({
  ...(await vi.importActual('@/api/cyberShrine')),
  getShrineStatus: getStatus,
  lightIncense: offer,
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))

const initial = (): ShrineStatus => ({
  day: '2026-11-30',
  next_reset: new Date(Date.now() + 3600_000).toISOString(),
  min_usd: 0.1,
  max_usd: 0.5,
  unlock_recharge_usd: 10,
  recharge_remaining_usd: 0,
  unlocked: true,
  monthly_cap_usd: 3,
  monthly_earned_usd: 0,
  monthly_remaining_usd: 3,
  monthly_cap_reached: false,
  monthly_reset: '2026-12-01T00:00:00+08:00',
  offering: null,
})
const wrappers: ReturnType<typeof mount>[] = []
function render(locale = 'zh', initialStatus?: Promise<ShrineStatus | null>) {
  const wrapper = mount(ShrineRitual, {
    props: { open: true, initialStatus },
    global: {
      plugins: [createI18n({ legacy: false, locale, messages: { zh: { shrine: zh }, en: { shrine: en } } })],
      stubs: { Icon: true },
    },
  })
  wrappers.push(wrapper)
  return wrapper
}
beforeEach(() => {
  vi.resetAllMocks()
  getStatus.mockResolvedValue(initial())
  auth.isAdmin = false
  auth.refreshUser.mockResolvedValue(undefined)
})
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.restoreAllMocks()
})

describe('shrine recharge gate', () => {
  const gated = () => ({ ...initial(), unlocked: false, unlock_recharge_usd: 12.5, recharge_remaining_usd: 2.51 })

  it('keeps the scroll sealed until recharged and refreshes eligibility on reopen', async () => {
    getStatus.mockResolvedValueOnce(gated())
    const w = render()
    await w.setProps({ onlineRecharge: true })
    await flushPromises()
    const panel = w.get('.ritual[aria-hidden="false"]')
    expect(panel.text()).toContain('累计充值满 $12.50 即可解锁')
    expect(panel.text()).toContain('还需充值 $2.51')
    expect(panel.get('.recharge').text()).toBe('去充值')
    expect(w.find('.offer, .verse, .credited').exists()).toBe(false)
    await panel.get('.recharge').trigger('click')
    expect(w.emitted('recharge')).toHaveLength(1)
    expect(offer).not.toHaveBeenCalled()
    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    expect(w.get('.offer').text()).toBe(zh.light)
    expect(w.find('.recharge').exists()).toBe(false)
  })

  it('does not reveal the read-only fortune when the user is locked and rewards are paused', async () => {
    getStatus.mockResolvedValue({ ...gated(), monthly_cap_usd: 0, monthly_cap_reached: true, read_only_fortune: 51 })
    const w = render()
    await flushPromises()
    expect(w.find('.verse, .offer, .credited').exists()).toBe(false)
    expect(w.get('.recharge').text()).toBe(zh.redeem)
  })

  it('shows the updated threshold instead of a retry if eligibility changed while open', async () => {
    getStatus.mockResolvedValueOnce(initial()).mockResolvedValue(gated())
    offer.mockRejectedValue(new Error('SHRINE_RECHARGE_REQUIRED'))
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    await flushPromises()
    expect(w.get('.unlock').text()).toContain('$12.50')
    expect(w.find('[role="alert"], .offer, .credited').exists()).toBe(false)
    expect(offer).toHaveBeenCalledOnce()
  })

  it('keeps a real receipt visible if the threshold was raised afterwards', async () => {
    getStatus.mockResolvedValue({ ...gated(), offering: { guardian: 'gpt', fortune: 17, amount_usd: 0.2 } })
    const w = render()
    await flushPromises()
    expect(w.get('.credited').text()).toContain('$0.20')
    expect(w.find('.recharge, .offer').exists()).toBe(false)
  })

  it('allows unlimited local admin practice without issuing credit below the threshold', async () => {
    auth.isAdmin = true
    getStatus.mockResolvedValue(gated())
    const w = render()
    await flushPromises()
    for (const role of roles) {
      await w.get(`button[data-guardian="${role}"]`).trigger('click')
      await w.get('.ritual[aria-hidden="false"] .offer').trigger('click')
      expect(w.find('.verse').exists()).toBe(true)
      expect(w.find('.credited, .recharge').exists()).toBe(false)
    }
    expect(offer).not.toHaveBeenCalled()
    expect(auth.refreshUser).not.toHaveBeenCalled()
  })
})

describe('shrine monthly credit budget', () => {
  it('shows no amount or range on the unopened scroll, even below the configured minimum', async () => {
    getStatus.mockResolvedValue({ ...initial(), monthly_earned_usd: 2.95, monthly_remaining_usd: 0.05 })
    const w = render()
    await flushPromises()
    expect(w.text()).not.toContain('$')
    expect(w.text()).not.toContain('随机领')
    expect(w.find('.ritual-action small').exists()).toBe(false)
    expect(w.get('.ritual-copy .offer').attributes('disabled')).toBeUndefined()
    expect(w.text()).not.toContain('本月已领')
    expect(w.text()).not.toContain('每人每月累计限额')
    expect(w.find('.budget-track').exists()).toBe(false)
  })

  it('disables claiming when the monthly cap is reached', async () => {
    getStatus.mockResolvedValue({
      ...initial(),
      monthly_earned_usd: 3,
      monthly_remaining_usd: 0,
      monthly_cap_reached: true,
    })
    const w = render()
    await flushPromises()
    const button = w.findAll('button').find((b) => b.text().includes('本月赠送额度已领完'))!
    expect(button.attributes('disabled')).toBeDefined()
    await button.trigger('click')
    expect(offer).not.toHaveBeenCalled()
    expect(w.text()).toContain('下月 1 日北京时间 00:00 恢复领取')
  })

  it('shows a paused message when the administrator sets the monthly cap to zero', async () => {
    getStatus.mockResolvedValue({
      ...initial(),
      monthly_cap_usd: 0,
      monthly_remaining_usd: 0,
      monthly_cap_reached: true,
    })
    const w = render()
    await flushPromises()
    const button = w.findAll('button').find((b) => b.text().includes('赠送额度暂时关闭'))!
    expect(button.attributes('disabled')).toBeDefined()
    expect(w.text()).not.toContain('下月 1 日北京时间 00:00 恢复领取')
    expect(w.findAll('.source')).toHaveLength(roles.length)
    expect(w.find('.credited').exists()).toBe(false)
    await button.trigger('click')
    expect(offer).not.toHaveBeenCalled()
  })

  it('shows exhaustion when another request consumed the remaining credit', async () => {
    offer.mockResolvedValue({
      ...initial(),
      monthly_earned_usd: 3,
      monthly_remaining_usd: 0,
      monthly_cap_reached: true,
    })
    const w = render()
    await flushPromises()
    await w
      .findAll('button')
      .find((b) => b.text().includes('点一炷香'))!
      .trigger('click')
    await flushPromises()
    expect(w.text()).toContain('本月赠送额度已领完')
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })

  it('recovers a lost response without issuing another award', async () => {
    const received: ShrineStatus = {
      ...initial(),
      monthly_earned_usd: 3,
      monthly_remaining_usd: 0,
      monthly_cap_reached: true,
      offering: { guardian: 'gpt', fortune: 0, amount_usd: 0.2 },
    }
    getStatus.mockResolvedValueOnce(initial()).mockResolvedValue(received)
    offer.mockRejectedValue(new Error('response lost'))
    const w = render()
    await flushPromises()
    await w
      .findAll('button')
      .find((b) => b.text().includes('点一炷香'))!
      .trigger('click')
    await flushPromises()
    expect(w.text()).toContain('$0.20 额度已到账')
    expect(w.text()).not.toContain('本月已领')
    expect(offer).toHaveBeenCalledTimes(1)
  })
})

describe('one daily fortune per guardian', () => {
  it('uses the static poster without video or lights when motion is reduced', async () => {
    const w = render()
    await flushPromises()
    expect(w.get('.portrait img').attributes('src')).toContain('gpt-wangshu-poster.webp')
    expect(w.find('.portrait video, .lights, .preview').exists()).toBe(false)
  })

  it('has 79 consecutive, distinct, attributed readings per guardian', () => {
    const poems = new Set<string>()
    const sources = new Set<string>()
    expect(firstVerseId).toBe(12)
    expect(verseCount).toBe(79)
    for (const role of roles) {
      expect(zh[role].kindled).toMatch(/^.{7}，$/u)
      expect(zh[role].closing).toMatch(/^.{7}。$/u)
      expect(Object.keys(anthology[role])).toHaveLength(verseCount)
      for (let id = firstVerseId; id < firstVerseId + verseCount; id++) {
        const { text, source, seal } = anthology[role][id]!
        expect(text).toMatch(/^.{1,11}\n.{1,11}$/u)
        expect(source.trim().length).toBeGreaterThan(2)
        sources.add(source)
        expect(seal).toHaveLength(2)
        poems.add(text.replace(/[\s，。？！、；：]/gu, ''))
      }
    }
    expect(poems.size).toBe(316)
    expect(sources.size).toBe(316)
  })

  it('interleaves original classics and modern mixed-format readings in the old-server fallback', () => {
    const day = Date.parse('2026-12-16T00:00:00Z') / 86_400_000
    const cycle = Array.from({ length: verseCount }, (_, i) => dailyVerseId(day + i, 13))
    expect(cycle.slice(0, 8)).toEqual([71, 32, 72, 33, 73, 34, 74, 35])
    expect(new Set(cycle).size).toBe(verseCount)
    for (let i = 0; i < cycle.length; i++) {
      if (cycle[i] <= 50) expect(cycle[(i + 1) % cycle.length]).toBeGreaterThan(50)
    }
    expect(dailyVerseId(day + verseCount, 13)).toBe(cycle[0])
  })

  it('preserves the original verse in the English interface', async () => {
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: 'deepseek', fortune: 12, amount_usd: 0.21 },
    })
    const w = render('en')
    await flushPromises()
    expect(w.get('.fortune-heading h3').text()).toBe(en.deepseek.category)
    expect(w.get('.verse').attributes('lang')).toBe('zh')
    expect(w.get('.verse').text()).toBe('长风破浪会有时，\n直挂云帆济沧海。')
    expect(w.get('.source').text()).toBe('李白《行路难·其一》')
    expect(w.find('.reading, .inspiration').exists()).toBe(false)
  })

  it('keeps each scroll sealed before the offering', async () => {
    const w = render()
    await flushPromises()
    expect(w.findAll('.sealed-scroll')).toHaveLength(roles.length)
    expect(w.find('.verse, .seal, .source, .credited').exists()).toBe(false)
    expect(w.text()).not.toContain('寄语')
    const panel = w.get('.ritual[aria-hidden="false"]')
    expect(panel.get('h3').text()).toBe(zh.fortune)
    expect(panel.text()).not.toMatch(/ChatGPT|求解惑|今日可上香/)
    expect(w.get('.guardian-card[aria-pressed="true"]').text()).toContain(zh.gpt.wish)
  })

  it('uses the server verse across a month boundary without issuing credit when capped', async () => {
    const capped = { ...initial(), monthly_cap_reached: true, monthly_remaining_usd: 0 }
    getStatus
      .mockResolvedValueOnce({ ...capped, read_only_fortune: 51 })
      .mockResolvedValue({ ...capped, day: '2026-12-01', read_only_fortune: 12 })
    const w = render()
    await flushPromises()
    const poems = () => w.findAll('.verse').map((verse) => verse.text())
    const first = poems()
    expect(first).toEqual(roles.map((role) => anthology[role][51]!.text))
    expect(w.findAll('.source')).toHaveLength(roles.length)
    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    expect(poems()).toEqual(roles.map((role) => anthology[role][12]!.text))
    expect(w.find('.credited').exists()).toBe(false)
    expect(offer).not.toHaveBeenCalled()
  })
})

describe('reading a receipt', () => {
  it('consumes the concurrent read just once and refreshes normally on reopen', async () => {
    const w = render(
      'zh',
      Promise.resolve({
        ...initial(),
        offering: { guardian: 'gemini', fortune: 15, amount_usd: 0.34 },
      }),
    )
    await flushPromises()
    expect(getStatus).not.toHaveBeenCalled()
    expect(w.get('.gallery').attributes('data-guardian')).toBe('gemini')
    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    expect(getStatus).toHaveBeenCalledOnce()
    expect(w.find('.credited').exists()).toBe(false)
  })

  it('allows a fresh retry if the first read failed before the dialog mounted', async () => {
    const w = render('zh', Promise.resolve(null))
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(true)
    expect(getStatus).not.toHaveBeenCalled()
    await w.get('.ritual-action button').trigger('click')
    await flushPromises()
    expect(getStatus).toHaveBeenCalledOnce()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(w.find('.offer:enabled').exists()).toBe(true)
  })

  it.each(roles)('keeps the %s receipt as the only choice for the day', async (owner) => {
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: owner, fortune: 12, amount_usd: 0.46 },
    })
    const w = render()
    await flushPromises()
    const active = () => w.get('.ritual[aria-hidden="false"]')
    expect(w.get('.gallery .portrait-name').text()).toBe(zh[owner].name)
    expect(w.findAll('.credited')).toHaveLength(1)
    expect(w.get('.credited').text()).toBe('$0.46 额度已到账')
    expect(w.find('.credited [name="check"]').exists()).toBe(false)
    expect(w.findAll('.source')).toHaveLength(1)
    expect(w.findAll('.lock-mark')).toHaveLength(3)
    for (const role of roles) {
      const card = w.get(`button[data-guardian="${role}"]`)
      expect(card.attributes('disabled')).toBeDefined()
      expect(card.attributes('aria-pressed')).toBe(String(role === owner))
      expect(card.attributes('data-locked')).toBe(String(role !== owner))
      await card.trigger('click')
      expect(w.get('.gallery .portrait-name').text()).toBe(zh[owner].name)
    }
    expect(active().get('.fortune-heading h3').text()).toBe(zh[owner].category)
    const card = anthology[owner][12]!
    expect(active().get('.fortune-heading .seal').text()).toBe(card.seal)
    expect(active().get('.inscription > .verse').text()).toBe(card.text)
    expect(active().get('cite.source').text()).toBe(card.source)
    expect(active().find('.reading, .inspiration').exists()).toBe(false)
    expect(active().text()).not.toContain('解签')
    expect(active().text()).not.toContain('今日已上香')
    expect(active().text()).not.toContain(zh[owner].wish)
    expect(active().text()).toContain('$0.46')
    expect(w.find('.offer, .preview, .sealed-scroll').exists()).toBe(false)
    expect(active().text()).not.toContain('寄语')
    expect(getStatus).toHaveBeenCalledTimes(1)
    expect(offer).not.toHaveBeenCalled()
    expect(auth.refreshUser).not.toHaveBeenCalled()
  })

  it('keeps local readings separate from an admin receipt and resets them on the next day', async () => {
    auth.isAdmin = true
    const today = { ...initial(), offering: { guardian: 'claude', fortune: 0, amount_usd: 0.28 } }
    getStatus.mockResolvedValue(today)
    const w = render()
    await flushPromises()
    const active = () => w.get('.ritual[aria-hidden="false"]')
    expect(active().text()).toContain(zh.claude.fortunes.f0)
    expect(active().get('.credited strong').text()).toBe('$0.28')
    await w.get('button[data-guardian="gemini"]').trigger('click')
    expect(w.find('.credited').exists()).toBe(false)
    const readings = new Set<string>()
    for (let i = 0; i < verseCount; i++) {
      await active().get('.offer').trigger('click')
      readings.add(active().get('.verse').text())
    }
    expect(readings.size).toBe(verseCount)
    await active().get('.offer').trigger('click')
    expect(active().get('.verse').text()).toBe(anthology.gemini[51]!.text)
    await w.get('button[data-guardian="claude"]').trigger('click')
    expect(active().get('.credited strong').text()).toBe('$0.28')
    await active().get('.offer').trigger('click')
    expect(active().get('.verse').text()).toBe(anthology.claude[51]!.text)
    expect(w.find('.credited').exists()).toBe(false)
    await w.setProps({ open: false })
    getStatus.mockResolvedValue({
      ...initial(),
      day: '2026-12-01',
      offering: { ...today.offering, fortune: 6 },
    })
    await w.setProps({ open: true })
    await flushPromises()
    expect(active().get('.verse').text()).toBe(zh.claude.fortunes.f6)
    expect(active().get('.seal').text()).toBe(zh.claude.titles.f6)
    expect(active().find('.source, .reading, .inspiration').exists()).toBe(false)
    expect(active().get('.credited strong').text()).toBe('$0.28')
    expect(offer).not.toHaveBeenCalled()
  })

  it('seals all four scrolls on the next server day', async () => {
    getStatus
      .mockResolvedValueOnce({
        ...initial(),
        offering: { guardian: 'gpt', fortune: 12, amount_usd: 0.46 },
      })
      .mockResolvedValue({ ...initial(), day: '2026-12-01' })
    const w = render()
    await flushPromises()
    await w.get('button[data-guardian="claude"]').trigger('click')
    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    expect(w.find('.credited').exists()).toBe(false)
    expect(w.find('.source').exists()).toBe(false)
    expect(w.findAll('.offer')).toHaveLength(4)
    expect(w.findAll('.guardian-card:disabled')).toHaveLength(0)
    await w.get('button[data-guardian="claude"]').trigger('click')
    expect(w.get('.shrine').attributes('data-guardian')).toBe('claude')
    expect(w.findAll('.sealed-scroll')).toHaveLength(roles.length)
  })

  it('keeps the credit but never attributes a different poem to an unknown receipt', async () => {
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: 'gemini', fortune: 999, amount_usd: 0.23 },
    })
    const w = render()
    await flushPromises()
    expect(w.get('.saying').text()).toBe('签文编号 999')
    expect(w.get('.credited strong').text()).toBe('$0.23')
    expect(w.find('.source, .verse, .offer').exists()).toBe(false)
  })

  it('keeps legacy receipts locked to their original guardian', async () => {
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: 'gemini', fortune: 2, amount_usd: 0.23 },
    })
    const w = render()
    await flushPromises()
    const active = () => w.get('.ritual[aria-hidden="false"]')
    expect(active().text()).toContain(zh.gemini.fortunes.f2)
    expect(active().get('h3').text()).toBe(zh.fortune)
    expect(active().find('.seal, .source').exists()).toBe(false)
    expect(active().find('.reading').exists()).toBe(false)
    expect(active().text()).toContain('$0.23 额度已到账')
    await w.get('button[data-guardian="deepseek"]').trigger('click')
    expect(active().text()).toContain(zh.gemini.fortunes.f2)
    expect(w.find('.verse').exists()).toBe(false)
    expect(offer).not.toHaveBeenCalled()
  })
})

describe('one-click rituals', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const matchMedia = window.matchMedia
    vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({ ...matchMedia(query), matches: false }))
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
    vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {})
    vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue()
    vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => {})
    offer.mockResolvedValue({ ...initial(), offering: { guardian: 'gpt', fortune: 12, amount_usd: 0.41 } })
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  async function completeCeremony(w: ReturnType<typeof render>) {
    const clip = w.get('.ceremony video')
    await clip.trigger('playing')
    await clip.trigger('ended')
    await vi.advanceTimersByTimeAsync(2_200)
  }

  async function startPortrait(w: ReturnType<typeof render>) {
    await w.get('.portrait img').trigger('load')
    await vi.advanceTimersByTimeAsync(140)
    await w.get('.portrait video').trigger('playing')
  }

  it('keeps one outgoing still and starts only the last film after rapid switches', async () => {
    const ctx = { resetTransform: vi.fn(), drawImage: vi.fn(), scale: vi.fn() }
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
    const w = render()
    await flushPromises()
    await startPortrait(w)
    const movie = w.get<HTMLVideoElement>('.portrait video').element
    Object.defineProperty(movie, 'readyState', { value: movie.HAVE_CURRENT_DATA })
    await w.get('button[data-guardian="claude"]').trigger('click')
    expect(ctx.drawImage).toHaveBeenCalledWith(movie, 0, 0, 960, 960)
    expect(movie.hasAttribute('src')).toBe(false)
    expect(w.get('canvas.outgoing').attributes('data-crop')).toBe('gpt')
    const oldPoster = w.get('.poster')
    await oldPoster.trigger('load')
    await vi.advanceTimersByTimeAsync(90)
    expect(w.find('video').exists()).toBe(false)
    await w.get('button[data-guardian="deepseek"]').trigger('click')
    expect(w.get('.underlay').attributes('src')).toContain('deepseek-preview.webp')
    await oldPoster.trigger('load')
    await vi.advanceTimersByTimeAsync(90)
    expect(w.find('.poster.ready, video, canvas').exists()).toBe(false)
    await w.get('.poster').trigger('load')
    await vi.advanceTimersByTimeAsync(49)
    expect(w.find('video').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(w.get('video').attributes('src')).toContain('deepseek-tinglan-loop.mp4')
    expect(HTMLMediaElement.prototype.load).toHaveBeenCalledOnce()
  })

  it('keeps the inline image under a failed poster and only reveals playing video', async () => {
    const w = render()
    await flushPromises()
    await w.get('.poster').trigger('error')
    expect(w.get('.underlay').attributes('src')).toContain('gpt-preview.webp')
    expect(w.get('video').attributes('poster')).toBeUndefined()
    expect(w.find('video.ready').exists()).toBe(false)
    await w.get('video').trigger('playing')
    expect(w.find('video.ready').exists()).toBe(true)
    await w.get('video').trigger('error')
    expect(w.find('video, canvas').exists()).toBe(false)
    expect(w.find('.underlay').exists()).toBe(true)
  })

  it('waits for the receipt and matching poster before requesting a film, then lights only decoded frames', async () => {
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: 'deepseek', fortune: 15, amount_usd: 0.34 },
    })
    const w = render()
    expect(w.find('.portrait, video, canvas, .sealed-scroll, .offer').exists()).toBe(false)
    await flushPromises()
    const poster = w.get('.portrait img')
    expect(poster.attributes('src')).toContain('deepseek-tinglan-poster.webp')
    expect(w.find('video, canvas').exists()).toBe(false)
    await poster.trigger('load')
    expect(w.get('video').attributes('src')).toContain('deepseek-tinglan-loop.mp4')
    expect(w.find('canvas').exists()).toBe(false)
    await w.get('video').trigger('playing')
    expect(w.find('.lights').exists()).toBe(true)
  })

  it('does not compete with an immediate offering and releases the clip on close', async () => {
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    await w.get('.portrait img').trigger('load')
    expect(w.find('.portrait video').exists()).toBe(false)
    const clip = w.get('.ceremony video')
    await w.setProps({ open: false })
    expect(clip.attributes('src')).toBeUndefined()
    expect(HTMLMediaElement.prototype.load).toHaveBeenCalledOnce()
  })

  it('pauses the portrait until the dissolve and releases the old stream when switching', async () => {
    auth.isAdmin = true
    const w = render()
    await flushPromises()
    await startPortrait(w)
    const movie = w.get('.portrait video')
    await w.get('.offer').trigger('click')
    expect(HTMLMediaElement.prototype.pause).toHaveBeenCalledOnce()
    const clip = w.get('.ceremony video')
    await clip.trigger('playing')
    await clip.trigger('ended')
    expect(HTMLMediaElement.prototype.play).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(1_000)
    expect(HTMLMediaElement.prototype.play).toHaveBeenCalledOnce()
    expect(w.get('.portrait video').element).toBe(movie.element)
    await w.get('button[data-guardian="gemini"]').trigger('click')
    expect(movie.attributes('src')).toBeUndefined()
    expect(clip.attributes('src')).toBeUndefined()
    expect(w.find('video, canvas').exists()).toBe(false)
    expect(HTMLMediaElement.prototype.load).toHaveBeenCalledTimes(2)
  })

  it('holds a still and gives the ceremony the connection when the portrait is still downloading', async () => {
    const ctx = { resetTransform: vi.fn(), drawImage: vi.fn(), scale: vi.fn() }
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockReturnValue(ctx as unknown as CanvasRenderingContext2D)
    const w = render()
    await flushPromises()
    await startPortrait(w)
    const frame = w.get('canvas').element
    const movie = w.get<HTMLVideoElement>('.portrait video').element
    Object.defineProperties(movie, {
      networkState: { value: movie.NETWORK_LOADING },
      readyState: { value: movie.HAVE_CURRENT_DATA },
    })
    await w.get('.offer').trigger('click')
    expect(ctx.drawImage).toHaveBeenCalledWith(movie, 0, 0, 960, 960)
    expect(w.get('.portrait canvas').element).toBe(frame)
    expect(w.find('.lights, .portrait video').exists()).toBe(false)
    expect(movie.hasAttribute('src')).toBe(false)
    await completeCeremony(w)
    expect(w.get('.portrait video').element).not.toBe(movie)
    expect(w.find('canvas').exists()).toBe(false)
    await w.get('.portrait video').trigger('playing')
    expect(w.find('.lights').exists()).toBe(true)
  })

  it('falls back to the matching poster only for the portrait that failed', async () => {
    const w = render()
    await flushPromises()
    await startPortrait(w)
    const film = w.get('.portrait video')
    expect(film.attributes('src')).toContain('gpt-wangshu-loop.mp4')
    expect(film.attributes('poster')).toBe(w.get('.portrait img').attributes('src'))
    await film.trigger('error')
    expect(w.get('.portrait img').attributes('src')).toContain('gpt-wangshu-poster.webp')
    expect(w.find('.portrait video, .lights').exists()).toBe(false)
    await w.get('button[data-guardian="claude"]').trigger('click')
    await startPortrait(w)
    await film.trigger('error')
    expect(w.get('.portrait video').attributes('src')).toContain('claude-yingtang-loop.mp4')
    expect(w.find('.portrait canvas.lights').exists()).toBe(true)
  })

  it('loads only the selected film, with its own first-frame poster', async () => {
    const w = render()
    await flushPromises()
    for (const role of roles) {
      await w.get(`button[data-guardian="${role}"]`).trigger('click')
      await startPortrait(w)
      const name = `${role}-${en[role].name.toLowerCase()}`
      expect(w.findAll('.portrait video')).toHaveLength(1)
      const movie = w.get('.portrait video')
      expect(movie.attributes('src')).toContain(`${name}-loop.mp4`)
      expect(movie.attributes('poster')).toContain(`${name}-poster.webp`)
      expect(w.get('.portrait img').attributes('src')).toBe(movie.attributes('poster'))
    }
    await w.setProps({ open: false })
    expect(w.find('video, canvas').exists()).toBe(false)
  })

  it('keeps the full poem and last frame through a pause, then dissolves before revealing the receipt', async () => {
    const w = render()
    await flushPromises()
    const active = () => w.get('.ritual[aria-hidden="false"]')
    const button = active().get('.offer')
    await Promise.all([button.trigger('click'), button.trigger('click')])
    await flushPromises()
    expect(active().find('.seal').exists()).toBe(false)
    expect(active().text()).toContain(zh.gpt.kindled)
    expect(active().find('button').exists()).toBe(false)
    expect(active().find('.credited').exists()).toBe(false)
    const clip = w.get<HTMLVideoElement>('.ceremony video')
    const phase = () => w.get('.ceremony').attributes('data-ceremony')
    expect(phase()).toBe('loading')
    await vi.advanceTimersByTimeAsync(4_000)
    await clip.trigger('playing')
    expect(phase()).toBe('playing')
    Object.defineProperty(clip.element, 'duration', { value: 4.6 })
    await vi.advanceTimersByTimeAsync(4_300)
    clip.element.currentTime = 4.3
    await clip.trigger('timeupdate')
    expect(phase()).toBe('playing')
    expect(active().find('.seal, .credited').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(300)
    await clip.trigger('ended')
    await vi.advanceTimersByTimeAsync(999)
    expect(phase()).toBe('holding')
    expect(active().text()).toContain(zh.gpt.closing)
    expect(active().find('.seal, .source, .credited').exists()).toBe(false)
    // Late media events must not restart the hold or the poem.
    await clip.trigger('playing')
    await clip.trigger('ended')
    await vi.advanceTimersByTimeAsync(1)
    expect(phase()).toBe('returning')
    await vi.advanceTimersByTimeAsync(1_199)
    expect(active().find('.seal, .source, .credited').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(1)
    expect(w.find('.ceremony').exists()).toBe(false)
    expect(active().get('.seal').text()).toBe('知止')
    expect(active().get('.verse').text()).toBe('时止则止，\n时行则行。')
    expect(active().get('.source').text()).toBe('《周易·艮》')
    expect(active().get('.credited strong').text()).toBe('$0.41')
    expect(active().find('button').exists()).toBe(false)
    expect(active().text()).not.toContain('重温上香')
    expect(offer).toHaveBeenCalledTimes(1)
    expect(offer).toHaveBeenCalledWith('gpt', initial().day)
    expect(auth.refreshUser).toHaveBeenCalledTimes(1)
  })

  it.each(roles)(
    'offers once from the only button inside the %s scroll and plays its own ceremony',
    async (role) => {
      const w = render()
      await flushPromises()
      await w.get(`button[data-guardian="${role}"]`).trigger('click')
      await startPortrait(w)
      const panel = w.get('.ritual[aria-hidden="false"]')
      expect(w.find('.portrait canvas.lights').exists()).toBe(true)
      expect(panel.findAll('button')).toHaveLength(1)
      expect(panel.find('.preview, .ritual-action small').exists()).toBe(false)
      expect(panel.text()).not.toMatch(/试演|随机领|\$/)
      const button = panel.get('.ritual-copy .offer')
      expect(button.text()).toBe(zh.light)
      expect(offer).not.toHaveBeenCalled()
      offer.mockResolvedValueOnce({
        ...initial(),
        offering: { guardian: role, fortune: 12, amount_usd: 0.32 },
      })
      await button.trigger('click')
      await flushPromises()
      expect(w.find('.portrait canvas.lights').exists()).toBe(false)
      expect(panel.findAll('.invocation span').map((line) => line.text())).toEqual([
        zh[role].kindled,
        zh[role].closing,
      ])
      expect(panel.find('button').exists()).toBe(false)
      expect(w.find('.ceremony button').exists()).toBe(false)
      expect(w.get('.ceremony video').attributes()).toHaveProperty('autoplay')
      expect(panel.text()).toContain(zh.lighting)
      expect(w.get('.ceremony video').attributes('src')).toContain(`${role}-rite.mp4`)
      await completeCeremony(w)
      expect(w.find('.portrait canvas.lights').exists()).toBe(true)
      expect(panel.find('.sealed-scroll, .offer').exists()).toBe(false)
      expect(panel.get('.credited strong').text()).toBe('$0.32')
      expect(offer).toHaveBeenCalledTimes(1)
      expect(offer).toHaveBeenCalledWith(role, initial().day)
      expect(auth.refreshUser).toHaveBeenCalledTimes(1)
    },
  )

  it('keeps the received guardian locked even if the movie fails', async () => {
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    await flushPromises()
    await w.get('.ceremony video').trigger('error')
    expect(w.get('.seal').text()).toBe('知止')
    await w.get('button[data-guardian="claude"]').trigger('click')
    expect(w.find('.offer, .preview').exists()).toBe(false)
    expect(w.get('.ritual[aria-hidden="false"] .seal').text()).toBe('知止')
    expect(offer).toHaveBeenCalledTimes(1)
  })

  it('lets an administrator keep offering with any guardian without another credit', async () => {
    auth.isAdmin = true
    const w = render()
    const active = () => w.get('.ritual[aria-hidden="false"]')
    await flushPromises()
    await active().get('.offer').trigger('click')
    await flushPromises()
    await completeCeremony(w)
    expect(active().get('.credited strong').text()).toBe('$0.41')
    expect(w.findAll('.guardian-card:enabled')).toHaveLength(roles.length)
    for (const role of roles) {
      await w.get(`button[data-guardian="${role}"]`).trigger('click')
      expect(w.get('.portrait-name').text()).toBe(zh[role].name)
      if (role !== 'gpt') expect(w.find('.credited').exists()).toBe(false)
      for (let attempt = 0; attempt < 2; attempt++) {
        await active().get('.offer').trigger('click')
        expect(w.get('.ceremony video').attributes('src')).toContain(`${role}-rite.mp4`)
        await completeCeremony(w)
        const slot = role === 'gpt' ? [52, 13][attempt] : [51, 12][attempt]
        expect(active().get('.verse').text()).toBe(anthology[role][slot]!.text)
        expect(w.find('.credited, .lock-mark').exists()).toBe(false)
      }
    }
    expect(offer).toHaveBeenCalledTimes(1)
    expect(auth.refreshUser).toHaveBeenCalledTimes(1)
  })

  it('runs the administrator experience even when the daily receipt is absent and credit is paused', async () => {
    auth.isAdmin = true
    getStatus.mockResolvedValue({
      ...initial(),
      monthly_cap_usd: 0,
      monthly_remaining_usd: 0,
      monthly_cap_reached: true,
    })
    const w = render()
    await flushPromises()
    const active = () => w.get('.ritual[aria-hidden="false"]')
    await w.get('button[data-guardian="gemini"]').trigger('click')
    const before = active().get('.verse').text()
    await active().get('.offer').trigger('click')
    await completeCeremony(w)
    expect(active().get('.verse').text()).not.toBe(before)
    expect(active().text()).toContain(zh.practiceHint)
    expect(w.find('.credited').exists()).toBe(false)
    expect(offer).not.toHaveBeenCalled()
    expect(auth.refreshUser).not.toHaveBeenCalled()
  })

  it('follows the confirmed guardian if another tab submitted first', async () => {
    offer.mockResolvedValueOnce({
      ...initial(),
      offering: { guardian: 'deepseek', fortune: 6, amount_usd: 0.23 },
    })
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    await flushPromises()
    expect(w.get('.shrine').attributes('data-guardian')).toBe('deepseek')
    expect(w.get('.verse').text()).toBe(zh.deepseek.fortunes.f6)
    expect(w.findAll('.guardian-card:disabled')).toHaveLength(4)
    await vi.waitFor(() => expect(w.find('.ceremony').exists()).toBe(false))
  })

  it('ignores late media events after switching guardians during admin practice', async () => {
    auth.isAdmin = true
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: 'gpt', fortune: 12, amount_usd: 0.41 },
    })
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    const clip = w.get('.ceremony video')
    await w.get('button[data-guardian="claude"]').trigger('click')
    await w.get('.ritual[aria-hidden="false"] .offer').trigger('click')
    await clip.trigger('ended')
    await vi.waitFor(() => expect(w.get('.ceremony video').attributes('src')).toContain('claude-rite.mp4'))
    expect(offer).not.toHaveBeenCalled()
  })

  it('cancels the old hold when switching guardians before the dissolve', async () => {
    auth.isAdmin = true
    getStatus.mockResolvedValue({
      ...initial(),
      offering: { guardian: 'gpt', fortune: 12, amount_usd: 0.41 },
    })
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    const clip = w.get('.ceremony video')
    await clip.trigger('playing')
    await clip.trigger('ended')
    await w.get('button[data-guardian="gemini"]').trigger('click')
    await w.get('.ritual[aria-hidden="false"] .offer').trigger('click')
    await w.get('.ceremony video').trigger('playing')
    await vi.advanceTimersByTimeAsync(2_500)
    expect(w.get('.ceremony').attributes('data-ceremony')).toBe('playing')
    expect(w.get('.ceremony video').attributes('src')).toContain('gemini-rite.mp4')
    expect(offer).not.toHaveBeenCalled()
  })

  it('releases a confirmed receipt when the tab is hidden during the pause', async () => {
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    await flushPromises()
    const clip = w.get('.ceremony video')
    await clip.trigger('playing')
    await clip.trigger('ended')
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden')
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(w.find('.ceremony, .portrait video').exists()).toBe(false)
    expect(w.get('.credited strong').text()).toBe('$0.41')
    expect(offer).toHaveBeenCalledTimes(1)
  })

  it('does not strand a receipt if the browser never starts the video', async () => {
    const w = render()
    await flushPromises()
    await w.get('.offer').trigger('click')
    await flushPromises()
    await vi.advanceTimersByTimeAsync(8_000)
    expect(w.get('.seal').text()).toBe('知止')
    expect(offer).toHaveBeenCalledTimes(1)
  })
})
