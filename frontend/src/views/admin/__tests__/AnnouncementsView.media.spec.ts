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
    expect(wrapper.get('[aria-label="admin.announcements.form.uploadMedia"]').text()).not.toContain('form.mediaReady')
    const videoFile = new File(['video'], 'clip.mp4', { type: 'video/mp4' })
    const dropzone = wrapper.get('[role="button"][aria-label="admin.announcements.form.uploadMedia"]')
    await dropzone.trigger('dragenter')
    expect(dropzone.classes().join(' ')).toContain('border-primary-500')
    await dropzone.trigger('drop', { dataTransfer: { files: [videoFile] } })
    await flushPromises()
    expect(uploadMedia).toHaveBeenCalledWith(videoFile, expect.any(Function))
    await click('form.text')
    expect(wrapper.get('textarea').element.value).toBe('Draft text')
    await click('form.video')
    await click('preview')
    const content = wrapper.get('#preview').text()
    expect(parseAnnouncementMedia(content)).toEqual({ type: 'video', src: '/api/v1/announcement-media/uploaded-clip.mp4' })
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(create).toHaveBeenCalledWith(expect.objectContaining({ title: 'Test', content }))
    await wrapper.get('[title="common.edit"]').trigger('click')
    expect(wrapper.get('[aria-pressed="true"]').text()).toBe('admin.announcements.form.video')
    await click('form.image')
    uploadMedia.mockResolvedValueOnce({ url: '/cover.webp', filename: 'cover.webp', size: 1, content_type: 'image/webp' })
    const imageInput = wrapper.get('input[type=file]')
    Object.defineProperty(imageInput.element, 'files', { value: [new File(['image'], 'cover.webp', { type: 'image/webp' })], configurable: true })
    await imageInput.trigger('change')
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith(8, { content: ':::announcement-media-v1 image\n/cover.webp' })
    wrapper.unmount()
  })
})
