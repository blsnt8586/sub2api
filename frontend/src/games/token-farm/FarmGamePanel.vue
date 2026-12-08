<template>
  <div class="farm-panel-backdrop" @pointerdown.self="$emit('close')">
    <section ref="surface" class="farm-game-panel" role="dialog" aria-modal="true" :aria-label="title" tabindex="-1" @keydown="onKey">
      <header class="game-panel-heading">
        <img v-if="portrait" :src="portrait" alt="" width="72" height="72" />
        <div><small>{{ person }}</small><h2>{{ title }}</h2><p v-if="subtitle">{{ subtitle }}</p></div>
        <button class="game-panel-close" aria-label="关闭面板" @click="$emit('close')"><Icon name="x" size="md" /></button>
      </header>
      <div class="game-panel-content"><slot /></div>
    </section>
  </div>
</template>
<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ title: string; person: string; portrait?: string; subtitle?: string }>()
const emit = defineEmits<{ close: [] }>()
const surface = ref<HTMLElement | null>(null)
let previous: HTMLElement | null = null
function onKey(event: KeyboardEvent) {
  if (event.key === 'Escape') { event.stopPropagation(); emit('close'); return }
  if (event.key !== 'Tab') return
  const controls = [...(surface.value?.querySelectorAll<HTMLElement>('button:not(:disabled),a[href],select,input,[tabindex="0"]') ?? [])].filter(el => el.getClientRects().length)
  const first = controls[0], last = controls.at(-1)
  if (!first || !last) { event.preventDefault(); surface.value?.focus(); return }
  if (event.shiftKey && (document.activeElement === first || document.activeElement === surface.value)) { event.preventDefault(); last.focus() }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus() }
}
onMounted(async () => { previous = document.activeElement as HTMLElement; await nextTick(); surface.value?.querySelector<HTMLButtonElement>('.game-panel-close')?.focus({ preventScroll: true }) })
onBeforeUnmount(() => { if (previous?.isConnected) previous.focus({ preventScroll: true }) })
</script>
<style scoped>
.farm-panel-backdrop{position:absolute;inset:0;z-index:30;display:grid;place-items:center;padding:18px;background:#223b2933;backdrop-filter:blur(3px);pointer-events:auto}
.farm-game-panel{width:min(750px,100%);max-height:100%;min-height:0;display:flex;flex-direction:column;background:#fffcf1;border:1px solid #fff8dc;border-radius:23px;box-shadow:0 18px 70px #233a3040;color:#3d573c;outline:none;overflow:hidden}
.game-panel-heading{display:flex;align-items:center;gap:14px;padding:16px 20px;border-bottom:1px solid #e8e6d4;background:linear-gradient(120deg,#f1f1de,#fff9ed)}.game-panel-heading>img{flex:none;width:68px;height:68px;border:3px solid #fff9e9;border-radius:20px;object-fit:cover;object-position:center top;box-shadow:0 2px 9px #54653816}.game-panel-heading>div{flex:1;min-width:0}.game-panel-heading small{font-size:11px;color:#919775;letter-spacing:.08em}.game-panel-heading h2{font-size:21px;font-weight:600;margin:2px 0 0}.game-panel-heading p{font-size:12px;color:#899374;margin:4px 0 0}.game-panel-close{display:grid;place-items:center;flex:none;width:42px;height:42px;border:1px solid #e1e4c9;background:#eef0dd;border-radius:13px;color:#6f805d;cursor:pointer}.game-panel-close:focus-visible{outline:3px solid #b88c46;outline-offset:3px}.game-panel-content{min-height:0;overflow-y:auto;overscroll-behavior:contain;scrollbar-width:none;padding:0 20px 20px}.game-panel-content::-webkit-scrollbar{display:none}
@media(max-width:650px){.farm-panel-backdrop{padding:8px}.farm-game-panel{border-radius:18px}.game-panel-heading{padding:12px;gap:10px}.game-panel-heading>img{width:48px;height:48px;border-radius:14px}.game-panel-heading h2{font-size:17px}.game-panel-heading p{font-size:10px}.game-panel-content{padding:0 12px 14px}}
</style>
