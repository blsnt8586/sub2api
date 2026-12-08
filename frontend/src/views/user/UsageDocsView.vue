<template>
  <AppLayout>
    <section
      ref="docsRoot"
      class="api-docs-page"
      aria-label="API 使用文档"
      v-html="docsMarkup"
    />
    <div
      v-if="loadError"
      class="mx-auto mt-8 max-w-3xl rounded-xl border border-amber-300 bg-amber-50 p-5 text-sm text-amber-900 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-100"
      role="alert"
    >
      使用文档暂时无法加载，请刷新页面重试。
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAppStore } from '@/stores/app'
import '@/styles/usage-docs-embedded.css'

type VideoModel = {
  id: string
  resolution: string
  seconds: number | string
  ratio: boolean
  tiers: string
  note: string
}

const videoModels: Record<string, VideoModel> = {
  sd20: {
    id: 'sd-2.0-满血',
    resolution: '720p',
    seconds: 5,
    ratio: true,
    tiers: '480p / 720p',
    note: '这两个“满血”模型的参数独立于 Fast-A。模型 ID 不可互换。',
  },
  sd25: {
    id: 'sd-2.5-满血',
    resolution: '720p',
    seconds: 5,
    ratio: true,
    tiers: '480p / 720p',
    note: '2.5 使用自己的模型 ID 与价格；不能按 2.0 的售价估算费用。',
  },
  fast: {
    id: 'seedance2.0-fast-A',
    resolution: '720p',
    seconds: 5,
    ratio: true,
    tiers: '示例使用 720p',
    note: 'Fast-A 参数为单独适配；其他 Seedance 型号的分辨率、时长及图生视频参数需单独确认。',
  },
  h3: {
    id: 'MiniMax-H3',
    resolution: '768P',
    seconds: '5',
    ratio: false,
    tiers: '768P / 2K（依渠道）',
    note: 'H3 的 seconds 推荐使用整数字符串；本站会将数字转为字符串，并移除 aspect_ratio。768P 已跑通；2K 的可用性和价格须按当前分组确认。',
  },
}

const appStore = useAppStore()
const router = useRouter()
const docsRoot = ref<HTMLElement | null>(null)
const docsMarkup = ref('')
const loadError = ref(false)
let observer: IntersectionObserver | null = null
let onDocsClick: ((event: MouseEvent) => void) | null = null

function getApiBase(): string {
  const fallback = `${window.location.origin}/v1`
  const configured = appStore.apiBaseUrl.trim()
  if (!configured) return fallback

  try {
    const url = new URL(configured)
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.search || url.hash) {
      return fallback
    }
    const path = url.pathname.replace(/\/+$/, '')
    return `${url.origin}${path.endsWith('/v1') ? path : `${path}/v1`}`
  } catch {
    return fallback
  }
}

function shellQuote(value: string): string {
  return `'${value.replace(/'/g, "'\\''")}'`
}

function renderExamples(root: HTMLElement, apiBase: string): void {
  const siteRoot = apiBase.replace(/\/v1\/?$/, '')
  const modelPicker = root.querySelector<HTMLSelectElement>('#video-model')
  const selected = videoModels[modelPicker?.value || 'sd20'] || videoModels.sd20
  const payload: Record<string, unknown> = {
    model: selected.id,
    prompt: '5秒横屏写实短片：一只柯基经理戴着领带，走到会议桌前，用普通话说“今天也要认真工作”。自然光，画面稳定，无字幕。',
    seconds: selected.seconds,
    resolution: selected.resolution,
  }
  if (selected.ratio) payload.aspect_ratio = '16:9'

  const examples: Record<string, string> = {
    setup: `export API_BASE=${shellQuote(apiBase)}\nexport API_KEY='替换为平台签发的 API Key'\n\ncurl -sS --fail-with-body "$API_BASE/models" \\\n  -H "Authorization: Bearer $API_KEY"`,
    'python-chat': `import os\nfrom openai import OpenAI\n\nclient = OpenAI(\n    base_url=${JSON.stringify(apiBase)},\n    api_key=os.environ["API_KEY"],\n)\nresponse = client.chat.completions.create(\n    model="替换为当前 Key 可用的对话模型 ID",\n    messages=[{"role": "user", "content": "你好，介绍一下你自己。"}],\n)\nprint(response.choices[0].message.content)`,
    chat: `curl -sS --fail-with-body "$API_BASE/chat/completions" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为当前 Key 可用的对话模型 ID",\n    "messages": [\n      {"role": "system", "content": "你是一位有帮助的助手。"},\n      {"role": "user", "content": "你好，介绍一下你自己。"}\n    ],\n    "stream": false\n  }'`,
    responses: `curl -sS --fail-with-body "$API_BASE/responses" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为支持 Responses 的模型 ID",\n    "input": "用三句话介绍一下你自己。",\n    "stream": false\n  }'`,
    messages: `curl -sS --fail-with-body "$API_BASE/messages" \\\n  -H "x-api-key: $API_KEY" \\\n  -H "anthropic-version: 2023-06-01" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为当前 Key 可用的 Claude 模型 ID",\n    "max_tokens": 1024,\n    "messages": [{"role": "user", "content": "你好，介绍一下你自己。"}]\n  }'`,
    gemini: `export SITE_ROOT=${shellQuote(siteRoot)}\nexport MODEL_ID='替换为当前 Key 可用的 Gemini 模型 ID'\n\ncurl -sS --fail-with-body "$SITE_ROOT/v1beta/models/$MODEL_ID:generateContent" \\\n  -H "x-goog-api-key: $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{"contents": [{"role": "user", "parts": [{"text": "你好，介绍一下你自己。"}]}]}'`,
    images: `curl -sS --fail-with-body "$API_BASE/images/generations" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为当前 Key 可用的图像模型 ID",\n    "prompt": "一只戴领带的柯基经理坐在会议室，自然光，写实摄影",\n    "n": 1,\n    "size": "1024x1024"\n  }' > image-response.json`,
    'image-edit': `curl -sS --fail-with-body "$API_BASE/images/edits" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -F 'model=替换为支持图像编辑的模型 ID' \\\n  -F 'prompt=保留主体，将背景改为明亮的办公室' \\\n  -F 'image=@reference.png' > image-edit-response.json`,
    'video-create': `curl -sS --fail-with-body --max-time 120 "$API_BASE/videos" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d ${shellQuote(JSON.stringify(payload, null, 2))} \\\n  -o video-task.json\n\n# 从 video-task.json 读取 id，并在后续查询中复用。`,
    'video-status': `export TASK_ID='替换为创建响应中的 id'\n\ncurl -sS --fail-with-body "$API_BASE/videos/$TASK_ID" \\\n  -H "Authorization: Bearer $API_KEY"\n\n# 每隔 5～10 秒查询同一个 TASK_ID，直到完成或失败。`,
    'video-download': `# 确认任务完成后，再使用相同的 API_KEY 下载。\ncurl -sS --fail --max-time 600 "$API_BASE/videos/$TASK_ID/content" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -o video.mp4.part && mv video.mp4.part video.mp4\n\n# 播放前核对文件确实为 MP4；需要检查音轨 / 尺寸时可用 ffprobe。`,
  }

  root.querySelectorAll<HTMLElement>('[data-template]').forEach((element) => {
    element.textContent = examples[element.dataset.template || ''] || ''
  })
  const apiBaseLabel = root.querySelector<HTMLElement>('[data-api-base]')
  if (apiBaseLabel) apiBaseLabel.textContent = apiBase

  const modelId = root.querySelector<HTMLElement>('#video-model-id')
  const resolution = root.querySelector<HTMLElement>('#video-resolution')
  const modelNote = root.querySelector<HTMLElement>('#video-model-note')
  if (modelId) modelId.textContent = selected.id
  if (resolution) resolution.textContent = selected.tiers
  if (modelNote) modelNote.textContent = selected.note

  const secondsType = root.querySelector<HTMLElement>('#video-seconds-type')
  const secondsNote = root.querySelector<HTMLElement>('#video-seconds-note')
  const resolutionNote = root.querySelector<HTMLElement>('#video-resolution-note')
  const ratioType = root.querySelector<HTMLElement>('#video-ratio-type')
  const ratioNote = root.querySelector<HTMLElement>('#video-ratio-note')
  if (secondsType) secondsType.textContent = selected.id === 'MiniMax-H3' ? 'string · 必填' : 'integer / string · 必填'
  if (secondsNote) {
    secondsNote.textContent = selected.id === 'MiniMax-H3'
      ? '推荐传 "5" 或 "15" 这样的整数字符串。本站可转换数字，但直接调用上游时可能因类型错误返回 400。'
      : selected.id === 'seedance2.0-fast-A'
        ? '明确填写整秒时长，例如 5 或 15；具体范围与模型档位由上游决定。'
        : '明确填写整秒时长。本站校验 1～20 秒；上游可接受范围可能更窄。5 秒和 15 秒已有生成实测。'
  }
  if (resolutionNote) {
    resolutionNote.textContent = selected.id === 'MiniMax-H3'
      ? '示例使用 768P，注意拼写。2K 是否可用、如何计费须先核对当前分组；不要将 768P 改写为 720p。'
      : selected.id === 'seedance2.0-fast-A'
        ? '示例使用 720p。其他清晰度档位请先确认当前模型与分组支持。'
        : '仅支持 480p / 720p 档位，不能用像素尺寸替代。'
  }
  if (ratioType) ratioType.textContent = selected.ratio ? 'string · 可选' : '当前模型不传'
  if (ratioNote) {
    ratioNote.textContent = selected.ratio
      ? '横竖画面比例。示例使用 16:9；其他比例须由模型支持。'
      : '该 H3 接口不接受 aspect_ratio，本站适配会移除；本示例省略。其他形状需先确认该渠道提供的参数。'
  }
}

function setCopyStatus(root: HTMLElement, message: string): void {
  const status = root.querySelector<HTMLElement>('#copy-status')
  if (!status) return
  status.textContent = message
  window.setTimeout(() => {
    if (status.isConnected) status.textContent = ''
  }, 2600)
}

async function copyText(root: HTMLElement, value: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(value)
    setCopyStatus(root, '已复制')
  } catch {
    const field = document.createElement('textarea')
    field.value = value
    field.setAttribute('aria-label', '待复制的示例')
    field.className = 'copy-fallback'
    document.body.append(field)
    field.select()
    const succeeded = document.execCommand('copy')
    field.remove()
    setCopyStatus(root, succeeded ? '已复制' : '复制失败，请手动选择代码复制')
  }
}

function bindDocumentation(root: HTMLElement): void {
  const apiBase = getApiBase()
  renderExamples(root, apiBase)

  root.querySelectorAll<HTMLButtonElement>('[data-copy]').forEach((button) => {
    button.addEventListener('click', () => {
      const target = button.dataset.copy
      const code = target ? root.querySelector<HTMLElement>(`#${CSS.escape(target)}`) : null
      if (code) void copyText(root, code.textContent || '')
    })
  })
  root.querySelector<HTMLButtonElement>('[data-copy-base]')?.addEventListener('click', () => {
    void copyText(root, apiBase)
  })
  root.querySelector<HTMLSelectElement>('#video-model')?.addEventListener('change', () => {
    renderExamples(root, apiBase)
  })

  onDocsClick = (event: MouseEvent) => {
    const target = event.target
    if (!(target instanceof Element)) return
    const anchor = target.closest<HTMLAnchorElement>('a[href^="/"]')
    if (!anchor || anchor.target === '_blank') return
    const destination = new URL(anchor.href, window.location.origin)
    if (destination.origin !== window.location.origin) return
    event.preventDefault()
    void router.push(`${destination.pathname}${destination.search}${destination.hash}`)
  }
  root.addEventListener('click', onDocsClick)

  if ('IntersectionObserver' in window) {
    observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue
        root.querySelectorAll<HTMLElement>('[data-section]').forEach((link) => {
          const active = link.dataset.section === entry.target.id
          link.classList.toggle('active', active)
          if (active) link.setAttribute('aria-current', 'location')
          else link.removeAttribute('aria-current')
        })
      }
    }, { rootMargin: '-15% 0px -65% 0px', threshold: 0 })
    root.querySelectorAll<HTMLElement>('.doc-section').forEach((section) => observer?.observe(section))
  }
}

onMounted(async () => {
  try {
    if (!appStore.publicSettingsLoaded) {
      try {
        await appStore.fetchPublicSettings()
      } catch {
        // The docs use the current origin and remain usable if public settings are unavailable.
      }
    }

    const response = await fetch(`${import.meta.env.BASE_URL}usage-docs/index.html`, { credentials: 'same-origin' })
    if (!response.ok) throw new Error(`Usage docs returned HTTP ${response.status}`)
    const source = await response.text()
    const parsed = new DOMParser().parseFromString(source, 'text/html')
    const skipLink = parsed.body.querySelector('.skip-link')
    const layout = parsed.body.querySelector('.layout')
    const copyStatus = parsed.body.querySelector('#copy-status')
    if (!layout) throw new Error('Usage docs layout is missing')

    docsMarkup.value = [skipLink?.outerHTML, layout.outerHTML, copyStatus?.outerHTML].filter(Boolean).join('\n')
    await nextTick()
    if (docsRoot.value) bindDocumentation(docsRoot.value)
  } catch {
    loadError.value = true
  }
})

onBeforeUnmount(() => {
  observer?.disconnect()
  observer = null
  if (docsRoot.value && onDocsClick) docsRoot.value.removeEventListener('click', onDocsClick)
  onDocsClick = null
})
</script>
