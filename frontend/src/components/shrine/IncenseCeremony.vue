<template>
  <div
    class="ceremony"
    :data-ceremony="phase"
    :style="{ '--dissolve': `${dissolveMs}ms` }"
    aria-hidden="true"
  >
    <video
      v-release-video
      :src="movies[guardian]"
      autoplay
      muted
      playsinline
      disablepictureinpicture
      @playing="start"
      @ended="hold"
      @error="finish"
    />
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import type { Guardian } from '@/api/cyberShrine'
import gpt from '@/assets/cyber-shrine/gpt-rite.mp4'
import claude from '@/assets/cyber-shrine/claude-rite.mp4'
import gemini from '@/assets/cyber-shrine/gemini-rite.mp4'
import deepseek from '@/assets/cyber-shrine/deepseek-rite.mp4'
import { vReleaseVideo } from './releaseVideo'

defineProps<{ guardian: Guardian }>()
const emit = defineEmits<{ returning: []; settled: [] }>()
const movies = { gpt, claude, gemini, deepseek }
const phase = ref<'loading' | 'playing' | 'holding' | 'returning'>('loading')
const stallMs = 8_000
const holdMs = 1_000
const dissolveMs = 1_200
let timeout: ReturnType<typeof setTimeout> | undefined

function start() {
  if (timeout === undefined || phase.value !== 'loading') return
  phase.value = 'playing'
  // Give a slow first load the full playback window. Resuming after a stall
  // must not restart the poem or keep postponing the receipt.
  clearTimeout(timeout)
  timeout = setTimeout(finish, stallMs)
}

// The video element retains the last rendered frame until the dissolve ends.
function hold() {
  if (timeout === undefined || phase.value !== 'playing') return
  clearTimeout(timeout)
  phase.value = 'holding'
  timeout = setTimeout(() => {
    phase.value = 'returning'
    emit('returning')
    timeout = setTimeout(finish, dissolveMs)
  }, holdMs)
}

// Ignore late events from a previous guardian after a switch.
function cancel() {
  clearTimeout(timeout)
  timeout = undefined
}

function finish() {
  if (timeout === undefined) return
  cancel()
  emit('settled')
}

// A blocked or stalled movie must never hide an already issued receipt.
onMounted(() => {
  timeout = setTimeout(finish, stallMs)
})
onBeforeUnmount(cancel)
</script>

<style scoped>
.ceremony {
  position: absolute;
  inset: 0;
  display: grid;
  place-items: center;
  place-content: center;
  container-type: size;
  pointer-events: none;
  background: radial-gradient(ellipse, var(--chamber), #070d12);
}
.ceremony[data-ceremony='loading'],
.ceremony[data-ceremony='returning'] {
  opacity: 0;
}
@media (prefers-reduced-motion: no-preference) {
  .ceremony {
    transition: opacity 440ms ease;
  }
  .ceremony[data-ceremony='returning'] {
    transition: opacity var(--dissolve) ease-in-out;
  }
  .ceremony[data-ceremony='returning'] video {
    animation: incense-haze var(--dissolve) ease-in-out both;
  }
  .ceremony:is([data-ceremony='holding'], [data-ceremony='returning'])::after {
    content: '';
    position: absolute;
    inset: 0;
    background:
      radial-gradient(ellipse 24% 38% at 52% 46%, #ffe6a4, transparent),
      radial-gradient(ellipse 64% 36% at 50% 56%, var(--tint), transparent);
    mix-blend-mode: screen;
    animation: rising-light 2s ease-in-out both;
  }
}
@keyframes rising-light {
  from {
    opacity: 0;
    transform: translateY(15%) scale(0.65);
  }
  70% {
    opacity: 0.32;
  }
  to {
    opacity: 0;
    transform: translateY(-20%) scale(1.6);
  }
}
@keyframes incense-haze {
  40% {
    opacity: 0.52;
    filter: blur(4px);
  }
  85%,
  to {
    opacity: 0;
    transform: scale(1.045);
    filter: blur(9px);
  }
}
.ceremony video {
  /* Fill the portrait, keeping the ritual within the centre 90% on wide phones. */
  width: clamp(114.2857cqh, 100cqw, 125cqh);
  max-width: 110cqw;
  aspect-ratio: 8 / 7;
  mask-image: radial-gradient(ellipse 68% 73%, black 72%, transparent 105%);
}
/* Wide phone layouts leave space beside the movie. Blend into the chamber
   rather than enlarging the film and cutting off the censer or flame. */
@container (min-aspect-ratio: 5 / 4) {
  .ceremony video {
    mask-image: linear-gradient(90deg, transparent, black 14% 86%, transparent);
  }
}
</style>
