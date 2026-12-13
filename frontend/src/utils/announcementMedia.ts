// Reserve a versioned, whole-content block. Existing Markdown (including media links)
// stays unchanged, and the server continues to store the same content field.
export type AnnouncementFormat = 'text' | 'image' | 'video'
export interface AnnouncementMedia {
  type: Exclude<AnnouncementFormat, 'text'>
  src: string
}

export function mediaSource(type: AnnouncementMedia['type'], input: string): string | null {
  const value = input.trim()
  if (!value || /[\s\\]/.test(value) || value.startsWith('//')) return null
  if (!value.startsWith('/') && !/^https?:\/\//i.test(value)) return null
  try {
    const url = new URL(value, window.location.origin)
    if (url.username || url.password || url.pathname.startsWith('//')) return null
    // The platform's default media-src falls back to 'self'. Store portable paths.
    if (url.origin === window.location.origin) return url.pathname + url.search + url.hash
    if (type === 'image' && url.protocol === 'https:') return url.href
  } catch {
    return null
  }
  return null
}

export function parseAnnouncementMedia(content: string): AnnouncementMedia | null {
  const match = /^:::announcement-media-v1 (video|image)\n([^\n\r]+)$/.exec(content)
  if (!match) return null
  const type = match[1] as AnnouncementMedia['type']
  const src = mediaSource(type, match[2])
  return src ? { type, src } : null
}

export function announcementContent(format: AnnouncementFormat, text: string, source: string) {
  if (format === 'text') return text
  const src = mediaSource(format, source)
  return src ? `:::announcement-media-v1 ${format}\n${src}` : ''
}
