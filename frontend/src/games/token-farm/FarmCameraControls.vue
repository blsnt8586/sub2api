<template>
  <div class="three-controls" role="group" aria-label="场景视角">
    <div class="camera-modes" role="group" aria-label="拖动方式">
      <button :aria-pressed="navigation === 'move'" aria-label="拖动平移地图" :disabled="disabled" @click="$emit('navigation', 'move')">平移</button>
      <button :aria-pressed="navigation === 'rotate'" aria-label="拖动旋转视角" :disabled="disabled" @click="$emit('navigation', 'rotate')">旋转</button>
    </div>
    <button class="camera-zoom" aria-label="拉远视角" title="拉远视角" :disabled="disabled" @click="$emit('zoom', -.15)">−</button>
    <button class="camera-zoom" aria-label="拉近视角" title="拉近视角" :disabled="disabled" @click="$emit('zoom', .15)">＋</button>
    <button aria-label="重置农场视角" :disabled="disabled" @click="$emit('reset')">复位</button>
  </div>
</template>

<script setup lang="ts">
defineProps<{ navigation: 'move' | 'rotate'; disabled?: boolean }>()
defineEmits<{
  navigation: [mode: 'move' | 'rotate']
  zoom: [delta: number]
  reset: []
}>()
</script>

<style scoped>
.three-controls {
  position: absolute; top: 12px; right: 12px; z-index: 10;
  display: flex; align-items: center; padding: 4px; gap: 2px;
  border: 1px solid #d9dfca; border-radius: 12px; background: #fffdf4f5; color: #49613e;
}
.three-controls button {
  display: inline-flex; align-items: center; justify-content: center; gap: 2px;
  min-width: var(--hud-control-size,36px); min-height: var(--hud-control-size,36px);
  padding: 0 7px; border-radius: 7px; font-size: 12px; font-weight: 600; white-space: nowrap;
}
.three-controls button:hover:not(:disabled) { background: #e9efdf; }
.three-controls button[aria-pressed=true] { color: #fff; background: #55714a; }
.three-controls button:focus-visible { outline: 2px solid #966a32; outline-offset: 1px; }
.three-controls button:disabled { opacity: .45; cursor: default; }
.camera-modes { display: flex; background: #edf0e3; border-radius: 7px; }
.three-controls .camera-zoom { font-size: 18px; font-weight: 500; }
</style>
