<template>
  <div class="farm-action-effect" :class="`action-${kind}`" aria-hidden="true">
    <FarmToolIcon :tool="tool" />
    <span>{{ label }}</span>
    <i v-for="i in 7" :key="i" :style="{ '--i': i }"></i>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import FarmToolIcon from './FarmToolIcon.vue'
import { TOOL_NAMES } from './interaction'
import type { FarmTool } from './engine'
const props = defineProps<{ kind: string; text?: string }>()
const tool = computed<FarmTool>(() => props.kind === 'expand' ? 'clear' : props.kind in TOOL_NAMES ? props.kind as FarmTool : 'upgrade')
const label = computed(() => props.text || TOOL_NAMES[tool.value])
</script>
<style scoped>
.farm-action-effect{position:absolute;pointer-events:none;transform:translate(-50%,-65%);width:80px;height:92px;z-index:7;color:#58724d}
.farm-action-effect>img{position:absolute;width:68px;height:68px;left:6px;top:-6px;object-fit:contain;filter:drop-shadow(0 3px 2px #24352145);transform-origin:40% 80%;animation:farm-tool-work .8s ease-in-out both}
.farm-action-effect>span{position:absolute;top:62px;left:50%;transform:translateX(-50%);white-space:nowrap;font-size:11px;font-weight:700;color:#fff9de;background:#3c6248ed;border:1px solid #f9f5d36b;border-radius:9px;padding:4px 9px;animation:farm-action-caption .9s ease-out both}
.farm-action-effect>i{position:absolute;top:43px;left:calc(12px + var(--i)*6px);width:4px;height:8px;border-radius:60% 50%;background:#b7e9ef;opacity:0;animation:farm-action-drop .6s ease-in calc(var(--i)*.035s) both}
.action-water>img{animation-name:farm-tool-pour}.action-tend>img{animation-name:farm-tool-spray}
.action-clear>img,.action-weed>img,.action-expand>img{animation-name:farm-tool-dig}.action-harvest>img{animation-name:farm-tool-lift}
.action-clear>i,.action-weed>i,.action-expand>i{background:#a88053;border-radius:2px;width:5px;height:5px;animation-name:farm-action-earth}.action-weed>i{background:#8cad5f}
.action-plant>i,.action-fertilize>i{background:#d8bd7d;width:4px;height:4px}.action-tend>i{background:#d6efdf;width:5px;height:5px}
.action-harvest>i,.action-upgrade>i{background:#f0d587;width:5px;height:5px;animation-name:farm-action-earth}
@keyframes farm-tool-pour{0%{transform:translate(8px,-6px) rotate(12deg);opacity:0}15%{opacity:1}35%,65%{transform:translate(-3px,4px) rotate(-30deg)}100%{transform:translate(6px,-8px) rotate(8deg);opacity:0}}
@keyframes farm-tool-dig{0%{transform:translate(10px,-14px) rotate(30deg);opacity:0}15%{opacity:1}40%{transform:translate(-3px,12px) rotate(-12deg)}65%{transform:translate(-10px,2px) rotate(-35deg)}100%{transform:translate(-4px,-12px) rotate(-15deg);opacity:0}}
@keyframes farm-tool-spray{0%,100%{transform:translate(9px,-4px);opacity:0}20%,60%{opacity:1;transform:translate(-3px,4px) rotate(-7deg)}40%,75%{transform:translate(3px,1px) rotate(5deg)}}
@keyframes farm-tool-lift{0%{transform:translateY(10px) rotate(-8deg);opacity:0}20%{opacity:1}50%{transform:translateY(-8px) rotate(8deg)}100%{transform:translateY(-25px);opacity:0}}
@keyframes farm-tool-work{0%,100%{opacity:0;transform:translateY(-7px) rotate(8deg)}25%,65%{opacity:1;transform:translateY(5px) rotate(-15deg)}}
@keyframes farm-action-drop{0%{transform:translateY(-6px);opacity:0}20%{opacity:1}100%{transform:translate(-12px,27px) scale(.5);opacity:0}}
@keyframes farm-action-earth{0%{transform:translateY(15px);opacity:0}30%{opacity:1}100%{transform:translate(calc((var(--i) - 4)*8px),-15px) rotate(90deg);opacity:0}}
@keyframes farm-action-caption{0%{opacity:0;transform:translate(-50%,6px)}20%,70%{opacity:1}100%{opacity:0;transform:translate(-50%,-9px)}}
@media(prefers-reduced-motion:reduce){.farm-action-effect>img,.farm-action-effect>i{display:none}.farm-action-effect>span{animation:none}}
</style>
