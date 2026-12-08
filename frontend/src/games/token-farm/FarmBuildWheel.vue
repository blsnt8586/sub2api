<template>
  <div ref="layer" class="wheel-layer" @keydown.esc.stop="emit('action', 'cancel')">
    <div v-if="placement" ref="arcElement" class="build-wheel placement-arc" data-layout="arc" role="group"
      :aria-label="`${name}的选址操作`" :data-side="arc?.side" :style="arc ? { left: `${arc.x}px`, top: `${arc.y}px` } : { visibility: 'hidden' }">
      <span id="farm-placement-status" class="arc-caption" :class="{ invalid: placement.blocked }" role="status">{{ placement.caption }}</span>
      <div class="arc-tools">
        <button type="button" data-action="rotate" aria-label="旋转预览" @click.stop="emit('action', 'rotate')"><Icon name="refresh" size="sm" />旋转</button>
        <button type="button" data-action="confirm" :aria-label="placement.label" aria-describedby="farm-placement-status"
          :disabled="placement.blocked" @click.stop="emit('action', 'confirm')"><Icon name="check" size="sm" />{{ placement.short }}</button>
        <button type="button" data-action="cancel" aria-label="取消放置" @click.stop="emit('action', 'cancel')"><Icon name="x" size="sm" />取消</button>
      </div>
    </div>
    <div v-else class="build-wheel" role="group" :aria-label="`${name}的操作`" :data-layout="points ? 'ring' : 'dock'"
      :style="points ? undefined : { top: `${bounds.bottom - 52}px` }">
      <button v-for="(tool, index) in tools" :key="tool.action" type="button" :data-action="tool.action"
        :style="points ? { left: `${points[index]!.x}px`, top: `${points[index]!.y}px` } : undefined"
        :aria-label="tool.label" :title="tool.title" @click.stop="emit('action', tool.action)">
        <Icon :name="tool.icon" size="sm" /><span>{{ tool.short }}</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { buildWheelPoints, placementArc } from './buildWheel'
import type { BuildAnchor } from './villageLayout'

const props = defineProps<{
  anchor: BuildAnchor | null; plot: boolean; name: string
  placement?: { label: string; short: string; caption: string; blocked: boolean }
}>()
const emit = defineEmits<{ action: [value: 'move' | 'rotate' | 'remove' | 'cancel' | 'confirm'] }>()
const tools = computed(() => [
  { action: 'move', icon: 'arrowsUpDown', label: '移动', short: '移动', title: '移动到其他位置' },
  { action: 'rotate', icon: 'refresh', label: '原地旋转', short: '旋转', title: '原地旋转 90°' },
  { action: 'remove', icon: props.plot ? 'inbox' : 'trash', label: props.plot ? '收起菜地' : '拆除', short: props.plot ? '收起' : '拆除', title: props.plot ? '收起这块菜地' : '拆除这个物件' },
  { action: 'cancel', icon: 'x', label: '取消选中', short: '取消', title: '取消选中' }
] as const)
const layer = ref<HTMLElement | null>(null)
const arcElement = ref<HTMLElement | null>(null)
const size = ref({ width: 0, height: 0 })
const bounds = ref({ width: 0, top: 0, bottom: 0 })
const points = computed(() => buildWheelPoints(props.anchor, bounds.value))
const arc = computed(() => props.anchor && size.value.width ? placementArc(props.anchor, bounds.value, size.value) : null)
let observer: ResizeObserver | undefined
onMounted(() => {
  const el = layer.value!, hud = el.parentElement?.querySelector('.farm-hud'), bar = el.parentElement?.querySelector('.builder')
  const measure = () => {
    const rect = el.getBoundingClientRect()
    bounds.value = { width: rect.width, top: hud ? hud.getBoundingClientRect().bottom - rect.top : 0,
      bottom: bar ? bar.getBoundingClientRect().top - rect.top - 3 : rect.height }
    if (arcElement.value) size.value = { width: arcElement.value.offsetWidth, height: arcElement.value.offsetHeight }
  }
  measure(); observer = new ResizeObserver(measure)
  for (const target of [el, hud, bar, arcElement.value]) if (target) observer.observe(target)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<style scoped>
.wheel-layer { position:absolute; inset:0; z-index:8; pointer-events:none }
.build-wheel button { display:flex; flex-direction:column; align-items:center; justify-content:center; gap:2px; width:46px; height:46px; border-radius:50%; border:2px solid #fff8e1; background:#fcfaec; color:#375149; box-shadow:0 2px 6px #21372c70; font-size:11px; line-height:13px; font-weight:700; cursor:pointer; pointer-events:auto; touch-action:manipulation }
.build-wheel button[data-action=move] { background:#41644d; color:white }
.build-wheel button[data-action=rotate] { background:#eff4ef; color:#34616d }
.build-wheel button[data-action=remove] { background:#fff2de; color:#81482e }
.build-wheel button[data-action=cancel] { background:#edeade; color:#536051 }
.build-wheel button:focus-visible { outline:3px solid #143c36; outline-offset:2px }
@media (hover:hover) { .build-wheel button:hover { box-shadow:0 0 0 2px #54795d,0 3px 8px #24372d60 } }
.build-wheel[data-layout=ring] button { position:absolute; transform:translate(-50%, -50%) }
.build-wheel[data-layout=dock] { position:absolute; left:50%; transform:translateX(-50%); display:flex; gap:5px }
.placement-arc { position:absolute; display:flex; flex-direction:column; align-items:center; gap:4px; width:196px; max-width:calc(100% - 12px); }
.arc-caption { max-width:100%; padding:4px 10px; border-radius:12px; background:#213e32f5; color:#fffbed; font-size:12px; line-height:1.35; text-align:center; box-shadow:0 1px 5px #142f2845; }
.arc-caption.invalid { background:#7f392b; }
.arc-tools { display:flex; gap:7px; align-items:flex-start; padding-bottom:10px; }
.placement-arc button[data-action=confirm] { width:52px; height:52px; background:#376749; color:#fffbed; }
.placement-arc button[data-action=confirm]:disabled { background:#e4dfcf; color:#6b665c; cursor:not-allowed; }
.placement-arc[data-side=above] button:not([data-action=confirm]) { transform:translateY(10px); }
.placement-arc[data-side=below] { flex-direction:column-reverse; }
.placement-arc[data-side=below] .arc-tools { padding:10px 0 0; align-items:flex-end; }
.placement-arc[data-side=below] button:not([data-action=confirm]) { transform:translateY(-10px); }
</style>
