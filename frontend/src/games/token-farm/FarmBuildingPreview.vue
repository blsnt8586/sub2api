<template>
  <section class="building-preview-panel" aria-label="建筑升级" :data-building="id">
    <header>
      <div><small>{{ building.name }} · Lv.{{ owned }}</small><h3>{{ building.stages[owned - 1] }}</h3></div>
      <button class="preview-close" aria-label="关闭建筑升级" @click="$emit('close')"><Icon name="x" size="sm" /></button>
    </header>
    <p class="appearance-caption">{{ stored ? '凉亭已收起 · 在建造中摆回即可看到外观' : `外观预览 · Lv.${stage} ${building.stages[stage - 1]}` }}</p>
    <div class="preview-stages" role="group" aria-label="预览建筑外观">
      <button v-for="(name, index) in building.stages" :key="name" :data-preview-stage="index + 1" :aria-pressed="stage === index + 1" @click="$emit('stage', index + 1)"><span>Lv.{{ index + 1 }}<small v-if="owned === index + 1">已建</small></span><strong>{{ name }}</strong></button>
    </div>
    <p class="stage-feature" aria-live="polite">{{ stage === 1 ? (id === 'gazebo' ? '木柱撑起青瓦亭顶，亭内有一张歇脚长椅。' : '庄园初始外观') : building.features[stage - 2] }}</p>
    <footer v-if="upgrade">
      <div><small>下一阶段 · Lv.{{ owned + 1 }}</small><strong>{{ upgrade.name }}</strong><p>{{ upgrade.feature }}</p></div>
      <button class="building-upgrade" :disabled="disabled || levelFor(farm.xp) < upgrade.level || farm.coins < upgrade.cost" @click="$emit('upgrade')">{{ levelFor(farm.xp) < upgrade.level ? `Lv.${upgrade.level} 可升级` : `${upgrade.cost.toLocaleString()} 金币 · 升级` }}</button>
    </footer>
    <p v-else class="building-finished"><Icon name="check" size="sm" />已完成全部升级</p>
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import { BUILDINGS, nextBuildingUpgrade, levelFor, type Farm, type BuildingId } from './engine'
const props = defineProps<{ id: BuildingId; stage: number; farm: Farm; disabled: boolean }>()
defineEmits<{ stage: [stage: number]; close: []; upgrade: [] }>()
const building = computed(() => BUILDINGS.find(item => item.id === props.id)!)
const owned = computed(() => props.farm.buildings[props.id])
const stored = computed(() => props.id === 'gazebo' && props.farm.layout && !props.farm.layout.some(i => i.kind === 'gazebo'))
const upgrade = computed(() => nextBuildingUpgrade(props.farm, props.id))
</script>
<style scoped>
.building-preview-panel{position:absolute;bottom:16px;left:50%;transform:translateX(-50%);width:min(420px,calc(100% - 28px));box-sizing:border-box;padding:15px 17px;border:1px solid #fff7df;border-radius:18px;background:#fffbedf5;box-shadow:0 8px 28px #34482b30;pointer-events:auto;color:#405b3e}
header{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:12px}header small{font-size:11px;color:#839071}h3{margin:4px 0 0;font-size:17px;font-weight:600}.preview-close{display:grid;place-items:center;width:44px;height:44px;border:0;border-radius:10px;background:#edf0df;color:#536c46;flex:none}
.appearance-caption{margin:0 0 7px;font-size:10px;color:#8c977a}
.preview-stages{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:6px}.preview-stages button{display:grid;gap:6px;min-width:0;min-height:62px;padding:8px;border:1px solid #d8ddc6;border-radius:10px;background:#f2f1df;color:#5a704b;text-align:left}.preview-stages button[aria-pressed=true]{background:#6c8756;border-color:#5d7948;color:#fffbe8}.preview-stages span{font-size:10px;display:flex;justify-content:space-between;gap:3px}.preview-stages small{font-size:9px;font-weight:400}.preview-stages strong{font-size:11px;line-height:1.4;overflow-wrap:anywhere}.stage-feature{min-height:30px;font-size:11px;line-height:1.6;margin:10px 0;color:#788466}
footer{display:flex;align-items:center;justify-content:space-between;gap:12px;padding-top:12px;border-top:1px solid #e0e2ca}footer>div{display:grid;gap:4px}footer small{font-size:10px;color:#92997d}footer strong{font-size:13px}footer p{font-size:10px;line-height:1.6;margin:0;color:#788466}.building-upgrade{flex:none;min-height:44px;border:1px solid #b5c89b;border-radius:10px;background:#6c8756;color:#fffbe8;padding:9px 12px;font-size:11px;font-weight:600}.building-upgrade:disabled{opacity:.5;cursor:default}.building-finished{display:flex;align-items:center;gap:7px;font-size:12px;color:#66844f;margin:8px 0 0}button{cursor:pointer}button:hover{filter:brightness(.97)}button:focus-visible{outline:3px solid #b9833c;outline-offset:3px}
@media(max-width:650px){.building-preview-panel{bottom:10px;width:calc(100% - 20px);padding:12px;border-radius:14px}header{margin-bottom:9px}.preview-stages{gap:5px}.preview-stages button{padding:7px}footer{gap:8px}.building-upgrade{padding:8px;font-size:10px}}

</style>
