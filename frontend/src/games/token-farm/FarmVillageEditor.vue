<template>
  <FarmBuildWheel v-if="wheel && candidate" :anchor="anchor?.id === candidate.id ? anchor : null"
    :name="itemName" :plot="candidate.kind === 'plot'" @action="wheelAction" />
  <FarmBuildWheel v-else-if="placing && pinned && targetAnchor" :anchor="targetAnchor" :name="itemName"
    :plot="candidate?.kind === 'plot'" :placement="placementTools" @action="wheelAction" />
  <div v-if="placing && (!pinned || !targetAnchor)" class="placement-hint" @keydown.esc.stop="escape">
    <span role="status"><strong>{{ itemName }}</strong>{{ quote !== undefined ? ` · ${quote} 金币` : '' }} · {{ problem || (pinned ? '位置已在画外，可点地图重新选址' : '点一格空草地预览') }}</span>
    <button type="button" aria-label="取消选址" @click="clear"><Icon name="x" size="sm" /></button>
  </div>
  <section v-if="!placing" class="builder" :class="{ compact: wheel }" aria-label="庄园建造" @keydown.esc.stop="escape">
    <header>
      <strong><Icon name="cube" size="sm" />{{ wheel ? itemName : '庄园建造' }}</strong>
      <span v-if="wheel && (message || rangeText)" role="status">{{ message || rangeText }}</span>
      <div>
        <button v-if="wheel && candidate?.kind === 'gazebo' && farm.decorations.gazebo" @click="emit('previewGazebo', candidate.id)">{{ farm.buildings.gazebo < 3 ? '升级凉亭' : '查看外观' }}</button>
        <button v-if="!smart && !candidate" class="smart-trigger" @click="startSmart">
          <Icon name="sparkles" size="sm" />智能整理</button
        ><button aria-label="完成建造" @click="emit('close')">完成</button>
      </div>
    </header>
    <template v-if="smart && plan">
      <div class="smart-panel">
        <strong>{{ stocks.sprinkler.placed ? '菜地与喷灌联排' : `整理场上 ${placed} 块菜地` }}</strong>
        <div class="tabs">
          <button v-for="s in shapes" :key="s.id" :aria-pressed="shape === s.id" @click="shape = s.id">
            {{ s.name }}
          </button>
        </div>
      </div>
      <div v-if="stocks.sprinkler.placed" class="smart-coverage" role="status">
        <span><Icon name="droplet" size="sm" />喷灌覆盖 <b>{{ plan.coveredBefore }} → {{ plan.coveredAfter }}</b> / {{ placed }} 块</span>
        <small>{{ plan.coveredAfter === placed && placed ? '全部覆盖' : `还有 ${placed - plan.coveredAfter} 块未覆盖` }} · 场上 {{ stocks.sprinkler.placed }} 台</small>
      </div>
      <p>{{ plan.moved || plan.movedHeads ? `将移动 ${plan.moved} 块菜地${stocks.sprinkler.placed ? `、${plan.movedHeads} 台喷灌器` : ''}，作物和成熟时间保留。` : placed ? '当前布局无需调整。' : '请先摆放菜地。' }}</p>
      <div class="actions">
        <button @click="clear">取消预览</button
        ><button class="primary" :disabled="!plan.moved && !plan.movedHeads" @click="applySmart">应用整理</button>
      </div>
    </template>
    <template v-else-if="candidate && confirmDelete">
      <div class="selection">
        <img :src="thumbnail(candidate.kind)" alt="" />
        <div>
          <strong>{{ itemName }}</strong>
          <p role="status">{{ message || '地里的作物将被清除，土地可以免费再摆。' }}</p>
        </div>
      </div>
      <div class="actions">
        <button @click="confirmDelete = false">保留作物</button
        ><button class="danger" @click="remove(true)">确认清除并收起</button>
      </div>
    </template>
    <template v-else-if="!candidate">
      <div class="tabs" aria-label="建造分类">
        <button
          v-for="tab in groups"
          :key="tab.title"
          :aria-pressed="category === tab.title"
          @click="changeCategory(tab.title)"
        >
          {{ tab.title }}
        </button>
      </div>
      <div class="shelf" :key="category" aria-label="建造图册">
        <button
          v-for="kind in currentKinds"
          :key="kind"
          class="card"
          :data-kind="kind"
          :aria-label="cardTitle(kind)"
          :aria-describedby="`build-stock-${kind} build-note-${kind}`"
          :title="availability(kind) || cardNote(kind)"
          :aria-disabled="!!availability(kind)"
          @click="choose(kind)"
        >
          <img :src="thumbnail(kind)" alt="" width="80" height="62" draggable="false" /><b>{{
            cardTitle(kind)
          }}</b>
          <span :id="`build-stock-${kind}`" class="stock-line">
            <span>场上 <b>{{ stocks[kind].placed }}</b></span>
            <span :class="{ available: stocks[kind].available > 0 }">可摆 <b>{{ stocks[kind].available }}</b></span>
          </span>
          <small :id="`build-note-${kind}`" :class="{ 'price-tag': offer(kind) !== undefined }">{{ cardNote(kind) }}</small>
        </button>
      </div>
      <footer>
        <span v-if="category === '田园'"
          >已开垦 <b>{{ farm.unlocked }}</b> · 场上 <b>{{ placed }}</b> · 待摆 <b>{{ stored }}</b></span
        ><span role="status">{{ message || '库存免费摆，标价物件确认后扣金币' }}</span>
      </footer>
    </template>
  </section>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import FarmBuildWheel from './FarmBuildWheel.vue'
import { levelFor, MAX_PLOTS, unlockCost, unlockLevel, type Farm } from './engine'
import { reaches, SPRINKLER_RADIUS } from './irrigation'
import { planField, type FieldPlan, type FieldShape } from './smartField'
import { buildPrice, countVillageItems, noStockReason, villageStock } from './villageStock'
import {
  CATALOG,
  UNIQUE,
  footprint,
  nextPlotSlot,
  itemAt,
  placementError,
  rotatedInPlace,
  type BuildAnchor,
  type BuildGhost,
  type VillageItem,
  type VillageKind,
  type VillageLayout
} from './villageLayout'

const props = defineProps<{
  farm: Farm
  items: VillageLayout
  anchor: BuildAnchor | null
  commit: (item: VillageItem, remove: boolean, confirmed: boolean, quotedPrice?: number) => string | null
  arrange: (shape: FieldShape, preview: FieldPlan) => string | null
}>()
const emit = defineEmits<{
  close: []
  previewGazebo: [key: string]
  preview: [value: BuildGhost | null]
  layoutPreview: [value: VillageLayout | null]
}>()
const groups = [
  { title: '田园', kinds: ['plot', 'sprinkler', 'hive', 'cart', 'tools', 'wagon'] },
  { title: '建筑', kinds: ['house', 'workshop', 'windmill', 'garden', 'gazebo'] },
  { title: '园艺', kinds: ['apple', 'oak', 'birch', 'flowers', 'fern', 'bush', 'rock'] },
  { title: '道路水景', kinds: ['path', 'fence', 'pond', 'creek', 'lamp', 'wreath', 'flags', 'lanterns'] },
  { title: '居民', kinds: ['market', 'rewards', 'gardener', 'hen', 'dog'] }
] as const
const shapes = [
  { id: 'square', name: '紧凑方田' },
  { id: 'wide', name: '横向田垄' }
] as const
const category = ref<string>('田园')
const currentKinds = computed(() => groups.find((tab) => tab.title === category.value)!.kinds)
const candidate = ref<VillageItem | null>(null)
const quote = ref<number>() // Captured on catalog selection; moving a placed piece never authorizes a purchase.
const mode = ref<'selected' | 'placing'>('selected')
const hasTarget = ref(false),
  pinned = ref(false),
  confirmDelete = ref(false),
  message = ref('')
const wheel = computed(() => !!candidate.value && mode.value === 'selected' && !confirmDelete.value)
const placing = computed(() => !!candidate.value && mode.value === 'placing')
const targetAnchor = computed(() => props.anchor?.id === candidate.value?.id ? props.anchor : null)
const smart = ref(false),
  shape = ref<FieldShape>('square')
const plan = computed(() => (smart.value ? planField(props.items, shape.value) : null))
const stocks = computed(() => {
  const counts = countVillageItems(props.items)
  const all = {} as Record<VillageKind, ReturnType<typeof villageStock>>
  for (const kind of Object.keys(CATALOG) as VillageKind[]) all[kind] = villageStock(props.farm, kind, counts.get(kind) ?? 0)
  return all
})
const placed = computed(() => stocks.value.plot.placed)
const stored = computed(() => stocks.value.plot.available)
const price = computed(() => unlockCost(props.farm))
const paid = computed(
  () =>
    candidate.value?.kind === 'plot' && !props.farm.landSlots.includes(Number(candidate.value.id.slice(5)))
)
const itemName = computed(() => {
  const i = candidate.value!
  if (i.kind === 'gazebo') return `凉亭 · Lv.${props.farm.buildings.gazebo}`
  if (i.kind !== 'plot') return CATALOG[i.kind][0]
  return paid.value
    ? `开垦第 ${props.farm.unlocked + 1} 块地`
    : `菜地 ${props.farm.landSlots.indexOf(Number(i.id.slice(5))) + 1}`
})
const problem = computed(() => {
  const i = candidate.value
  if (!i || mode.value === 'selected') return ''
  if (quote.value !== undefined && props.farm.coins < quote.value) return `还差 ${quote.value - props.farm.coins} 金币，可出售收成赚取`
  if (paid.value && levelFor(props.farm.xp) < unlockLevel(props.farm))
    return `开垦需要 Lv.${unlockLevel(props.farm)}`
  if (paid.value && props.farm.coins < price.value) return `开垦需要 ${price.value} 金币，余额不足`
  return hasTarget.value ? placementError(props.items, i) : ''
})
const rangeText = computed(() => {
  const h = candidate.value
  return h?.kind === 'sprinkler' ? `半径 ${SPRINKLER_RADIUS} 格 · 覆盖 ${props.items.filter(b => b.kind === 'plot' && reaches(h,b)).length} 块菜地` : ''
})
const placementTools = computed(() => {
  const item = candidate.value!
  if (quote.value !== undefined) return {
    short: '购买', label: `购买并放置 · ${quote.value} 金币`, blocked: !!problem.value,
    caption: problem.value || message.value || `${itemName.value} · ${quote.value} 金币｜购后剩 ${props.farm.coins - quote.value}`
  }
  const short = paid.value ? '开垦' : item.kind === 'sprinkler' ? '安装' : props.items.some(i => i.id === item.id) ? '移动' : '放置'
  return {
    short, label: paid.value ? `开垦 · ${price.value} 金币` : `确认${short}`,
    caption: problem.value || message.value || rangeText.value || (paid.value ? `开垦新地 · ${price.value} 金币` : itemName.value),
    blocked: !!problem.value
  }
})
const thumbnail = (kind: VillageKind) => `/games/token-farm/build-catalog/${kind}.webp`
const cardTitle = (kind: VillageKind) =>
  kind === 'plot' ? (stored.value ? '摆回菜地' : '开垦新地') : CATALOG[kind][0]
function availability(kind: VillageKind) {
  if (kind === 'plot') return !stored.value && props.farm.unlocked >= MAX_PLOTS ? `已开垦全部 ${MAX_PLOTS} 块菜地` : ''
  const stock = stocks.value[kind]
  return stock.available || offer(kind) !== undefined || canMoveFromCard(kind) ? '' : noStockReason(kind, stock)
}
function offer(kind: VillageKind) {
  return stocks.value[kind].available ? undefined : buildPrice(kind)
}
function canMoveFromCard(kind: VillageKind) {
  const stock = stocks.value[kind]
  return kind !== 'plot' && buildPrice(kind) === undefined && stock.owned === 1 && stock.placed === 1
}
function cardNote(kind: VillageKind) {
  if (kind === 'plot')
    return stored.value
      ? `${stored.value} 块可免费摆回`
      : props.farm.unlocked >= MAX_PLOTS ? '已全部开垦' : `${price.value} 金币 · Lv.${unlockLevel(props.farm)}`
  const cost = offer(kind)
  if (cost !== undefined) return `添置 · ${cost} 金币`
  if (stocks.value[kind].available && buildPrice(kind) !== undefined) return '库存 · 免费摆放'
  if (!stocks.value[kind].owned) return '未解锁'
  if (canMoveFromCard(kind)) return '可移动'
  if (!stocks.value[kind].available) return '已摆满'
  return `${CATALOG[kind][1]} × ${CATALOG[kind][2]} 格`
}
function changeCategory(title: string) {
  category.value = title
  message.value = ''
}
function clear() {
  candidate.value = null
  quote.value = undefined
  smart.value = false
  hasTarget.value = false
  pinned.value = false
  confirmDelete.value = false
  message.value = ''
}
function escape() {
  if (smart.value || candidate.value) clear()
  else emit('close')
}
function select(item: VillageItem) {
  clear()
  candidate.value = { ...item }
  mode.value = 'selected'
}
function beginMove() {
  mode.value = 'placing'
  hasTarget.value = false
  pinned.value = false
  message.value = ''
}
function choose(kind: VillageKind) {
  clear()
  const locked = availability(kind)
  if (locked) {
    message.value = locked
    return
  }
  const existing = canMoveFromCard(kind) && props.items.find((i) => i.kind === kind)
  if (existing) {
    select(existing)
    beginMove()
    return
  }
  const slot = kind === 'plot' ? nextPlotSlot(props.farm.landSlots, props.items) : undefined
  quote.value = offer(kind)
  candidate.value = {
    id: kind === 'plot' ? `plot:${slot}` : UNIQUE.has(kind) ? kind : `${kind}:${crypto.randomUUID()}`,
    kind,
    x: 0,
    z: 0,
    r: 0
  }
  beginMove()
}
function point(x: number, z: number, click: boolean, id?: string) {
  if (smart.value || confirmDelete.value) return
  if (!candidate.value || mode.value === 'selected') {
    if (click) {
      const item = (id && props.items.find(i => i.id === id)) || itemAt(props.items, x, z)
      if (item) select(item)
      else clear()
    }
    return
  }
  if (pinned.value && !click) return
  const { w, d } = footprint(candidate.value)
  candidate.value = { ...candidate.value, x: x - Math.floor((w - 1) / 2), z: z - Math.floor((d - 1) / 2) }
  hasTarget.value = true
  message.value = ''
  pinned.value = click
}
function wheelAction(action: 'move' | 'rotate' | 'remove' | 'cancel' | 'confirm') {
  if (action === 'cancel') return clear()
  if (placing.value && pinned.value && candidate.value) {
    if (action === 'confirm') return place()
    if (action === 'rotate') {
      candidate.value = rotatedInPlace(candidate.value)
      message.value = ''
    }
    return
  }
  if (!wheel.value || !candidate.value) return
  if (action === 'move') return beginMove()
  if (action === 'remove') return remove(false)
  if (action !== 'rotate') return
  const next = rotatedInPlace(candidate.value)
  const error = props.commit(next, false, false)
  if (error) { message.value = `不能旋转：${error}`; return }
  candidate.value = next
  message.value = `朝向 ${next.r * 90}°`
}
function place() {
  if (!candidate.value || !pinned.value || problem.value) return
  const label = itemName.value, cost = quote.value
  const error = props.commit(candidate.value, false, false, cost)
  if (error) {
    message.value = error
    return
  }
  clear()
  message.value = cost === undefined ? `${label}已放置` : `已添置${label}，花费 ${cost} 金币`
}
function remove(confirmed: boolean) {
  const item = candidate.value
  if (!item) return
  const index = item.kind === 'plot' ? props.farm.landSlots.indexOf(Number(item.id.slice(5))) : -1
  const plot = props.farm.plots[index]
  if (plot && (plot.crop || plot.residue !== 'none') && !confirmed) {
    confirmDelete.value = true
    return
  }
  const error = props.commit(item, true, confirmed)
  if (error) {
    message.value = error
    return
  }
  clear()
  message.value = item.kind === 'plot' ? '菜地已收起，可免费摆回' : `${CATALOG[item.kind][0]}已收回库存`
}
function startSmart() {
  clear()
  smart.value = true
}
function applySmart() {
  const p = plan.value
  if (!p || (!p.moved && !p.movedHeads)) return
  const error = props.arrange(shape.value, p)
  clear()
  message.value = error || (stocks.value.sprinkler.placed ? `整理完成，喷灌覆盖 ${p.coveredAfter} 块菜地` : `已整理 ${p.moved} 块菜地`)
}
watch(plan, (value) => emit('layoutPreview', value?.layout ?? null))
watch([candidate, mode, hasTarget, pinned, problem], () =>
  emit(
    'preview',
    candidate.value
      ? {
          item: candidate.value,
          error: problem.value,
          selected: mode.value === 'selected',
          pinned: pinned.value,
          hidden: mode.value === 'placing' && !hasTarget.value
        }
      : null
  )
)
defineExpose({ point, escape, choose })
</script>
<style scoped>
.smart-coverage { display:flex; align-items:center; justify-content:space-between; gap:4px 12px; flex-wrap:wrap; background:#e2f0e6; color:#255449; border-radius:10px; padding:7px 10px; }
.smart-coverage span { display:flex; align-items:center; gap:5px; }
.smart-coverage b { font-size:15px; font-variant-numeric:tabular-nums; }
.smart-coverage small { font-size:12px; }

.placement-hint { position:absolute; z-index:8; bottom:12px; left:50%; transform:translateX(-50%); display:flex; align-items:center; gap:6px; width:max-content; max-width:calc(100% - 16px); padding:0 3px 0 14px; border-radius:24px; background:#213e32f2; color:#fffbed; font-size:12px; pointer-events:none; }
.placement-hint button { display:grid; place-items:center; flex:none; width:44px; height:44px; border-radius:50%; pointer-events:auto; cursor:pointer; }
.builder {
  position: absolute;
  z-index: 8;
  bottom: 10px;
  left: 50%;
  transform: translateX(-50%);
  width: min(650px, calc(100% - 16px));
  padding: 10px 14px 8px;
  border: 1px solid #d5caa8;
  border-bottom: 3px solid #aea073;
  border-radius: 16px;
  background: #fffaebf7;
  box-shadow: 0 5px 25px #33472c35;
  color: #364b38;
  font-size: 13px;
  pointer-events: auto;
}
.builder header,
.builder header > div,
.builder header strong,
.smart-trigger,
.actions,
.tabs,
.smart-panel,
footer,
.selection {
  display: flex;
  align-items: center;
  gap: 8px;
}
.builder header {
  justify-content: space-between;
}
.builder.compact { width:max-content; max-width:calc(100% - 16px); padding:4px 5px 4px 12px; }
.builder.compact header { gap:12px; }
.builder.compact header strong { flex-shrink:0; }
.builder header strong {
  font-size: 15px;
}
.builder button {
  cursor: pointer;
  color: inherit;
  border-radius: 8px;
  font: inherit;
}
.builder header button,
.actions button,
.tabs button {
  min-height: 36px;
  padding: 3px 12px;
  font-weight: 600;
}
.builder header button:last-child,
.actions .primary {
  background: #42664a;
  color: white;
}
.smart-trigger {
  border: 1px solid #b9c6a0;
  background: #ebf0db;
}
.tabs {
  gap: 3px;
  overflow: auto;
  scrollbar-width: thin;
  padding: 4px 0;
}
.tabs button {
  white-space: nowrap;
  color: #657152;
}
.tabs button[aria-pressed='true'] {
  background: #e1eacd;
  color: #304f37;
}
.shelf {
  display: flex;
  gap: 7px;
  overflow-x: auto;
  overscroll-behavior-x: contain;
  scrollbar-width: thin;
  padding: 2px 1px 5px;
}
.card {
  flex: 0 0 92px;
  display: grid;
  justify-items: center;
  padding: 3px 5px 6px;
  border: 1px solid #d8cfb3;
  background: linear-gradient(#f4f3e4, #fffbed);
}
.card img {
  height: 51px;
  width: 76px;
  object-fit: contain;
}
.card b {
  font-size: 12px;
}
.stock-line {
  display:flex; flex-wrap:wrap; justify-content:center; gap:0 5px; font-size:10px;
  color:#53604d; line-height:16px; font-variant-numeric:tabular-nums;
}
.stock-line span { white-space:nowrap }
.stock-line b { font-size:11px }
.stock-line .available { color:#245c3b }
.card small {
  font-size: 10px;
  color: #5c684e;
  white-space: nowrap;
}
.card .price-tag { border-radius:8px; padding:0 6px; color:#734714; background:#f7e8b9; font-weight:650; }
.card[aria-disabled='true'] img {
  filter: saturate(0.3);
  opacity: 0.58;
}
.card:hover,
.card:focus-visible {
  border-color: #73885d;
  background: #eaf0db;
}
footer {
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 2px 8px;
  padding-top: 3px;
  color: #58664b;
  font-size: 12px;
}
.selection {
  padding: 5px 0;
}
.selection img {
  width: 54px;
  height: 49px;
  object-fit: contain;
}
.selection strong,
.smart-panel strong {
  font-size: 14px;
}
.builder p {
  margin: 3px 0;
  color: #58634c;
}
.builder .invalid,
.builder .danger {
  color: #a23b30;
}
.smart-panel {
  justify-content: space-between;
  margin: 4px 0;
}
.actions {
  justify-content: flex-end;
  flex-wrap: wrap;
}
.actions button {
  background: #f5f1df;
  border: 1px solid #d0c7a7;
}
.actions .primary:disabled {
  opacity: 0.5;
}
.builder button:focus-visible {
  outline: 2px solid #956520;
  outline-offset: -2px;
}
@media (max-width: 540px) {
  .builder {
    padding: 7px 9px 6px;
    bottom: 6px;
  }
  .builder header strong {
    font-size: 14px;
  }
  .builder header button,
  .actions button,
  .tabs button {
    min-height: 40px;
    padding: 3px 8px;
  }
  .tabs {
    gap: 1px;
  }
  .card {
    flex-basis: 94px;
  }
  .card img {
    height: 43px;
  }
  .smart-panel {
    flex-wrap: wrap;
    gap: 2px;
  }
  .shelf {
    gap: 5px;
  }
}
</style>
