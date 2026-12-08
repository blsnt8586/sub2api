import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { describe, expect, it } from 'vitest'

const dir = dirname(fileURLToPath(import.meta.url))
const headerSource = readFileSync(resolve(dir, '../AppHeader.vue'), 'utf8')
const homeViewSource = readFileSync(resolve(dir, '../../../views/HomeView.vue'), 'utf8')
const keyUsageViewSource = readFileSync(resolve(dir, '../../../views/KeyUsageView.vue'), 'utf8')

describe('usage documentation routing and doc_url sanitization', () => {
  it('opens usage documentation inside the authenticated application layout', () => {
    const docsLink = headerSource.match(/<!-- Docs Link -->([\s\S]*?)<\/router-link>/)?.[1] || ''
    const routeSource = readFileSync(resolve(dir, '../../../router/index.ts'), 'utf8')
    const viewSource = readFileSync(resolve(dir, '../../../views/user/UsageDocsView.vue'), 'utf8')
    expect(docsLink).toContain('to="/usage-docs"')
    expect(docsLink).not.toContain('target=')
    expect(routeSource).toContain("path: '/usage-docs'")
    expect(routeSource).toContain("component: () => import('@/views/user/UsageDocsView.vue')")
    expect(viewSource).toContain('<AppLayout>')
    expect(viewSource).not.toContain('<iframe')
  })

  it('HomeView imports sanitizeUrl', () => {
    expect(homeViewSource).toContain("import { sanitizeUrl } from '@/utils/url'")
  })

  it('HomeView applies sanitizeUrl to docUrl', () => {
    expect(homeViewSource).toContain('sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl')
  })

  it('KeyUsageView imports sanitizeUrl', () => {
    expect(keyUsageViewSource).toContain("import { sanitizeUrl } from '@/utils/url'")
  })

  it('KeyUsageView applies sanitizeUrl to docUrl', () => {
    expect(keyUsageViewSource).toContain('sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl')
  })
})
