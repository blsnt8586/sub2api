<template>
  <div class="gallery">
    <img class="art" :src="poster" :alt="t(`shrine.${guardian}.name`)" />
    <video
      v-if="!reduced && visibility === 'visible' && failed !== guardian"
      :key="guardian"
      autoplay
      class="art"
      :src="loops[guardian]"
      :poster="poster"
      aria-hidden="true"
      muted
      loop
      playsinline
      disablepictureinpicture
      @error="failed = guardian"
    />
    <div class="shade" aria-hidden="true" />
    <div v-if="lit && !reduced" :key="reveal" class="embers" aria-hidden="true">
      <i v-for="n in 7" :key="n" :style="{ '--i': n }" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useDocumentVisibility, useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { Guardian } from '@/api/cyberShrine'
import gpt from '@/assets/cyber-shrine/gpt-loop.mp4'
import claude from '@/assets/cyber-shrine/claude-loop.mp4'
import gemini from '@/assets/cyber-shrine/gemini-loop.mp4'
import deepseek from '@/assets/cyber-shrine/deepseek-loop.mp4'

defineProps<{ guardian: Guardian; poster: string; lit: boolean; reveal: number }>()
const { t } = useI18n()
const loops = { gpt, claude, gemini, deepseek }
const failed = ref<Guardian>()
const visibility = useDocumentVisibility()
const reduced = useMediaQuery('(prefers-reduced-motion: reduce)')
</script>

<style scoped>
.gallery {
  position: relative;
  isolation: isolate;
  background: #162321;
  overflow: hidden;
  min-width: 0;
  min-height: 0;
}
.art,
.shade,
.embers {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}
.art {
  object-fit: cover;
  object-position: 52% 38%;
}
.shade {
  pointer-events: none;
  background:
    linear-gradient(90deg, transparent 75%, #152120),
    linear-gradient(0deg, #11202036, transparent 22%);
}
.embers {
  pointer-events: none;
}
.embers i {
  position: absolute;
  bottom: 0;
  left: calc(6% + var(--i) * 10%);
  width: 3px;
  height: 4px;
  border-radius: 50%;
  opacity: 0;
  background: #ffe1a6;
  box-shadow: 0 0 9px #efb577;
  animation: drift 3.6s ease-out 2;
  animation-delay: calc(var(--i) * -0.37s);
}
@keyframes drift {
  22% {
    opacity: 0.9;
  }
  100% {
    opacity: 0;
    transform: translate(-18px, -125px);
  }
}
@media (max-width: 640px) {
  .shade {
    background: linear-gradient(0deg, #152120, transparent 17%);
  }
}
</style>
