import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AnnouncementsView from '../AnnouncementsView.vue'
import { parseAnnouncementMedia } from '@/utils/announcementMedia'

const { list, create, update, uploadMedia, showError } = vi.hoisted(() => ({
  list: vi.fn(), create: vi.fn(), update: vi.fn(), uploadMedia: vi.fn(), showError: vi.fn()
}))
vi.mock('@/api/admin', () => ({ adminAPI: {
  announcements: { list, create, update, uploadMedia }, groups: { getAll: async () => [] }
} }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess: vi.fn() }) }))
vi.mock('vue-i18n', async () => ({ ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'), useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/utils/format', () => ({ parseDateTimeLocalInput: () => null }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('@/components/common/AnnouncementPopup.vue', () => ({ default: { props: ['announcement'], template: '<div id="preview">{{ announcement?.content }}</div>' } }))

describe('announcement editor', () => {
  it('previews a video, creates it, reopens it and changes its format without losing text drafts', async () => {
    const items: object[] = []
    list.mockImplementation(async () => ({ items, total: items.length, page: 1, page_size: 20, pages: 1 }))
    create.mockImplementation(async payload => items.push({ ...payload, id: 8 }))
    uploadMedia.mockResolvedValue({ url: '/api/v1/announcement-media/uploaded-clip.mp4', filename: 'clip.mp4', size: 1, content_type: 'video/mp4' })
    const wrapper = mount(AnnouncementsView, { global: { stubs: {
      TablePageLayout: { template: '<div><slot name="filters"/><slot name="table"/></div>' },
      DataTable: { props: ['data'], template: '<div><slot v-if="data.length" name="cell-actions" :row="data[0]"/></div>' },
      BaseDialog: { props: ['show'], template: '<div v-if="show"><slot/><slot name="footer"/></div>' },
      ConfirmDialog: true, AnnouncementReadStatusDialog: true, AnnouncementTargetingEditor: true,
      Icon: true, Select: true, Pagination: true
    } } })
    await flushPromises()
    const click = (key: string) => wrapper.findAll('button').find(b => b.text() === `admin.announcements.${key}`)!.trigger('click')
    await click('createAnnouncement')
    await wrapper.get('form input').setValue('Test')
    await wrapper.get('textarea').setValue('Draft text')
    await click('form.video')
    const uploadButton = 'button[aria-label="admin.announcements.form.uploadMedia"]'
    expect(wrapper.find(uploadButton).exists()).toBe(true)
    const videoFile = new File(['video'], 'clip.mp4', { type: 'video/mp4' })
    const dropzone = wrapper.get(uploadButton).element.parentElement!
    const drag = async (type: string, file?: File) => {
      const event = new Event(type, { bubbles: true, cancelable: true })
      if (file) Object.defineProperty(event, 'dataTransfer', { value: { files: [file] } })
      dropzone.dispatchEvent(event)
      await flushPromises()
    }
    await drag('dragenter')
    expect(dropzone.textContent).toContain('form.dropNow')
    await drag('drop', videoFile)
    expect(uploadMedia).toHaveBeenCalledWith(videoFile, expect.any(Function))
    expect(wrapper.find(uploadButton).exists()).toBe(false)
    const video = wrapper.get('form video')
    expect(video.attributes('src')).toBe('/api/v1/announcement-media/uploaded-clip.mp4')
    expect(video.attributes('controls')).toBeDefined()
    const picker = vi.spyOn(wrapper.get('input[type=file]').element as HTMLInputElement, 'click')
    await video.trigger('click')
    expect(picker).not.toHaveBeenCalled()
    await click('form.replaceMedia')
    expect(picker).toHaveBeenCalledTimes(1)
    await video.trigger('error')
    expect(wrapper.get('form [role="alert"]').text()).toContain('announcements.mediaFailed')
    await wrapper.get('form [role="alert"] button').trigger('click')
    expect(wrapper.find('form video').exists()).toBe(true)
    uploadMedia.mockRejectedValueOnce({ status: 500, message: '无法保存媒体文件' })
    const replacement = new File(['new'], 'replacement.mp4', { type: 'video/mp4' })
    await drag('drop', replacement)
    expect(wrapper.get('form video').attributes('src')).toBe('/api/v1/announcement-media/uploaded-clip.mp4')
    expect(showError).toHaveBeenCalledWith('无法保存媒体文件')
    expect(dropzone.textContent).toContain('clip.mp4')
    expect(dropzone.textContent).not.toContain('replacement.mp4')
    await click('form.text')
    expect(wrapper.get('textarea').element.value).toBe('Draft text')
    await click('form.video')
    const playing = wrapper.get('form video').element as HTMLVideoElement
    Object.defineProperty(playing, 'paused', { value: false })
    const pause = vi.spyOn(playing, 'pause').mockImplementation(() => {})
    await click('preview')
    expect(pause).toHaveBeenCalledOnce()
    const content = wrapper.get('#preview').text()
    expect(parseAnnouncementMedia(content)).toEqual({ type: 'video', src: '/api/v1/announcement-media/uploaded-clip.mp4' })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ title: 'Test', content }))
    await wrapper.get('[title="common.edit"]').trigger('click')
    expect(wrapper.get('[aria-pressed="true"]').text()).toBe('admin.announcements.form.video')
    expect(wrapper.get('form video').attributes('src')).toBe('/api/v1/announcement-media/uploaded-clip.mp4')
    await click('form.image')
    expect(wrapper.find('form video').exists()).toBe(false)
    uploadMedia.mockResolvedValueOnce({ url: '/cover.webp', filename: 'cover.webp', size: 1, content_type: 'image/webp' })
    const imageInput = wrapper.get('input[type=file]')
    Object.defineProperty(imageInput.element, 'files', { value: [new File(['image'], 'cover.webp', { type: 'image/webp' })], configurable: true })
    await imageInput.trigger('change')
    await flushPromises()
    expect(wrapper.get('form img').attributes('src')).toBe('/cover.webp')
    await click('form.video')
    expect(wrapper.get('form').text()).not.toContain('cover.webp')
    await click('form.image')
    expect(wrapper.get('form').text()).toContain('cover.webp')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(8, { content: ':::announcement-media-v1 image\n/cover.webp' })
    wrapper.unmount()
  })
})
