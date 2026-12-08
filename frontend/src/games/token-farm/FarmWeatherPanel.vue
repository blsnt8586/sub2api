<template>
  <section class="weather-panel" aria-label="农场天气预报">
    <div class="weather-current" :class="{ wet: current.weather.rain, winter: calendar.season.id === 'winter', night: calendar.phase === '夜间' }">
      <img class="current-art" :src="art(appearance.art)" alt="" width="72" height="72" />
      <div class="weather-reading">
        <small>{{ calendar.season.name }} · {{ calendar.phase }} · 农场时间 {{ calendar.clock }}</small>
        <h3>{{ appearance.name }}</h3>
        <p>{{ appearance.description }}</p>
      </div>
      <div class="weather-outlook">
        <div v-if="next" class="weather-next"><img :src="art(next.art)" alt="" width="36" height="36" /><span><small>{{ realDuration(current.end - now) }}后</small><strong>{{ next.name }}</strong></span></div>
        <small>约 {{ realDuration(calendar.seasonEndsAt - now) }}后入{{ calendar.nextSeason.name[0] }}</small>
      </div>
    </div>

    <div class="weather-section-title">
      <div><h3>未来 24 小时</h3><small>预报时刻为北京时间</small></div>
      <button v-if="periods.length > previewCount" :aria-expanded="expanded" :aria-controls="forecastId" @click="expanded = !expanded">
        {{ expanded ? '收起' : '查看全天' }} <Icon :name="expanded ? 'chevronUp' : 'chevronDown'" size="xs" />
      </button>
    </div>
    <ol :id="forecastId" class="weather-forecast" aria-label="天气时段">
      <li v-for="slot in visiblePeriods" :key="slot.start" :data-weather="slot.id" :class="{ precipitation: slot.waters }">
        <time :datetime="slot.iso">{{ slot.time }}</time>
        <span class="forecast-sky"><img :src="art(slot.art)" alt="" width="32" height="32" /><strong>{{ slot.name }}</strong></span>
        <span class="forecast-impact">{{ slot.impact }}</span>
      </li>
    </ol>
    <div class="forecast-footer">
      <span>本农场专属预报</span>
      <button class="weather-quality" :aria-pressed="richWeather" aria-label="动态天气特效" @click="$emit('toggleEffects')">
        动态特效 <i aria-hidden="true"></i><b>{{ richWeather ? '开' : '关' }}</b>
      </button>
    </div>

    <details class="weather-rules">
      <summary tabindex="0"><Icon name="leaf" size="sm" /> 天气对农活的影响 <Icon name="chevronDown" size="xs" /></summary>
      <p><strong>农场日历</strong>现实 {{ FARM_DAY_MINUTES }} 分钟过一个昼夜，7–10 个现实日走完春夏秋冬。各季长短随农场和年份变化。</p>
      <p><strong>雨雪补水</strong>雨水和冬季融雪会浇湿正在生长的作物，离线也会结算。雷电和阵风不会损伤作物。</p>
      <p><strong>田间照料</strong>浇水、除草、除虫各增加一份收成。施肥是可选的加速，成熟后等你回来收获。</p>
    </details>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { FARM_DAY_MINUTES, snowfall, watersCrops, weatherAppearance, weatherForecast, type FarmCalendar } from './weather'

const props = defineProps<{ now: number; calendar: FarmCalendar; farmId: string; origin: number; richWeather: boolean }>()
defineEmits<{ toggleEffects: [] }>()
const forecastId = useId()
const expanded = ref(false)
const previewCount = 4
const forecast = computed(() => weatherForecast(props.now, props.farmId, props.origin))
const current = computed(() => forecast.value[0]!)
const appearance = computed(() => weatherAppearance(current.value.weather, props.calendar.light.daylight))
const art = (id: string) => `/games/token-farm/weather/${id}.webp`
function realDuration(ms: number) {
  const minutes = Math.ceil(Math.max(0, ms) / 60_000)
  const hours = Math.floor(minutes / 60), rest = minutes % 60
  if (!hours) return `${minutes}分钟`
  return rest ? `${hours}小时${rest}分` : `${hours}小时`
}
function forecastTime(start: number) {
  const local = new Date(start + 8 * 3_600_000)
  const today = new Date(props.now + 8 * 3_600_000)
  const prefix = today.getUTCDate() === local.getUTCDate() ? '' : '次日 '
  return prefix + local.toISOString().slice(11, 16)
}
// The current conditions already occupy the hero. Start the timeline with the next change.
const periods = computed(() => forecast.value.slice(1).map(({ start, weather }) => ({
  start, id: weather.id, waters: watersCrops(weather), time: forecastTime(start), iso: new Date(start).toISOString(),
  name: weather.id === 'sunny' ? '晴朗' : weather.name,
  art: snowfall(weather) ? 'snow' : weather.id,
  impact: snowfall(weather) ? '融雪补水' : weather.rain ? '雨水浇灌' : weather.id === 'fog' ? '田间有雾' : weather.wind > .65 ? '风力较强' : '正常生长',
})))
const next = computed(() => periods.value[0])
const visiblePeriods = computed(() => expanded.value ? periods.value : periods.value.slice(0, previewCount))
</script>

<style scoped>
.weather-panel { container-type:inline-size; padding-top:14px; color:#344b3a; }
.weather-current {
  display:grid; grid-template-columns:auto minmax(0,1fr) auto; gap:16px; align-items:center;
  border-radius:14px; padding:20px; color:#355039; background:linear-gradient(115deg,#e5edc9,#f4efdb);
}
.weather-current.wet { background:linear-gradient(115deg,#d6e7e4,#eff3e9); }
.weather-current.winter { background:linear-gradient(120deg,#d7e7ee,#edf3f3); color:#2f4e60; }
.weather-current.night { background:linear-gradient(115deg,#2d4057,#425c65); color:#f2f6f1; }
.current-art { width:72px; height:72px; object-fit:contain; }
.weather-current small,.weather-section-title small,.forecast-footer { font-size:12px; line-height:1.5; }
.weather-reading h3 { margin:3px 0; font-size:28px; font-weight:700; line-height:1.25; }
.weather-reading p { font-size:13px; line-height:1.55; }
.weather-outlook { display:grid; gap:6px; border-inline-start:1px solid #83999a75; padding-inline-start:16px; }
.weather-next,.forecast-sky,.weather-section-title,.weather-section-title button,.weather-quality,.weather-rules summary { display:flex; align-items:center; gap:6px; }
.weather-next span { display:grid; } .weather-next strong { font-size:15px; }
.weather-section-title { justify-content:space-between; margin:16px 0 8px; }
.weather-section-title h3 { font-size:16px; font-weight:650; } .weather-section-title small { color:#5b705d; }
.weather-section-title button,.weather-quality { min-height:44px; padding:0 10px; font-size:12px; font-weight:600; color:#405e43; }
.weather-section-title button { border:1px solid #d0d9c5; border-radius:9px; }
.weather-panel :is(button,summary):focus-visible { outline:2px solid #88632e; outline-offset:2px; }
.weather-panel button:hover { background:#eaf0df; }
.weather-forecast { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); column-gap:20px; padding:0; margin:0; list-style:none; }
.weather-forecast li { display:grid; grid-template-columns:5.4em minmax(0,1fr) auto; gap:6px; align-items:center; min-height:44px; border-block-end:1px solid #dce2d3; }
.weather-forecast time { font-size:12px; font-variant-numeric:tabular-nums; color:#486157; }
.forecast-sky { gap:5px; font-size:13px; } .forecast-sky img { width:30px; height:30px; object-fit:contain; }
.forecast-impact { font-size:12px; color:#61705c; }
.precipitation .forecast-impact { color:#356471; }
.forecast-footer { display:flex; justify-content:space-between; align-items:center; margin-top:8px; color:#596c57; }
.weather-quality { border-radius:8px; } .weather-quality i { width:26px; height:16px; padding:2px; border-radius:12px; background:#737c72; }
.weather-quality i::after { content:''; display:block; width:12px; height:12px; border-radius:50%; background:white; }
.weather-quality[aria-pressed=true] i { background:#537646; } .weather-quality[aria-pressed=true] i::after { transform:translateX(10px); }
.weather-rules { border-top:1px solid #dcdfca; font-size:13px; }
.weather-rules summary { min-height:44px; cursor:pointer; font-weight:600; list-style:none; }
.weather-rules summary::-webkit-details-marker { display:none; } .weather-rules summary svg:last-child { margin-left:auto; }
.weather-rules[open] summary svg:last-child { transform:rotate(180deg); }
.weather-rules p { margin:0 0 8px; line-height:1.65; } .weather-rules p strong { margin-right:8px; }
@container (max-width:580px) {
  .weather-current { grid-template-columns:48px minmax(0,1fr); padding:14px; gap:8px 12px; }
  .current-art { width:48px; height:48px; } .weather-reading h3 { font-size:22px; }
  .weather-outlook { grid-column:1/-1; display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:6px; border:0; border-top:1px solid #83999a75; padding:8px 0 0; }
  .weather-next span { display:flex; align-items:center; gap:6px; } .weather-next img { width:26px; height:26px; }
  .weather-forecast { grid-template-columns:1fr; } .weather-forecast li { grid-template-columns:6em minmax(0,1fr) auto; }
}
</style>
