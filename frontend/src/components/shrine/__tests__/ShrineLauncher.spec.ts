import { DOMWrapper, mount } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ShrineLauncher from '../ShrineLauncher.vue'
import zh from '@/i18n/locales/zh/shrine'

const app = reactive({
  shrineOpen: false,
  cachedPublicSettings: { payment_enabled: true, payment_balance_disabled: false },
})
const tour = reactive({ active: false })
const announcements = reactive({ loading: false, currentPopup: null as null | object })
const compliance = reactive({ loading: false, shouldShow: false })
const route = reactive({
  path: '/dashboard',
  query: {} as Record<string, string>,
  hash: '',
  meta: { requiresAuth: true },
})
const replace = vi.fn()
const push = vi.fn()
const getStatus = vi.hoisted(() => vi.fn())
vi.mock('@/api/cyberShrine', () => ({ getShrineStatus: getStatus }))
vi.mock('@/stores', () => ({
  useAppStore: () => app,
  useAnnouncementStore: () => announcements,
  useAdminComplianceStore: () => compliance,
  useOnboardingStore: () => ({ getDriverInstance: () => (tour.active ? {} : null) }),
}))
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ replace, push }) }))

let wrapper: ReturnType<typeof mount>
const elements = () => new DOMWrapper(document.body)
function render(userId = 42) {
  wrapper = mount(ShrineLauncher, {
    props: { userId },
    global: {
      stubs: { ShrineRitual: true, Icon: true },
      plugins: [
        createI18n({
          legacy: false,
          locale: 'zh',
          messages: { zh: { shrine: zh, common: { close: '关闭' } } },
        }),
      ],
    },
  })
  const dialog = document.querySelector<HTMLDialogElement>('.shrine-dialog')!
  dialog.showModal = vi.fn(() => {
    dialog.open = true
  })
  dialog.close = vi.fn(() => {
    dialog.open = false
  })
  return dialog
}
async function settle() {
  await nextTick()
  await vi.advanceTimersByTimeAsync(500)
}
beforeEach(() => {
  getStatus.mockResolvedValue(null)
  vi.useFakeTimers()
  vi.setSystemTime(new Date('2026-12-17T10:00:00+08:00'))
  localStorage.clear()
  tour.active = false
  Object.assign(app.cachedPublicSettings, { payment_enabled: true, payment_balance_disabled: false })
  Object.assign(route, { path: '/dashboard', query: {}, meta: { requiresAuth: true } })
  Object.assign(compliance, { loading: false, shouldShow: false })
  Object.assign(announcements, { loading: false, currentPopup: null })
})
afterEach(() => {
  wrapper.unmount()
  vi.clearAllMocks()
  vi.useRealTimers()
  localStorage.clear()
})

describe('automatic shrine on platform entry', () => {
  it.each([
    [true, false, '/purchase'],
    [true, true, '/redeem'],
    [false, false, '/redeem'],
  ] as const)('closes and routes to a usable top-up page (payment %s, disabled %s)', async (enabled, disabled, target) => {
    app.cachedPublicSettings = { payment_enabled: enabled, payment_balance_disabled: disabled }
    const dialog = render()
    await settle()
    expect(dialog.open).toBe(true)
    await elements().get('shrine-ritual-stub').trigger('recharge')
    await nextTick()
    expect(dialog.open).toBe(false)
    expect(push).toHaveBeenCalledWith(target)
  })

  it('starts the first manual read with the lazy component and does not reuse it on reopen', async () => {
    localStorage.setItem('sub2api:shrine:auto-open:42', 'false')
    const dialog = render()
    expect(getStatus).not.toHaveBeenCalled()
    getStatus.mockRejectedValueOnce(new Error('offline'))
    app.shrineOpen = true
    await settle()
    expect(dialog.open).toBe(true)
    expect(getStatus).toHaveBeenCalledTimes(1)
    await elements().get('dialog').trigger('cancel')
    app.shrineOpen = true
    await settle()
    // Subsequent reads belong to the already mounted ritual (stubbed here).
    expect(getStatus).toHaveBeenCalledTimes(1)
  })

  it('counts a visible dialog without an offering, even when refreshed before closing', async () => {
    const first = render()
    await settle()
    expect(first.open).toBe(true)
    expect(elements().get('.auto-open').text()).toBe('每日首次进入时弹出')
    wrapper.unmount()
    const refreshed = render()
    await settle()
    expect(refreshed.open).toBe(false)
    app.shrineOpen = true
    await settle()
    expect(refreshed.open).toBe(true)
    await elements().get('dialog').trigger('cancel')
    wrapper.unmount()
    const signedInAgain = render()
    await settle()
    expect(signedInAgain.open).toBe(false)
  })

  it('resets at Beijing midnight on the next visit, not while the user is idle', async () => {
    vi.setSystemTime(new Date('2026-12-17T15:59:57Z'))
    const first = render()
    await settle()
    expect(first.open).toBe(true)
    await elements().get('dialog').trigger('cancel')
    await vi.advanceTimersByTimeAsync(3000)
    expect(first.open).toBe(false)
    route.path = '/profile'
    await settle()
    expect(first.open).toBe(true)
    wrapper.unmount()
    const refreshed = render()
    await settle()
    expect(refreshed.open).toBe(false)
    wrapper.unmount()
    vi.setSystemTime(new Date('2026-12-18T16:00:00Z'))
    const nextDay = render()
    await settle()
    expect(nextDay.open).toBe(true)
  })

  it('does not count an interrupted delay as a visit', async () => {
    const pending = render()
    await vi.advanceTimersByTimeAsync(200)
    expect(pending.open).toBe(false)
    expect(getStatus).not.toHaveBeenCalled()
    wrapper.unmount()
    const refreshed = render()
    await settle()
    expect(refreshed.open).toBe(true)
  })

  it('opens once on the landing page, without reopening on navigation or announcement refresh', async () => {
    route.path = '/home'
    route.meta.requiresAuth = false
    const dialog = render()
    await settle()
    expect(dialog.open).toBe(true)
    expect(elements().get<HTMLInputElement>('input[role="switch"]').element.checked).toBe(true)
    await elements().get('.shrine-heading button').trigger('click')
    route.path = '/dashboard'
    route.meta.requiresAuth = true
    announcements.loading = true
    await settle()
    announcements.loading = false
    await settle()
    expect(dialog.open).toBe(false)
    expect(dialog.showModal).toHaveBeenCalledTimes(1)
  })

  it('persists the opt-out per account while still allowing manual reopening and opt-in', async () => {
    render()
    await settle()
    await elements().get('input').setValue(false)
    wrapper.unmount()
    const second = render(99)
    await settle()
    expect(second.open).toBe(true)
    wrapper.unmount()
    vi.setSystemTime(new Date('2026-12-18T10:00:00+08:00'))
    const first = render()
    await settle()
    expect(first.open).toBe(false)
    app.shrineOpen = true
    await settle()
    expect(first.open).toBe(true)
    expect(elements().get<HTMLInputElement>('input').element.checked).toBe(false)
    await elements().get('input').setValue(true)
    wrapper.unmount()
    const reloaded = render()
    await settle()
    expect(reloaded.open).toBe(false)
    wrapper.unmount()
    vi.setSystemTime(new Date('2026-12-19T10:00:00+08:00'))
    const nextDay = render()
    await settle()
    expect(nextDay.open).toBe(true)
  })

  it('honors an explicit bookmark despite opt-out and consumes it before a refresh', async () => {
    localStorage.setItem('sub2api:shrine:auto-open:42', 'false')
    route.query = { shrine: '1', view: 'week' }
    const dialog = render()
    await settle()
    expect(dialog.open).toBe(true)
    expect(replace).toHaveBeenCalledWith({ path: '/dashboard', query: { view: 'week' }, hash: '' })
    await elements().get('dialog').trigger('cancel')
    expect(app.shrineOpen).toBe(false)
  })

  it('waits for an active guided tour even when arriving by bookmark', async () => {
    tour.active = true
    route.query = { shrine: '1' }
    const dialog = render()
    await settle()
    expect(dialog.open).toBe(false)
    tour.active = false
    await settle()
    expect(dialog.showModal).toHaveBeenCalledTimes(1)
  })

  it('defers until callback, compliance and queued announcements have finished', async () => {
    route.path = '/auth/callback'
    route.meta.requiresAuth = false
    const dialog = render()
    await settle()
    expect(dialog.open).toBe(false)
    route.path = '/dashboard'
    route.meta.requiresAuth = true
    compliance.shouldShow = true
    await settle()
    expect(dialog.open).toBe(false)
    compliance.shouldShow = false
    announcements.currentPopup = { id: 1 }
    await settle()
    expect(dialog.open).toBe(false)
    announcements.currentPopup = null
    await settle()
    expect(dialog.open).toBe(true)
  })
})
