<template>
  <div class="gallery" :data-guardian="guardian">
    <div class="portrait">
      <img
        :key="guardian"
        ref="poster"
        class="art poster"
        :class="{ ready: posterState === 'ready' }"
        :src="film.poster"
        alt=""
        fetchpriority="high"
        decoding="async"
        @load="onPoster"
        @error="onPoster"
      />
      <img v-if="motion" class="art underlay" :src="film.preview" alt="" />
      <video
        v-if="showVideo"
        v-release-video
        ref="portrait"
        class="art"
        :class="{ ready: started }"
        :src="film.src"
        :poster="posterState === 'ready' ? film.poster : undefined"
        aria-hidden="true"
        autoplay
        muted
        loop
        playsinline
        disablepictureinpicture
        @playing="onPortraitPlaying"
        @error="onPortraitError"
      />
      <canvas
        v-if="outgoing || frozen || (started && !playing)"
        ref="lights"
        class="art"
        :class="{ lights: !frozen && !outgoing, outgoing: !!outgoing }"
        :data-crop="outgoing"
        aria-hidden="true"
      />
    </div>
    <div class="shade" aria-hidden="true" />
    <h2 v-show="!playing" :key="guardian" class="portrait-name">{{ t(`shrine.${guardian}.name`) }}</h2>
    <IncenseCeremony
      v-if="playing && motion"
      :guardian="guardian"
      @returning="returning = true"
      @settled="emit('settled')"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useDocumentVisibility, useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { Guardian } from '@/api/cyberShrine'
import gpt from '@/assets/cyber-shrine/gpt-wangshu-loop.mp4'
import gptPoster from '@/assets/cyber-shrine/gpt-wangshu-poster.webp'
import gptPreview from '@/assets/cyber-shrine/gpt-preview.webp'
import claude from '@/assets/cyber-shrine/claude-yingtang-loop.mp4'
import claudePoster from '@/assets/cyber-shrine/claude-yingtang-poster.webp'
import claudePreview from '@/assets/cyber-shrine/claude-preview.webp'
import gemini from '@/assets/cyber-shrine/gemini-xinglan-loop.mp4'
import geminiPoster from '@/assets/cyber-shrine/gemini-xinglan-poster.webp'
import geminiPreview from '@/assets/cyber-shrine/gemini-preview.webp'
import deepseek from '@/assets/cyber-shrine/deepseek-tinglan-loop.mp4'
import deepseekPoster from '@/assets/cyber-shrine/deepseek-tinglan-poster.webp'
import deepseekPreview from '@/assets/cyber-shrine/deepseek-preview.webp'
import IncenseCeremony from './IncenseCeremony.vue'
import { illuminatePortrait } from './portraitLights'
import { vReleaseVideo } from './releaseVideo'

const props = defineProps<{ guardian: Guardian; playing: boolean }>()
const emit = defineEmits<{ settled: [] }>()
const { t } = useI18n()
const films = {
  gpt: { src: gpt, poster: gptPoster, preview: gptPreview },
  claude: { src: claude, poster: claudePoster, preview: claudePreview },
  gemini: { src: gemini, poster: geminiPoster, preview: geminiPreview },
  deepseek: { src: deepseek, poster: deepseekPoster, preview: deepseekPreview },
}
const film = computed(() => films[props.guardian])
// A late load/error from a discarded poster must not start the new movie.
const poster = ref<HTMLImageElement>()
const posterState = ref<'loading' | 'ready' | 'error'>('loading')
function onPoster(event: Event) {
  if (event.currentTarget === poster.value) posterState.value = event.type === 'load' ? 'ready' : 'error'
}

const started = ref(false)
const failed = ref(false)
const visibility = useDocumentVisibility()
const reduced = useMediaQuery('(prefers-reduced-motion: reduce)')
const motion = computed(() => !reduced.value && visibility.value === 'visible')
const returning = ref(false)
const covered = computed(() => props.playing && !returning.value)
const frozen = ref(false)
const outgoing = ref<Guardian>()
const switching = ref(false)
const showVideo = computed(
  () =>
    motion.value &&
    !switching.value &&
    posterState.value !== 'loading' &&
    !failed.value &&
    (!covered.value || started.value),
)

const portrait = ref<HTMLVideoElement>()
const lights = ref<HTMLCanvasElement>()

function onPortraitPlaying(event: Event) {
  if (event.currentTarget === portrait.value) started.value = true
}

function onPortraitError(event: Event) {
  if (event.currentTarget === portrait.value) failed.value = true
}

watch(portrait, () => {
  started.value = false
})

// The light canvas already has the same pixel size and crop as the film.
// Keep one still, never a second decoder or a second stream.
function holdFrame(video: HTMLVideoElement) {
  const canvas = lights.value
  if (!canvas || video.readyState < video.HAVE_CURRENT_DATA) return false
  const ctx = canvas.getContext('2d')
  if (!ctx) return false
  ctx.resetTransform()
  ctx.globalAlpha = 1
  ctx.drawImage(video, 0, 0, canvas.width, canvas.height)
  return true
}

watch(
  () => props.guardian,
  (_, previous, onCleanup) => {
    const video = portrait.value
    outgoing.value = motion.value && video && holdFrame(video) ? previous : undefined
    frozen.value = false
    started.value = false
    failed.value = false
    posterState.value = 'loading'
    switching.value = motion.value
    if (!switching.value) return
    // Show the new artwork immediately. Only start decoding if the selection
    // survives the short dissolve. A first open or reopen has no such delay.
    const timer = setTimeout(() => {
      outgoing.value = undefined
      switching.value = false
    }, 140)
    onCleanup(() => clearTimeout(timer))
  },
)

// A paused video can still download. If it's streaming, reuse the light canvas
// to hold this frame while the ceremony gets the connection to itself.
watch(covered, (hidden) => {
  const video = portrait.value
  if (!hidden) {
    frozen.value = false
    if (video && !switching.value) {
      void video.play().catch(() => {
        if (portrait.value === video && !covered.value) failed.value = true
      })
    }
    return
  }
  if (!video) return
  video.pause()
  if (video.networkState !== video.NETWORK_LOADING) return
  frozen.value = holdFrame(video)
  started.value = false
})

watch(
  [portrait, lights],
  ([video, canvas], _, onCleanup) => {
    if (!video || !canvas) return
    const dispose = illuminatePortrait(props.guardian, video, canvas)
    if (dispose) onCleanup(dispose)
  },
  { flush: 'post' },
)

watch(
  [() => props.playing, motion],
  ([playing, enabled]) => {
    if (!playing) returning.value = false
    if (playing && !enabled) emit('settled')
  },
  { immediate: true },
)
</script>

<style scoped src="./gallery.css"></style>
