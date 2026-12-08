<template>
  <div ref="container" class="farm-three" @pointermove="trackPointer" @pointerleave="clearPointer" @pointercancel="clearPointer" @wheel="onWheel" :style="cursorStyle" :class="{ 'tool-active': cursorTool, 'scene-unavailable': failed, overview: state.focus === null, 'building-hovered': hoveredBuilding !== null || hoveredVillager !== null || hoveredHead }">
    <canvas :key="canvasVersion" ref="canvas" aria-label="可旋转的三维农场，点击田地使用工具" @webglcontextlost.prevent="onLost" />
    <div v-if="!ready && !failed" class="three-message" role="status">正在搭建你的小农场…</div>
    <div v-if="failed" class="three-message" role="status"><strong>三维场景暂时无法显示</strong><span>可以使用下方的菜地按钮继续种植。</span><button @click="start">重试场景</button></div>
    <div v-if="ready && !preview" class="three-plot-labels" role="group" aria-label="三维菜地">
      <button v-for="(plot, i) in state.plots" v-show="anchors[i]?.visible && (!plot.locked || plot.expandable)" :key="i" :data-plot="i" :style="{ left: `${anchors[i]?.x ?? 0}%`, top: `${anchors[i]?.y ?? 0}%`, width: `${anchors[i]?.hitSize ?? 40}px`, height: `${anchors[i]?.hitSize ?? 40}px` }" :class="{ ripe: plot.phase === 'ready', attention: plot.care, 'needs-action': needsAction(plot), hovered: hovered === i, working: effect?.index === i, locked: plot.locked, frontier: plot.expandable, selected: plot.selected, compact: (anchors[i]?.hitSize ?? 40) < 24 }" :aria-label="`第${plot.number ?? i + 1}块地，${plotDescription(plot)}${statusTool(plot) ? `，点击${TOOL_NAMES[statusTool(plot)!]}` : ''}`" :disabled="disabled" @click="$emit('pick', i)">
        <template v-if="plot.expandable"><span class="frontier-plus" aria-hidden="true">＋</span><span class="frontier-copy">待开垦<small>{{ expansion ? `${expansion.cost} 金币 · Lv.${expansion.level}` : plot.label }}</small></span></template>
        <template v-else>
          <span v-if="statusTool(plot)" class="plot-status" aria-hidden="true"><FarmToolIcon :tool="statusTool(plot)!" /></span>
          <span class="plot-tooltip" aria-hidden="true">第 {{ plot.number ?? i + 1 }} 块 · {{ plotDescription(plot) }}<small v-if="statusTool(plot)">点击{{ TOOL_NAMES[statusTool(plot)!] }}</small></span>
        </template>
      </button>
    </div>
    <template v-if="ready && !preview && !state.visiting">
      <button v-for="(h,n) in field.heads" :key="h.id" class="head-keyboard" :aria-pressed="inspected === h.id" :disabled="disabled" @click="toggleHead(h.id)">查看喷灌器 {{ n+1 }} 的范围</button>
      <div v-if="inspected && inspection" class="sprinkler-readout" aria-live="polite"><Icon name="droplet" size="sm" /><span>喷灌半径 {{ SPRINKLER_RADIUS }} 格 · 覆盖 <b>{{ inspection.count }}</b> 块菜地</span><button aria-label="关闭喷灌范围" @click="setHead(null)"><Icon name="x" size="sm" /></button></div>
    </template>
    <div v-if="ready && !state.visiting && !state.editing" class="three-building-actions" role="group" aria-label="场景建筑升级">
      <button v-for="anchor in buildingAnchors" v-show="anchor.visible && !(preview && selectedBuilding === anchor.id)" :key="anchor.key" :data-building="anchor.id" :data-building-key="anchor.key" :style="{ left: `${anchor.x}%`, top: `${anchor.y}%` }" :class="{ hovered: hoveredBuilding === anchor.key, complete: buildingLevel(anchor.id) >= 3 }" :aria-label="`${buildingLevel(anchor.id) >= 3 ? '查看' : '升级'}${buildingName(anchor.id)}`" :disabled="disabled" @click="$emit('building', anchor.id, anchor.key)">
        <span class="building-plus" aria-hidden="true">{{ buildingLevel(anchor.id) >= 3 ? '✓' : '＋' }}</span><span class="building-tooltip" aria-hidden="true">{{ buildingName(anchor.id) }} · Lv.{{ buildingLevel(anchor.id) }}<small>{{ buildingLevel(anchor.id) >= 3 ? '已满级 · 查看外观' : '点击升级' }}</small></span>
      </button>
    </div>
    <FarmActionEffect v-if="ready && !preview && effect && anchors[effect.index]?.visible" :key="effect.key" :kind="effect.kind" :text="effect.text" :style="{ left: `${anchors[effect.index]?.x}%`, top: `${anchors[effect.index]?.y}%` }" />
    <slot name="hud" :ready="ready" :navigation="navigation" :set-navigation="setNavigation" :zoom="zoom" :reset="resetView">
      <FarmCameraControls v-if="ready" :navigation="navigation" @navigation="setNavigation" @zoom="zoom" @reset="resetView" />
    </slot>
    <button v-if="helperAnchor?.visible && !preview" class="three-helper-button" :data-phase="helperAnchor.phase" :data-slot="helperAnchor.slot" :data-asset="helperAnchor.assetStatus" :style="{ left: `${helperAnchor.x}%`, top: `${helperAnchor.y}%` }" :disabled="disabled" @click="$emit('helper')"><Icon name="users" size="xs" /><span>{{ state.helper ? `阿树 · ${state.helper.cursor}/${state.helper.steps.length}` : '阿树 · 雇佣' }}</span></button>
    <div v-if="ready && !preview && !state.visiting" class="three-villagers" role="group" aria-label="农场人物">
      <button v-for="anchor in activityAnchors" v-show="anchor.visible" :key="anchor.id" class="three-villager" :class="[`villager-${anchor.id}`, { compact: anchor.compact }]" :data-asset="anchor.assetStatus" :data-action="anchor.id === 'market' ? 'market' : 'rewards'" :style="{ left: `${anchor.x}%`, top: `${anchor.y}%` }" :disabled="disabled" :aria-label="anchor.id === 'market' ? '阿禾的集市，收购收成和今日特价' : '小满的心愿，每日任务与本周活动'" @click="visitVillager(anchor.id)">
        <span class="villager-sign"><strong>{{ anchor.id === 'market' ? (anchor.compact ? '集市' : '阿禾 · 集市') : (anchor.compact ? '心愿' : '小满 · 心愿') }}</strong><small>{{ anchor.id === 'market' ? '收购 · 今日特价' : '每日任务 · 本周活动' }}</small><i v-if="anchor.id === 'rewards' && state.readyReward" class="villager-ready">可领奖</i></span>
      </button>
    </div>
    <span v-if="ready && !preview" class="three-hint">{{ navigation === 'move' ? '拖动平移' : '拖动旋转' }} · 滚轮缩放 · 点击菜地</span>
    <details v-if="failed && !preview" class="three-accessible" open><summary>菜地操作</summary><div><button v-for="(plot, i) in state.plots" v-show="(!plot.locked || plot.expandable)" :key="i" :disabled="disabled" @click="$emit('pick', i)">{{ plot.number ?? i + 1 }} · {{ plot.label }}</button></div></details>
  </div>
</template>
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { fieldBeds, fieldHeads, reaches, SPRINKLER_RADIUS } from './irrigation'
import { initialLandSlots } from './land'
import FarmToolIcon from './FarmToolIcon.vue'
import FarmActionEffect from './FarmActionEffect.vue'
import FarmCameraControls from './FarmCameraControls.vue'
import Icon from '@/components/icons/Icon.vue'
import { plotTool, TOOL_NAMES } from './interaction'
import { BUILDINGS, cropFor, type BuildingId, type BuildingLevels, type FarmTool } from './engine'
import type { FarmCalendar } from './weather'
import type { BuildAnchor, BuildGhost } from './villageLayout'
import type { ScenePlot, FarmSceneState, PlotAnchor, BuildingAnchor, HelperAnchor, ActivityAnchor, createFarmScene } from './scene'
const props = defineProps<{ state: FarmSceneState; calendar: FarmCalendar; disabled: boolean; preview?: boolean; buildGhost?: BuildGhost|null; selectedBuilding?: BuildingId; ownedBuildings?: BuildingLevels; expansion?: { cost: number; level: number }; effect: { index: number; key: number; kind: string; text?: string } | null }>()
const emit = defineEmits<{ buildAnchor: [value: BuildAnchor | null]; buildPoint:[x:number,z:number,click:boolean,id?:string]; pick: [index: number]; locate: [region: number | null]; building: [id: BuildingId, key?: string]; helper: []; activity: ['market' | 'rewards'] }>()
const helperAnchor = shallowRef<HelperAnchor | null>(null), activityAnchors = shallowRef<ActivityAnchor[]>([])
const navigation = ref<'move' | 'rotate'>('move')
function setNavigation(mode:'move'|'rotate'){navigation.value=mode;clearPointer();scene?.setNavigation(mode)}
function locateBuilding(id:BuildingId, key?:string){clearPointer();scene?.locateBuilding(id,key)}
function resetView(){clearPointer();scene?.reset()}
function zoom(delta:number){clearPointer();scene?.zoom(delta)}
function onWheel(event: WheelEvent) {
  clearPointer()
  // Only the canvas owns scrolling; HUD controls and browser zoom keep their usual behavior.
  if (!ready.value || props.disabled || event.target !== canvas.value || event.ctrlKey || event.metaKey || event.shiftKey) return
  if (!Number.isFinite(event.deltaY) || !event.deltaY || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return
  event.preventDefault()
  const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? (canvas.value?.clientHeight || 800) : 1
  const pixels = Math.max(-200, Math.min(200, event.deltaY * unit))
  zoom(-pixels * .0015)
}
function visitVillager(id: 'market' | 'rewards') {
  if (props.disabled || props.preview) return
  if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) scene?.greetVillager(id)
  emit('activity', id)
}
defineExpose({ locateBuilding, resetView })
const container = ref<HTMLDivElement | null>(null), hovered = ref<number | null>(null), hoveredBuilding = ref<string | null>(null), hoveredVillager = ref<'market' | 'rewards' | null>(null)
const buildingAnchors = shallowRef<BuildingAnchor[]>([])
function buildingName(id: BuildingId) { return BUILDINGS.find(item => item.id === id)!.name }
function buildingLevel(id: BuildingId) { return (props.ownedBuildings ?? props.state.buildings)[id] }
const pointerMouse = ref(false)
let pointerFrame = 0, pendingPointer: { x: number; y: number; target: Element } | null = null
const cursorTool = computed(() => ready.value && !props.disabled && !props.preview && pointerMouse.value && hovered.value !== null ? statusTool(props.state.plots[hovered.value]!) : null)
// The browser moves this cursor independently of Vue and WebGL render frames.
const cursorStyle = computed(() => cursorTool.value ? { '--farm-tool-cursor': `url("/games/token-farm/tools/cursors/${cursorTool.value}.png") 4 4, pointer` } : undefined)
function clearPointer() {
  hoveredHead.value = false
  window.cancelAnimationFrame(pointerFrame); pointerFrame = 0; pendingPointer = null
  hovered.value = null; hoveredBuilding.value = null; hoveredVillager.value = null; pointerMouse.value = false
}
function trackPointer(event: PointerEvent) {
  if (event.pointerType !== 'mouse' || event.buttons || props.disabled || props.preview) { clearPointer(); return }
  pendingPointer = { x: event.clientX, y: event.clientY, target: event.target as Element }
  if (!pointerFrame) pointerFrame = window.requestAnimationFrame(flushPointer)
}
function flushPointer() {
  pointerFrame = 0
  const event = pendingPointer; pendingPointer = null
  if (!event || !container.value || props.disabled || props.preview) return
  pointerMouse.value = true
  const target = event.target, button = target.closest<HTMLButtonElement>('.three-plot-labels button')
  const building = target.closest<HTMLButtonElement>('.three-building-actions button')
  hoveredHead.value = false
  if (building) { hoveredBuilding.value = building.dataset.buildingKey ?? null; hovered.value = null; hoveredVillager.value = null; return }
  // Projected labels are for display/keyboard access. Mouse picking always uses the bed shape.
  const hit = target === canvas.value || button ? scene?.hitTest(event.x, event.y) : null
  hoveredHead.value = !!hit?.head
  hovered.value = hit?.plot ?? null; hoveredBuilding.value = hit?.buildingKey ?? hit?.building ?? null; hoveredVillager.value = hit?.activity ?? null
}
const canvas = ref<HTMLCanvasElement | null>(null), ready = ref(false), failed = ref(false)
const anchors = shallowRef<PlotAnchor[]>([])
const hoveredHead = ref(false)
const inspected = ref<string | null>(null)
const field = computed(() => {
  const s = props.state, slots = s.landSlots ?? initialLandSlots(s.unlocked)
  return { beds: fieldBeds(slots,s.layout), heads: fieldHeads(s.layout) }
})
const inspection = computed(() => {
  const h = inspected.value && field.value.heads.find(i => i.id === inspected.value)
  return h ? { count: field.value.beds.filter(b => reaches(h,b)).length } : null
})
function setHead(id: string | null) { inspected.value = id; scene?.inspectSprinkler?.(id); clearPointer() }
function toggleHead(id: string | null) {
  if (!props.preview && !props.disabled && !props.state.visiting) setHead(id === inspected.value ? null : id)
}
watch([() => props.state.farmId, () => props.state.visiting, () => props.preview, () => props.disabled], () => { if (inspected.value) setHead(null) })
watch(inspection, value => { if (!value && inspected.value) setHead(null) })
const canvasVersion = ref(0)
function plotDescription(plot: ScenePlot) {
  if (plot.phase === 'empty' && plot.action === 'upgrade') return plot.level >= 3 ? '土地 · 已满级' : `土地 · Lv.${plot.level} · ${plot.upgradeCost ?? plot.level * 120} 金币`
  const name = plot.crop ? cropFor(plot.crop).name : ''
  return name && !plot.label.includes(name) ? `${name} · ${plot.label}` : plot.label
}
function statusTool(plot: ScenePlot): FarmTool | null {
  return plot.action === undefined ? plotTool(plot) : plot.action
}
function needsAction(plot: ScenePlot) {
  const tool = statusTool(plot)
  return tool === 'water' || tool === 'weed' || tool === 'tend' || tool === 'harvest' || tool === 'clear'
}
let scene: ReturnType<typeof createFarmScene> | undefined, alive = true, attempt = 0
async function start() {
  inspected.value = null
  const stamp = ++attempt; clearPointer(); ready.value = false; failed.value = false; activityAnchors.value = []
  scene?.dispose(); scene = undefined
  canvasVersion.value++; await nextTick()
  try {
    const { createFarmScene } = await import('./scene')
    if (!alive || stamp !== attempt || !canvas.value) return
    scene = createFarmScene(canvas.value, i => { if (!props.disabled && !props.preview) emit('pick', i) }, points => { anchors.value = points }, { onPick(id, key) { if (!props.disabled) emit('building', id, key) }, onProject(points) { buildingAnchors.value = points } }, anchor => { helperAnchor.value = anchor }, points => { activityAnchors.value = points }, visitVillager,(x,z,tap,id)=>{if(!props.disabled && props.state.editing)emit('buildPoint',x,z,tap,id)}, anchor => emit('buildAnchor', anchor), toggleHead)
    scene.buildPreview(props.buildGhost ?? null)
    scene.setCalendar(props.calendar)
    scene.update(props.state); scene.setNavigation(navigation.value); ready.value = true
  } catch { if (alive && stamp === attempt) failed.value = true }
}
function onLost(event: Event) { if (alive && event.target === canvas.value) { clearPointer(); emit('buildAnchor', null); ready.value = false; failed.value = true; activityAnchors.value = []; scene?.dispose(); scene = undefined } }
watch(() => props.calendar, calendar => scene?.setCalendar(calendar))
watch(() => props.buildGhost, value=>scene?.buildPreview(value??null))
watch(() => props.state, state => scene?.update(state), { deep: true })
watch([() => props.state.gardenPage, () => props.state.focus, () => props.state.visiting, () => props.disabled, () => props.preview], clearPointer)
watch(() => props.effect?.key, () => { if (props.effect && !window.matchMedia('(prefers-reduced-motion: reduce)').matches) scene?.burst(props.effect.index, props.effect.kind) })
onMounted(() => {
  for (const tool of Object.keys(TOOL_NAMES)) { const image = new Image(); image.src = `/games/token-farm/tools/cursors/${tool}.png` }
  void start()
})
onBeforeUnmount(() => { clearPointer(); alive = false; attempt++; scene?.dispose() })
</script>
<style scoped>
.farm-three{position:relative;width:100%;height:clamp(560px,48vw,720px);background:#d8e3d5;overflow:hidden}
.farm-three canvas{display:block;width:100%;height:100%;cursor:grab;touch-action:pan-y}.farm-three canvas:active{cursor:grabbing}.tool-active canvas{cursor:var(--farm-tool-cursor,pointer)}
.head-keyboard:not(:focus-visible){position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);pointer-events:none}.head-keyboard:focus-visible{position:absolute;left:12px;top:24%;z-index:6;background:#fffbed;padding:6px}
.sprinkler-readout{position:absolute;top:23%;left:50%;transform:translateX(-50%);z-index:5;display:flex;align-items:center;gap:7px;padding:0 4px 0 12px;border-radius:18px;border:1px solid #a6d4bd;background:#1e504af4;color:#f1fff3;font-size:12px;white-space:nowrap;box-shadow:0 3px 12px #20382c30}.sprinkler-readout button{display:grid;place-items:center;width:32px;height:32px;color:inherit;background:none;border:0;cursor:pointer}
@media(pointer:coarse){.sprinkler-readout button{height:40px;width:40px}}
.three-plot-labels{position:absolute;inset:0;pointer-events:none}
.three-plot-labels button{position:absolute;transform:translate(-50%,-50%);pointer-events:none;user-select:none;display:grid;place-items:center;width:40px;height:40px;padding:0;border:0;background:transparent;color:#5d7451;z-index:1}
.plot-status{display:grid;place-items:center;width:27px;height:27px;border:1px solid #fff9e3c9;border-radius:9px;background:#fff9e8e8;box-shadow:0 2px 5px #34472b24;opacity:0;pointer-events:none;transition:opacity .15s,background .18s}
.plot-status img{display:block;width:19px;height:19px;object-fit:contain}
.ripe .plot-status{background:#416b48;border-color:#bcd0a1;color:#fff1b4}.attention .plot-status{background:#fae7b9;border-color:#fff2d5;color:#91652f}
.three-plot-labels button.hovered,.three-plot-labels button:focus-visible{z-index:4}.three-plot-labels button.needs-action .plot-status,.three-plot-labels button.hovered .plot-status,.three-plot-labels button:focus-visible .plot-status{opacity:1}
.plot-tooltip{position:absolute;bottom:calc(100% - 2px);left:50%;transform:translateX(-50%) translateY(3px);white-space:nowrap;padding:7px 10px;border-radius:8px;background:#fffbedf5;border:1px solid #ffffffb3;box-shadow:0 4px 14px #314a2d26;color:#4c5b40;font-size:11px;line-height:1.4;opacity:0;visibility:hidden;pointer-events:none;transition:opacity .15s,transform .15s}
.three-plot-labels button.hovered .plot-tooltip,.three-plot-labels button:focus-visible .plot-tooltip{opacity:1;visibility:visible;transform:translateX(-50%) translateY(0)}
.three-plot-labels button.working .plot-tooltip{opacity:0;visibility:hidden}.plot-tooltip small{display:block;font-size:9px;color:#7d8e69;margin-top:3px}.overview .plot-status{width:16px;height:16px;border-radius:5px}.overview .plot-status img{width:12px;height:12px}

.three-helper-button{position:absolute;transform:translate(-50%,-100%);display:flex;align-items:center;gap:4px;min-height:28px;padding:4px 8px;border:1px solid #fff7dc;border-radius:8px;background:#fff8e9ec;color:#61784e;font-size:10px;white-space:nowrap;z-index:6;box-shadow:0 2px 8px #34472b20;cursor:pointer}.three-helper-button[data-phase=working]{background:#e8efd5}
.three-message button{border:1px solid #fff7e2;border-radius:10px;padding:7px 10px;background:#fffbefed;color:#53664b;font-weight:600;font-size:12px;min-width:44px;min-height:44px;box-shadow:0 2px 8px #45543a10}
.three-villagers{position:absolute;inset:0;pointer-events:none;z-index:7}
.three-villager{position:absolute;display:flex;align-items:center;justify-content:center;transform:translate(-50%,-100%);min-width:70px;min-height:36px;padding:3px 4px;border:0;background:none;color:#526a45;pointer-events:auto;cursor:pointer}
.three-villager:disabled{cursor:default;opacity:.84}
.villager-sign{position:relative;display:block;padding:6px 8px;border:1px solid #f7e6bc;border-bottom:2px solid #9d8051;border-radius:5px;background:linear-gradient(#fff4d6,#ead7a8);box-shadow:0 2px 4px #3c462c24;text-align:center}
.villager-sign::after{content:'';position:absolute;left:calc(50% - 3px);bottom:-5px;width:6px;height:6px;background:#9d8051;transform:rotate(45deg);z-index:-1}
.villager-sign strong{font-size:10px;line-height:1.25;font-weight:600;white-space:nowrap}
.villager-sign small{position:absolute;bottom:calc(100% + 6px);left:50%;transform:translateX(-50%);display:none;padding:5px 7px;border:1px solid #e4dabe;border-radius:6px;background:#fffbed;color:#687451;font-size:10px;line-height:1.3;white-space:nowrap;pointer-events:none}
.three-villager:hover:not(:disabled) .villager-sign small,.three-villager:focus-visible .villager-sign small{display:block}
.three-villager:hover:not(:disabled) .villager-sign{background:#fff4cf;border-color:#b79c62}
.villager-ready{position:absolute;top:-9px;right:-9px;padding:2px 4px;border:1px solid #fff1c6;border-radius:6px;background:#bd8842;color:#fff8e9;font-size:9px;font-style:normal;white-space:nowrap}
.three-villager.compact{min-width:52px;min-height:32px;padding:2px}.three-villager.compact.villager-market{margin-left:-12px}.three-villager.compact.villager-rewards{margin-left:12px}
.three-villager:focus-visible{outline:3px solid #d98d42;outline-offset:2px;border-radius:8px}
@media(pointer:coarse){.three-villager{min-height:44px}}

.three-hint{position:absolute;right:17px;top:20px;color:#50684c;font-size:10px;letter-spacing:.08em;pointer-events:none}
.three-accessible{position:absolute;left:16px;top:47px;z-index:3;max-width:calc(100% - 160px);font-size:11px;color:#465b3e}
.three-accessible summary{background:#fffbece6;padding:9px 11px;border-radius:9px;cursor:pointer}
.three-accessible>div{display:grid;grid-template-columns:repeat(3,1fr);gap:4px;max-height:240px;overflow:auto;padding:8px;background:#fff8ebf5;border-radius:8px}
.three-accessible>div button{font-size:11px;text-align:left;padding:7px;border:1px solid #d8d6bd;border-radius:5px;min-height:44px}
.three-message{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;flex-direction:column;gap:12px;color:#53664a;font-size:13px}
.scene-unavailable canvas{visibility:hidden}.scene-unavailable .three-message{inset:16px 14px auto;min-height:120px}.scene-unavailable .three-accessible{left:16px;right:16px;top:155px;max-width:none}.scene-unavailable .three-accessible>div{max-height:180px}
.farm-three button:focus-visible,.three-accessible summary:focus-visible{outline:3px solid #d98d42;outline-offset:3px}
.three-plot-labels button.frontier{display:flex;align-items:center;justify-content:center;gap:2px;min-width:0;min-height:0;padding:0;border:0;z-index:2;overflow:visible}
.three-plot-labels button.frontier::before{content:'';position:absolute;width:50px;height:32px;background:#fff8e5f5;border:1px solid #b5a16b;border-bottom:3px solid #8d784c;border-radius:7px;box-shadow:0 3px 8px #33482a33;pointer-events:none;opacity:0}
.frontier-plus,.frontier-copy{position:relative;pointer-events:none;opacity:0}.frontier-plus{color:#69854c;font-size:16px;font-weight:600}.frontier-copy{font-size:9px;white-space:nowrap;color:#435c38}.frontier-copy small{position:absolute;top:calc(100% + 15px);left:50%;transform:translateX(-50%);display:none;padding:5px 8px;border:1px solid #c8c9aa;border-radius:6px;background:#fff9e8;color:#667954;font-size:10px;box-shadow:0 3px 8px #33482a22;white-space:nowrap}.frontier.hovered .frontier-copy small,.frontier:focus-visible .frontier-copy small{display:block}
.three-plot-labels button.frontier:is(.hovered,:focus-visible)::before,.frontier:is(.hovered,:focus-visible)>.frontier-plus,.frontier:is(.hovered,:focus-visible)>.frontier-copy{opacity:1}
@media(hover:hover){.three-plot-labels button.frontier:hover::before,.frontier:hover>.frontier-plus,.frontier:hover>.frontier-copy{opacity:1}.frontier:hover .frontier-copy small{display:block}}
.three-plot-labels button.frontier.compact::before{width:22px;height:22px}.frontier.compact .frontier-copy{display:none}
.three-plot-labels button.frontier:hover::before,.three-plot-labels button.frontier.selected::before{background:#f2f6e0;border-color:#718c53}
@media(max-width:640px){.farm-three{height:560px}.three-hint{display:none}.three-accessible{left:10px;top:42px}.three-plot-labels button{width:44px;height:44px}.plot-tooltip{font-size:10px}}

.building-hovered canvas{cursor:pointer}
.three-building-actions{position:absolute;inset:0;pointer-events:none}
.three-building-actions>button{position:absolute;transform:translate(-50%,-50%);display:grid;place-items:center;width:44px;height:44px;padding:0;border:0;background:transparent;pointer-events:auto;z-index:5;cursor:pointer}
.building-plus{display:grid;place-items:center;width:38px;height:38px;border:2px solid #fff7df;border-radius:50%;background:#6c8954;color:#fffbe9;font-size:27px;font-weight:500;box-shadow:0 3px 12px #344d3040;opacity:0;pointer-events:none}
.building-tooltip{position:absolute;bottom:calc(100% + 5px);left:50%;transform:translateX(-50%);padding:7px 10px;border:1px solid #e4dabe;border-radius:9px;background:#fffbedf5;color:#405c3c;font-size:11px;font-weight:600;white-space:nowrap;box-shadow:0 4px 14px #344d3024;opacity:0;pointer-events:none}
.building-tooltip small{display:block;font-size:10px;font-weight:400;color:#7c8969;margin-top:3px}
.three-building-actions>button:is(.hovered,:focus-visible)>.building-plus,.three-building-actions>button:is(.hovered,:focus-visible)>.building-tooltip{opacity:1}
.three-building-actions>button.complete .building-plus{font-size:20px;background:#879b71}
@media(hover:hover){.three-building-actions>button:hover>.building-plus,.three-building-actions>button:hover>.building-tooltip{opacity:1}}
@media(prefers-reduced-motion:reduce){.plot-status,.plot-tooltip{transition:none}}

</style>
