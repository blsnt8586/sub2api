<template>
  <section class="farm-leaderboard" aria-label="农场排行榜">
    <div class="leaderboard-controls"><div class="leaderboard-tabs" role="group" aria-label="排行类别">
      <button v-for="tab in tabs" :key="tab.id" :aria-pressed="board === tab.id" @click="board = tab.id">{{ tab.name }}</button>
    </div><button v-if="!demo" class="leaderboard-refresh" :disabled="loading" @click="refresh">刷新</button></div>
    <div class="leaderboard-source" :class="{ demo }"><span>{{ demo ? '示例排行 · 模拟数据' : '真实排行 · 云端成绩' }}</span><button class="leaderboard-demo-toggle" :aria-pressed="demo" @click="demo = !demo">{{ demo ? '返回真实排行' : '查看示例排行' }}</button></div>
    <p v-if="demo" class="leaderboard-demo-notice" role="status">以下农场与成绩均为模拟，仅供预览，不会保存或参与真实排名。</p>
    <div class="leaderboard-summary">
      <strong>{{ board === 'weekly' ? '本周耕耘' : board === 'estate' ? '庄园成长' : '累计丰收' }}</strong>
      <span v-if="data">{{ data.total_players }} 位{{ demo ? '示例农场主' : '农场主' }} · {{ data.my_rank ? `${demo ? '示例名次' : '我的名次'} #${data.my_rank}` : '我尚未上榜' }}</span>
    </div>
    <p v-if="board === 'weekly' && data" class="leaderboard-period">{{ period }} · 每周一 00:00 重置（北京时间）</p>
    <p v-if="!demo && saveStatus !== 'saved'" class="leaderboard-sync" role="status">{{ saveStatus === 'conflict' ? '请先载入最新云端进度，排行榜仍显示云端成绩。' : '最新农活尚未同步，保存成功后刷新查看。' }}</p>
    <p v-if="loading" class="leaderboard-message" role="status">正在查看排行…</p>
    <div v-else-if="error" class="leaderboard-message" role="alert"><strong>{{ error }}</strong><p>{{ unavailable ? '请更新并重启后端后重试，也可以先查看示例排行。' : '请稍后重试，也可以先查看示例排行。' }}</p><button @click="refresh">重试</button></div>
    <p v-else-if="!data?.entries.length" class="leaderboard-message">{{ board === 'weekly' ? '本周还没有上榜的农场主，做些农活并保存进度吧。' : '还没有农场上榜，保存农场进度后再来看看。' }}</p>
    <ol v-else class="leaderboard-rows">
      <li v-for="entry in data.entries" :key="entry.rank" :class="{ me: entry.is_current_user }">
        <b class="leaderboard-rank">{{ entry.rank }}</b>
        <span class="leaderboard-player"><strong>{{ entry.display_name + (entry.is_current_user && !demo ? '（我）' : '') }}</strong><small>Lv.{{ entry.level }} · {{ entry.plots }} 块地<span v-if="board === 'estate'"> · 建筑升级 {{ entry.upgrades }} 次</span></small></span>
        <span class="leaderboard-value">{{ (board === 'weekly' ? entry.score : board === 'estate' ? entry.plots : entry.harvested).toLocaleString() }}<small>{{ board === 'weekly' ? '分' : board === 'estate' ? '块' : '次' }}</small></span>
      </li>
    </ol>
    <details v-if="board === 'weekly'" class="leaderboard-rules"><summary>计分规则</summary><p>播种或浇水 +1，收获 +3，帮助邻居 +2，除草或除虫 +1，加工完成 +4，交付订单 +6。每类每天最多计入 10 次，合计每天最多 170 分、每周最多 1,190 分。</p><p>帮手完成的农活同样计分；跨日加工按完成日计分。旧存档从新计分功能开始累计，不影响原有每周奖励。</p></details>
    <p v-if="demo" class="leaderboard-note">当前为示例排行。点击“返回真实排行”查看真实用户的云端成绩。</p>
    <p v-else class="leaderboard-note">{{ board === 'weekly' ? '周榜只统计本周已保存的排行分。' : board === 'estate' ? '依次按土地数、建筑升级次数、经验排序。' : '按累计收获次数排序，每块地每季收获算一次。' }}显示前 30 名及我的名次，同成绩按固定顺序排列。以云端已保存进度为准，仅供展示，不发放排行奖励。</p>
  </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { getFarmLeaderboard, type FarmLeaderboard, type FarmLeaderboardBoard } from '@/api/tokenPark'
import { demoFarmLeaderboard } from './leaderboardDemo'

withDefaults(defineProps<{ saveStatus?: 'saved' | 'saving' | 'pending' | 'conflict' }>(), { saveStatus: 'saved' })

const tabs: { id: FarmLeaderboardBoard; name: string }[] = [
  { id: 'weekly', name: '本周' }, { id: 'estate', name: '庄园' }, { id: 'harvest', name: '丰收' },
]
const board = ref<FarmLeaderboardBoard>('weekly')
const data = ref<FarmLeaderboard | null>(null)
const loading = ref(false)
const error = ref<string | null>(null)
const unavailable = ref(false)
const demo = ref(false)
const period = computed(() => {
  if (!data.value) return ''
  const start = (data.value.week * 7 - 3) * 86400000 - 8 * 3600000
  const format = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric' })
  return `${format.format(start)} — ${format.format(start + 6 * 86400000)}`
})
let request = 0
async function refresh() {
  const current = ++request
  loading.value = false; error.value = null; unavailable.value = false; data.value = null
  if (demo.value) {
    data.value = demoFarmLeaderboard(board.value)
    return
  }
  loading.value = true
  try {
    const result = await getFarmLeaderboard(board.value)
    if (current === request) data.value = result
  } catch (cause) {
    if (current === request) {
      const status = cause && typeof cause === 'object' && 'status' in cause ? cause.status : undefined
      unavailable.value = status === 404
      error.value = unavailable.value ? '排行榜服务尚未更新' : status === 0 ? '网络连接中断，无法读取排行榜' : '暂时无法读取排行榜'
    }
  } finally {
    if (current === request) loading.value = false
  }
}
watch([board, demo], refresh)
onMounted(refresh)
onBeforeUnmount(() => { request++ })
</script>
<style scoped>
.farm-leaderboard{padding:20px 4px 4px;min-height:260px}
.leaderboard-controls{display:flex;align-items:center;justify-content:space-between;gap:8px}
.leaderboard-refresh,.leaderboard-demo-toggle{min-height:44px;padding:6px 10px;border:0;border-radius:8px;background:transparent;color:#496646;font-size:12px;cursor:pointer}
.leaderboard-refresh:hover:not(:disabled),.leaderboard-demo-toggle:hover,.leaderboard-tabs button:hover{background:#e4ebd8}
.leaderboard-refresh:disabled{opacity:.5;cursor:wait}
.farm-leaderboard button:focus-visible,.leaderboard-rules summary:focus-visible{outline:2px solid #976622;outline-offset:3px}
.leaderboard-tabs{display:flex;gap:4px;width:fit-content;padding:3px;border:1px solid #dfe5d1;border-radius:8px;background:#f0f2e8}
.leaderboard-tabs button{min-width:64px;min-height:44px;padding:6px 12px;border:0;border-radius:6px;background:transparent;color:#526246;font-size:12px;cursor:pointer}
.leaderboard-tabs button[aria-pressed=true]{background:#fffdf6;color:#345d3e;box-shadow:0 1px 4px #37442a20;font-weight:700}
.leaderboard-source{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:8px;color:#66775b;font-size:11px}
.leaderboard-source.demo{color:#826025}.leaderboard-source.demo>span{font-weight:600}
.leaderboard-demo-notice{margin:0;padding:9px 10px;border:1px solid #e9d9ac;border-radius:8px;background:#faf3df;color:#755b2f;font-size:12px;line-height:1.6}
.leaderboard-summary{display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:10px;margin:22px 0 10px;font-size:12px;color:#58674f}.leaderboard-summary strong{font-size:16px;color:#354e39}
.leaderboard-period{margin:0 0 12px;color:#606e56;font-size:11px}.leaderboard-sync{padding:8px 10px;background:#f4ebd0;color:#755b2f;font-size:12px;border-radius:6px}
.leaderboard-message{padding:32px 8px;text-align:center;color:#73816e;font-size:13px}.leaderboard-message strong{font-weight:600}.leaderboard-message p{margin:8px 0;line-height:1.7;font-size:12px}.leaderboard-message button{min-height:44px;padding:6px 12px;border:0;background:none;color:#407859;text-decoration:underline;cursor:pointer}
.leaderboard-rows{list-style:none;padding:0;margin:0}.leaderboard-rows li{display:flex;align-items:center;gap:13px;min-height:60px;padding:8px;border-bottom:1px solid #e6eadf}.leaderboard-rows li.me{background:#e8f0db}
.leaderboard-rank{width:28px;flex:none;text-align:center;font-size:15px;color:#7d845f;font-variant-numeric:tabular-nums}
.leaderboard-player{min-width:0;flex:1;display:grid;gap:4px}.leaderboard-player strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:12px}.leaderboard-player small{font-size:11px;color:#617157}
.leaderboard-value{flex:none;font-size:17px;font-weight:700;font-variant-numeric:tabular-nums;color:#4f754e}.leaderboard-value small{margin-left:4px;font-size:10px;font-weight:400;color:#86917c}
.leaderboard-note{margin:18px 0 0;color:#626f58;line-height:1.7;font-size:11px}
.leaderboard-rules{margin-top:16px;color:#5c6d52;font-size:12px;line-height:1.7}.leaderboard-rules summary{cursor:pointer;padding:8px 0}.leaderboard-rules p{margin:6px 0}
@media(max-width:520px){.farm-leaderboard{padding-top:14px}.leaderboard-summary{margin-top:18px}.leaderboard-rows li{gap:8px}}
@media(max-height:500px){.farm-leaderboard{padding-top:6px}.leaderboard-summary{margin:10px 0 5px}.leaderboard-period{margin-bottom:6px}.leaderboard-rows li{min-height:52px}}
@media(min-width:720px) and (max-height:500px){
  .farm-leaderboard{display:grid;grid-template-columns:max-content minmax(0,1fr);column-gap:16px}
  .farm-leaderboard>*{grid-column:1/-1}
  .leaderboard-controls{grid-column:1;grid-row:1}
  .leaderboard-source{grid-column:2;grid-row:1;margin-top:0}
  .leaderboard-demo-notice{margin-top:8px;padding:6px 10px}
}
</style>
