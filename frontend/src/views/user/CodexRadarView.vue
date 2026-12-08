<template>
  <AppLayout>
    <section class="radar-page" :aria-busy="loading">
      <header class="radar-header">
        <div class="page-identity">
          <span class="page-icon"><Icon name="chartBar" size="lg" aria-hidden="true" /></span>
          <div>
            <h1>Codex 雷达</h1>
            <p>{{ official ? '四题加权总分榜' : '模型推理档位总分榜' }}</p>
          </div>
        </div>
        <div class="toolbar">
          <a class="btn btn-ghost" :href="sourceURL" target="_blank" rel="noopener noreferrer">原站 <Icon name="externalLink" size="sm" aria-hidden="true" /></a>
          <button class="btn btn-secondary toolbar-button" type="button" aria-label="刷新" title="刷新" :disabled="loading" @click="reload">
            <Icon name="refresh" size="sm" :class="{ 'motion-safe:animate-spin': loading }" aria-hidden="true" />
          </button>
        </div>
      </header>

      <p v-if="error" class="message" role="alert">数据读取失败，{{ data ? '已保留上次显示的数据。' : '请稍后重试。' }}</p>

      <div class="card radar-board">
        <div class="board-heading">
          <h2 id="radar-board-title">模型总分<span>满分 {{ data?.score_max ?? 150 }}</span></h2>
          <span v-if="hasStale" class="stale-status"><Icon name="clock" size="sm" aria-hidden="true" />缓存待更新</span>
        </div>
        <p v-if="!data" class="empty-message" role="status">{{ loading ? '正在读取榜单…' : '原站数据暂不可用，请稍后刷新。' }}</p>

        <table v-else class="matrix-table" role="table" aria-labelledby="radar-board-title">
          <thead role="rowgroup">
            <tr class="matrix-heading" role="row">
              <th scope="col" role="columnheader">模型 <span>· 均分降序</span></th>
              <th v-for="effort in efforts" :key="effort" scope="col" role="columnheader">{{ effort.toUpperCase() }}</th>
            </tr>
          </thead>
          <tbody role="rowgroup">
            <tr v-for="(row, index) in rows" :key="row.model" role="row">
              <th class="model-name" scope="row" role="rowheader">
                <span class="model-identity">
                  <span class="model-rank" :class="{ 'rank-first': index === 0 }">{{ String(index + 1).padStart(2, '0') }}</span>
                  <strong>{{ modelLabel(row.model) }}</strong>
                </span>
                <span class="model-average">各档均分 <b>{{ formatScore(row.mean) }}</b></span>
              </th>
              <td v-for="cell in row.cells" :key="cell.effort" role="cell">
                <span class="effort-label" aria-hidden="true">{{ cell.effort.toUpperCase() }}</span>
                <span v-if="cell.score != null" class="score-tile" :class="{ 'top-score': cell.score === peakScore }" :style="cell.heat">
                  {{ formatScore(cell.score) }}<span v-if="cell.score === peakScore" class="sr-only">（最高总分）</span>
                </span>
                <span v-else class="missing-score" :title="cell.point || !official ? '暂无评分' : '不支持此档位'">
                  <span aria-hidden="true">—</span>
                  <span class="sr-only">{{ cell.point || !official ? '暂无评分' : '不支持此档位' }}</span>
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { getCodexRadarSummary } from '@/api/codexradar'
import { parseRadarBench, type BenchPoint } from '@/utils/radarBench'

const sourceURL = 'https://codexradar.com/#iq'
const defaultEfforts = ['ultra', 'max', 'xhigh', 'high', 'medium', 'low']
const data = ref<ReturnType<typeof parseRadarBench>>(null)
const loading = ref(false)
const error = ref(false)
const now = ref(Date.now())
let refreshTimer: ReturnType<typeof setInterval> | undefined

const official = computed(() => data.value?.benchmark === 'codex-four-weighted-150-v2')
const efforts = computed(() => data.value?.efforts ?? defaultEfforts)
const hasStale = computed(() => data.value?.points.some(point => {
  const observedAt = Date.parse(point.observed_at ?? '')
  return point.stale || !Number.isFinite(observedAt) || now.value - observedAt >= 3600000
}))

const rows = computed(() => {
  const grouped = new Map<string, Map<string, BenchPoint>>()
  for (const point of data.value?.points ?? []) {
    let points = grouped.get(point.model)
    if (!points) grouped.set(point.model, points = new Map())
    points.set(point.effort, point)
  }
  return Array.from(grouped, ([model, points]) => {
    const cells = efforts.value.map(effort => {
      const point = points.get(effort)
      const score = point?.score ?? null
      return { effort, point, score, heat: score == null ? undefined : scoreHeat(score / (data.value?.score_max || 150)) }
    })
    const scores = cells.flatMap(cell => cell.score == null ? [] : [cell.score])
    const mean = scores.length ? scores.reduce((sum, score) => sum + score, 0) / scores.length : null
    return { model, cells, mean }
  }).sort((a, b) => (b.mean ?? -1) - (a.mean ?? -1) || a.model.localeCompare(b.model))
})

const peakScore = computed(() => Math.max(-1, ...rows.value.flatMap(row => row.cells.map(cell => cell.score ?? -1))))
const scoreFormat = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2, useGrouping: false })

function formatScore(value: number | null) {
  return value == null ? '—' : scoreFormat.format(value)
}

function scoreHeat(ratio: number) {
  const palette: [number, number, number, number][] = [
    [0, 30, 41, 55], [0.4, 32, 63, 87], [0.6, 24, 92, 113], [0.7, 10, 125, 126],
    [0.8, 44, 158, 103], [0.9, 160, 203, 70], [1, 253, 213, 80],
  ]
  const position = Math.max(0, Math.min(1, ratio))
  const right = palette.findIndex(([stop]) => stop >= position)
  const [start, ...from] = palette[Math.max(0, right - 1)]
  const [end, ...to] = palette[right]
  const mix = start === end ? 0 : (position - start) / (end - start)
  const rgb = from.map((value, index) => Math.round(value + (to[index] - value) * mix))
  const linear = rgb.map(value => value / 255 <= 0.04045 ? value / 255 / 12.92 : Math.pow((value / 255 + 0.055) / 1.055, 2.4))
  const luminance = linear[0] * 0.2126 + linear[1] * 0.7152 + linear[2] * 0.0722
  const foreground = luminance > 0.179 ? '#102027' : '#ffffff'
  const border = rgb.map(value => Math.round(value * 0.72))
  return {
    backgroundColor: `rgb(${rgb.join(' ')})`,
    borderColor: `rgb(${border.join(' ')})`,
    color: foreground,
  }
}

function modelLabel(model: string) {
  return model.replace(/^gpt-/, 'GPT-').replace(/-(astra|sol|terra|luna)$/, (_, suffix: string) => ` ${suffix[0].toUpperCase()}${suffix.slice(1)}`)
}

async function reload() {
  if (loading.value) return
  loading.value = true
  error.value = false
  now.value = Date.now()
  try {
    const summary = await getCodexRadarSummary()
    const next = parseRadarBench(summary.data)
    if (!next || (official.value && next.benchmark !== 'codex-four-weighted-150-v2')) {
      error.value = true
    } else {
      data.value = next
    }
  } catch {
    error.value = true
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void reload()
  refreshTimer = setInterval(reload, 60000)
})
onUnmounted(() => clearInterval(refreshTimer))
</script>

<style scoped>
.radar-page { @apply mx-auto max-w-[1400px] space-y-5 text-gray-900 dark:text-gray-100; }
.radar-header { @apply flex flex-wrap items-center justify-between gap-3; }
.page-identity { @apply flex min-w-0 items-center gap-3; }
.page-icon { @apply grid h-11 w-11 shrink-0 place-items-center rounded-xl border border-primary-100 bg-primary-50 text-primary-700 dark:border-primary-800/60 dark:bg-primary-950/60 dark:text-primary-300; }
.page-identity h1 { @apply text-xl font-bold sm:text-2xl; }
.page-identity p { @apply text-sm text-gray-500 dark:text-gray-400; }
.toolbar { @apply flex items-center gap-1; }
.toolbar a { @apply min-h-11 px-2.5 sm:px-3; }
.toolbar-button { @apply h-11 w-11 p-0; }
.radar-board { container-type: inline-size; }
.board-heading { @apply flex flex-wrap items-center justify-between gap-2 px-5 py-4 sm:px-6; }
.board-heading h2 { @apply flex items-baseline gap-3 text-base font-semibold text-gray-900 dark:text-gray-100; }
.board-heading h2 span { @apply text-xs font-normal text-gray-500 dark:text-gray-400; }
.stale-status { @apply inline-flex items-center gap-1.5 text-xs text-amber-800 dark:text-amber-300; }
.matrix-table { @apply w-full table-fixed text-left text-sm tabular-nums; }
.matrix-heading { @apply border-y border-gray-100 bg-gray-50/80 text-xs font-medium text-gray-500 dark:border-dark-700/60 dark:bg-dark-900/45 dark:text-gray-400; }
.matrix-heading th { @apply px-1 py-3 text-center font-medium; }
.matrix-heading th:first-child { @apply w-[25%] px-5 text-left sm:px-6; }
.matrix-heading th:first-child span { @apply font-normal; }
.matrix-table tbody tr + tr { @apply border-t border-gray-100 dark:border-dark-700/60; }
.matrix-table tbody tr { transition: background-color 160ms ease; }
.matrix-table tbody tr:hover { @apply bg-gray-50/70 dark:bg-dark-700/20; }
.model-name { @apply px-5 py-5 font-normal sm:px-6; }
.model-identity { @apply flex min-w-0 items-center gap-2.5; }
.model-name strong { @apply min-w-0 break-words text-sm font-semibold text-gray-900 dark:text-gray-100 sm:text-base; }
.model-rank { @apply grid h-7 w-7 shrink-0 place-items-center rounded-md bg-gray-100 font-mono text-[10px] font-semibold text-gray-500 dark:bg-dark-700 dark:text-gray-400; }
.model-rank.rank-first { @apply bg-primary-50 text-primary-700 ring-1 ring-inset ring-primary-200/70 dark:bg-primary-950/60 dark:text-primary-300 dark:ring-primary-800/70; }
.model-average { @apply mt-2 block text-xs text-gray-500 dark:text-gray-400; }
.model-name b { @apply font-medium text-gray-700 dark:text-gray-200; }
.matrix-table td { @apply px-1.5 py-2 text-center; }
.score-tile { @apply inline-flex min-h-[64px] w-full items-center justify-center rounded-md border px-1 py-2 font-mono text-lg font-bold tabular-nums shadow-sm sm:min-h-[72px] sm:text-xl; transition: transform 160ms ease, box-shadow 160ms ease; }
.score-tile:hover { transform: translateY(-1px); box-shadow: 0 5px 12px rgb(15 23 42 / 18%); }
.score-tile.top-score { @apply relative z-[1] outline outline-2 outline-offset-2 outline-primary-600 dark:outline-primary-300; }
.missing-score { @apply text-gray-400 dark:text-gray-500; }
.effort-label { @apply hidden; }
.message { @apply rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-900 dark:bg-amber-950/40 dark:text-amber-200; }
.empty-message { @apply border-t border-gray-100 py-12 text-center text-sm text-gray-500 dark:border-dark-700/60 dark:text-gray-400; }

@container (max-width: 660px) {
  .matrix-table, .matrix-table tbody { display: block; }
  .matrix-table thead { @apply sr-only; }
  .matrix-table tbody tr { @apply grid grid-cols-3 gap-y-2 border-t border-gray-100 px-4 py-3.5 dark:border-dark-700/60; column-gap: 4px; }
  .model-name { @apply col-span-full flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 p-0; }
  .model-name > span { @apply mt-0; }
  .matrix-table td { @apply flex flex-col items-center rounded-md px-0 py-0.5; }
  .score-tile { @apply min-h-[52px] rounded-md text-sm; }
  .effort-label { @apply block text-xs font-medium text-gray-500 dark:text-gray-400; }
  .model-identity { @apply gap-2; }
  .model-rank { @apply h-6 w-6; }
  .model-average { @apply mt-0; }
  .missing-score { @apply py-1; }
}

@container (min-width: 460px) and (max-width: 660px) {
  .matrix-table tbody tr { @apply grid-cols-6; }
}

@media (prefers-reduced-motion: reduce) {
  .matrix-table tbody tr { transition: none; }
  .score-tile:hover { transform: none; }
}
</style>
