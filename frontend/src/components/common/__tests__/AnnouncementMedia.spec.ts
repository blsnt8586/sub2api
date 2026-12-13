import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { useAnnouncementStore } from '@/stores/announcements'
import { announcementContent, mediaSource, parseAnnouncementMedia } from '@/utils/announcementMedia'
import AnnouncementPopup from '../AnnouncementPopup.vue'
import AnnouncementBell from '../AnnouncementBell.vue'

const { markRead, list } = vi.hoisted(() => ({ markRead: vi.fn(), list: vi.fn() }))
vi.mock('@/api', () => ({ announcementsAPI: { markRead, list } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({}) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/utils/format', () => ({ formatRelativeTime: () => 'now', formatRelativeWithDateTime: () => 'now' }))
const notice = {
  id: 1, title: 'Film', content: announcementContent('video', '', '/announcements/clip.mp4'),
  notify_mode: 'popup' as const, created_at: '2026-12-12', updated_at: '2026-12-12'
}
const global = { stubs: { Teleport: true, Transition: true } }
const confirm = '[data-testid="announcement-popup-dismiss"]'

beforeEach(() => {
  vi.resetAllMocks()
  setActivePinia(createPinia())
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue()
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => {})
  vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {})
  list.mockResolvedValue([{ ...notice }])
})
afterEach(() => {
  vi.restoreAllMocks()
  document.body.style.overflow = ''
})

enableAutoUnmount(afterEach)

describe('media announcements', () => {
  it('keeps Markdown intact and limits autoplay sources to the same origin', () => {
    const md = '![pic](/photo.jpg)\n[watch](/film.mp4)'
    expect(announcementContent('text', md, '')).toBe(md)
    expect(parseAnnouncementMedia(md)).toBeNull()
    expect(parseAnnouncementMedia(notice.content + '\nmore')).toBeNull()
    for (const url of ['//other.test/movie', '/a/..//other.test/x', 'javascript:void(0)', 'https://other.test/movie', 'data:,x', '/\\other.test']) {
      expect(mediaSource('video', url)).toBeNull()
    }
    expect(mediaSource('video', location.origin + '/movie.mp4')).toBe('/movie.mp4')
    expect(parseAnnouncementMedia(announcementContent('image', '', 'https://site.test/pic.jpg')))
      .toEqual({ type: 'image', src: 'https://site.test/pic.jpg' })
  })

  it('attempts autoplay with sound and keeps native playback controls available', async () => {
    const store = useAnnouncementStore()
    await store.fetchAnnouncements()
    const wrapper = mount(AnnouncementPopup, { global })
    const video = wrapper.get('video')
    expect(wrapper.find('.markdown-body').exists()).toBe(false)
    expect(wrapper.find('.announcement-cinema video').exists()).toBe(true)
    expect(wrapper.find('.stage button').exists()).toBe(false)
    expect(video.element.muted).toBe(false)
    expect(video.element.play).toHaveBeenCalledOnce()
    expect(video.element.controls).toBe(true)
    expect(video.element.hasAttribute('playsinline')).toBe(true)
    await video.trigger('ended')
    expect(wrapper.find(confirm).exists()).toBe(true)
    await wrapper.get('.later').trigger('click')
    expect(store.currentPopup).toBeNull()
    expect(store.unreadCount).toBe(1)
    expect(markRead).not.toHaveBeenCalled()
    expect(video.element.pause).toHaveBeenCalled()
    expect(video.element.hasAttribute('src')).toBe(false)
  })

  it('falls back to muted autoplay when sound autoplay is blocked', async () => {
    vi.spyOn(HTMLMediaElement.prototype, 'play')
      .mockRejectedValueOnce(new Error('sound autoplay blocked'))
      .mockResolvedValueOnce()
    const store = useAnnouncementStore()
    await store.fetchAnnouncements()
    const wrapper = mount(AnnouncementPopup, { global })
    await flushPromises()
    const video = wrapper.get('video')
    expect(video.element.muted).toBe(true)
    expect(video.element.play).toHaveBeenCalledTimes(2)
    expect(video.element.controls).toBe(true)
  })

  it('does not dismiss on read failure and submits one request on retry', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    markRead.mockRejectedValueOnce(new Error('offline')).mockResolvedValue(undefined)
    const store = useAnnouncementStore()
    await store.fetchAnnouncements()
    const wrapper = mount(AnnouncementPopup, { global })
    await wrapper.get(confirm).trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('announcements.readFailed')
    expect(store.unreadCount).toBe(1)
    await wrapper.get(confirm).trigger('click')
    await flushPromises()
    expect(store.currentPopup).toBeNull()
    expect(store.unreadCount).toBe(0)
    expect(markRead.mock.calls).toEqual([[1], [1]])
  })

  it('shows a manual play fallback and lets admins close a failed preview without marking read', async () => {
    vi.mocked(HTMLMediaElement.prototype.play)
      .mockRejectedValueOnce(new Error('sound autoplay blocked'))
      .mockRejectedValueOnce(new Error('muted autoplay blocked'))
    const wrapper = mount(AnnouncementPopup, { global, props: { preview: true, announcement: notice } })
    await flushPromises()
    await wrapper.get('.play').trigger('click')
    await wrapper.get('video').trigger('playing')
    expect(wrapper.find('.play').exists()).toBe(false)
    await wrapper.get('video').trigger('error')
    expect(wrapper.text()).toContain('announcements.mediaFailed')
    await wrapper.get('.failure button').trigger('click')
    expect(wrapper.find('video').exists()).toBe(true)
    await wrapper.get('.later').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(markRead).not.toHaveBeenCalled()
  })

  it('only acknowledges image details in the bell on explicit confirmation', async () => {
    const store = useAnnouncementStore()
    store.announcements = [{ ...notice, content: announcementContent('image', '', '/pic.webp') }]
    const wrapper = mount(AnnouncementBell)
    await wrapper.get('button').trigger('click')
    const open = async () => {
      document.body.querySelector<HTMLElement>('.group.relative')!.click()
      await flushPromises()
    }
    await open()
    expect(document.body.querySelector('.announcement-cinema')).toBeNull()
    expect(document.body.querySelector('img')?.getAttribute('src')).toBe('/pic.webp')
    expect(markRead).not.toHaveBeenCalled()
    document.body.querySelector<HTMLButtonElement>(confirm)!.click()
    await flushPromises()
    expect(markRead.mock.calls).toEqual([[1]])
    await vi.waitFor(() => expect(document.body.querySelector('img')).toBeNull())
    await open()
    expect(document.body.querySelector(confirm)).toBeNull()
    expect(document.body.querySelector('.later')?.textContent).toBe('common.close')
  })
})
