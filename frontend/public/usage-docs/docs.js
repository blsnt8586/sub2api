const $ = (selector) => document.querySelector(selector)
const origin = window.location.origin
let apiBase = `${origin}/v1`
let siteRoot = origin

const videoModels = {
  sd20: { id: 'sd-2.0-满血', resolution: '720p', seconds: 5, ratio: true, tiers: '480p / 720p', note: '这两个“满血”模型的参数独立于 Fast-A。模型 ID 不可互换。' },
  sd25: { id: 'sd-2.5-满血', resolution: '720p', seconds: 5, ratio: true, tiers: '480p / 720p', note: '2.5 使用自己的模型 ID 与价格；不能按 2.0 的售价估算费用。' },
  fast: { id: 'seedance2.0-fast-A', resolution: '720p', seconds: 5, ratio: true, tiers: '示例使用 720p', note: 'Fast-A 参数为单独适配；其他 Seedance 型号的分辨率、时长及图生视频参数需单独确认。' },
  h3: { id: 'MiniMax-H3', resolution: '768P', seconds: '5', ratio: false, tiers: '768P / 2K（依渠道）', note: 'H3 的 seconds 推荐使用整数字符串；本站会将数字转为字符串，并移除 aspect_ratio。768P 已跑通；2K 的可用性和价格须按当前分组确认。' },
}

function quoted(value) { return `'${String(value).replaceAll("'", "'\\''")}'` }

function templates() {
  const selected = videoModels[$('#video-model').value] || videoModels.sd20
  const payload = { model: selected.id, prompt: '5秒横屏写实短片：一只柯基经理戴着领带，走到会议桌前，用普通话说“今天也要认真工作”。自然光，画面稳定，无字幕。', seconds: selected.seconds, resolution: selected.resolution }
  if (selected.ratio) payload.aspect_ratio = '16:9'
  return {
    setup: `export API_BASE=${quoted(apiBase)}\nexport API_KEY='替换为平台签发的 API Key'\n\ncurl -sS --fail-with-body "$API_BASE/models" \\\n  -H "Authorization: Bearer $API_KEY"`,
    'python-chat': `import os\nfrom openai import OpenAI\n\nclient = OpenAI(\n    base_url=${JSON.stringify(apiBase)},\n    api_key=os.environ["API_KEY"],\n)\nresponse = client.chat.completions.create(\n    model="替换为当前 Key 可用的对话模型 ID",\n    messages=[{"role": "user", "content": "你好，介绍一下你自己。"}],\n)\nprint(response.choices[0].message.content)`,
    chat: `curl -sS --fail-with-body "$API_BASE/chat/completions" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为当前 Key 可用的对话模型 ID",\n    "messages": [\n      {"role": "system", "content": "你是一位有帮助的助手。"},\n      {"role": "user", "content": "你好，介绍一下你自己。"}\n    ],\n    "stream": false\n  }'`,
    responses: `curl -sS --fail-with-body "$API_BASE/responses" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为支持 Responses 的模型 ID",\n    "input": "用三句话介绍一下你自己。",\n    "stream": false\n  }'`,
    messages: `curl -sS --fail-with-body "$API_BASE/messages" \\\n  -H "x-api-key: $API_KEY" \\\n  -H "anthropic-version: 2023-06-01" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为当前 Key 可用的 Claude 模型 ID",\n    "max_tokens": 1024,\n    "messages": [{"role": "user", "content": "你好，介绍一下你自己。"}]\n  }'`,
    gemini: `export SITE_ROOT=${quoted(siteRoot)}\nexport MODEL_ID='替换为当前 Key 可用的 Gemini 模型 ID'\n\ncurl -sS --fail-with-body "$SITE_ROOT/v1beta/models/$MODEL_ID:generateContent" \\\n  -H "x-goog-api-key: $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{"contents": [{"role": "user", "parts": [{"text": "你好，介绍一下你自己。"}]}]}'`,
    images: `curl -sS --fail-with-body "$API_BASE/images/generations" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d '{\n    "model": "替换为当前 Key 可用的图像模型 ID",\n    "prompt": "一只戴领带的柯基经理坐在会议室，自然光，写实摄影",\n    "n": 1,\n    "size": "1024x1024"\n  }' > image-response.json`,
    'image-edit': `curl -sS --fail-with-body "$API_BASE/images/edits" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -F 'model=替换为支持图像编辑的模型 ID' \\\n  -F 'prompt=保留主体，将背景改为明亮的办公室' \\\n  -F 'image=@reference.png' > image-edit-response.json`,
    'video-create': `curl -sS --fail-with-body --max-time 120 "$API_BASE/videos" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -H "Content-Type: application/json" \\\n  -d ${quoted(JSON.stringify(payload, null, 2))} \\\n  -o video-task.json\n\n# 从 video-task.json 读取 id，并在后续查询中复用。`,
    'video-status': `export TASK_ID='替换为创建响应中的 id'\n\ncurl -sS --fail-with-body "$API_BASE/videos/$TASK_ID" \\\n  -H "Authorization: Bearer $API_KEY"\n\n# 每隔 5～10 秒查询同一个 TASK_ID，直到完成或失败。`,
    'video-download': `# 确认任务完成后，再使用相同的 API_KEY 下载。\ncurl -sS --fail --max-time 600 "$API_BASE/videos/$TASK_ID/content" \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -o video.mp4.part && mv video.mp4.part video.mp4\n\n# 播放前核对文件确实为 MP4；需要检查音轨 / 尺寸时可用 ffprobe。`,
  }
}

function renderExamples() {
  const examples = templates()
  document.querySelectorAll('[data-template]').forEach((element) => { element.textContent = examples[element.dataset.template] || '' })
  $('[data-api-base]').textContent = apiBase
  const model = videoModels[$('#video-model').value] || videoModels.sd20
  $('#video-model-id').textContent = model.id
  $('#video-resolution').textContent = model.tiers
  $('#video-model-note').textContent = model.note
  $('#video-seconds-type').textContent = model.id === 'MiniMax-H3' ? 'string · 必填' : 'integer / string · 必填'
  $('#video-seconds-note').textContent = model.id === 'MiniMax-H3' ? '推荐传 "5" 或 "15" 这样的整数字符串。本站可转换数字，但直接调用上游时可能因类型错误返回 400。' : model.id === 'seedance2.0-fast-A' ? '明确填写整秒时长，例如 5 或 15；具体范围与模型档位由上游决定。' : '明确填写整秒时长。本站校验 1～20 秒；上游可接受范围可能更窄。5 秒和 15 秒已有生成实测。'
  $('#video-resolution-note').textContent = model.id === 'MiniMax-H3' ? '示例使用 768P，注意拼写。2K 是否可用、如何计费须先核对当前分组；不要将 768P 改写为 720p。' : model.id === 'seedance2.0-fast-A' ? '示例使用 720p。其他清晰度档位请先确认当前模型与分组支持。' : '仅支持 480p / 720p 档位，不能用像素尺寸替代。'
  $('#video-ratio-type').textContent = model.ratio ? 'string · 可选' : '当前模型不传'
  $('#video-ratio-note').textContent = model.ratio ? '横竖画面比例。示例使用 16:9；其他比例须由模型支持。' : '该 H3 接口不接受 aspect_ratio，本站适配会移除；本示例省略。其他形状需先确认该渠道提供的参数。'
}

let toastTimer
function notify(message) {
  $('#copy-status').textContent = message
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { $('#copy-status').textContent = '' }, 2600)
}

async function copy(text) {
  try {
    await navigator.clipboard.writeText(text)
    notify('已复制')
  } catch {
    const field = document.createElement('textarea')
    field.value = text
    field.setAttribute('aria-label', '待复制的示例')
    field.className = 'copy-fallback'
    document.body.append(field)
    field.select()
    const succeeded = document.execCommand('copy')
    field.remove()
    notify(succeeded ? '已复制' : '复制失败，请手动选择代码复制')
  }
}

document.querySelectorAll('[data-copy]').forEach((button) => { button.addEventListener('click', () => { void copy(document.getElementById(button.dataset.copy).textContent) }) })
$('[data-copy-base]').addEventListener('click', () => { void copy(apiBase) })
$('#video-model').addEventListener('change', renderExamples)

function applyTheme(theme) {
  document.documentElement.dataset.theme = theme
  $('#theme-toggle').setAttribute('aria-label', theme === 'dark' ? '切换浅色模式' : '切换深色模式')
}
let savedTheme
try { savedTheme = localStorage.getItem('api-docs-theme') || localStorage.getItem('theme') } catch { /* Storage can be disabled in private browsers. */ }
applyTheme(savedTheme === 'dark' || (!savedTheme && matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light')
$('#theme-toggle').addEventListener('click', () => {
  const theme = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark'
  applyTheme(theme)
  try { localStorage.setItem('api-docs-theme', theme) } catch { /* Theme remains active for this page. */ }
})

if ('IntersectionObserver' in window) {
  const observer = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue
      document.querySelectorAll('[data-section]').forEach((link) => {
        const active = link.dataset.section === entry.target.id
        link.classList.toggle('active', active)
        if (active) link.setAttribute('aria-current', 'location')
        else link.removeAttribute('aria-current')
      })
    }
  }, { rootMargin: '-15% 0px -65% 0px', threshold: 0 })
  document.querySelectorAll('.doc-section').forEach((section) => { observer.observe(section) })
}

renderExamples()
// Read public configuration only. This page never submits inference requests.
fetch('/api/v1/settings/public', { credentials: 'omit' }).then((response) => {
  if (!response.ok) throw new Error('Public settings unavailable')
  return response.json()
}).then((body) => {
  const settings = body.data || body
  if (typeof settings.site_name === 'string' && settings.site_name.trim()) {
    $('[data-site-name]').textContent = settings.site_name.trim()
    document.title = `使用文档 · ${settings.site_name.trim()}`
  }
  if (typeof settings.api_base_url === 'string' && settings.api_base_url.trim()) {
    try {
      const configured = new URL(settings.api_base_url)
      if (!['https:', 'http:'].includes(configured.protocol) || configured.username || configured.password || configured.search || configured.hash) return
      const basePath = configured.pathname.replace(/\/+$/, '')
      apiBase = `${configured.origin}${basePath.endsWith('/v1') ? basePath : `${basePath}/v1`}`
      siteRoot = apiBase.slice(0, -3)
      renderExamples()
    } catch { /* A malformed setting falls back to the current origin. */ }
  }
}).catch(() => { /* Documentation stays usable when public settings are unavailable. */ })
