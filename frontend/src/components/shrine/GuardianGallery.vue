<template>
  <div class="gallery" :data-guardian="guardian">
    <div :key="guardian" class="portrait">
      <img class="art" :src="film.poster" alt="" />
      <video
        v-if="showPortraitVideo"
        ref="portrait"
        class="art"
        :src="film.src"
        :poster="film.poster"
        aria-hidden="true"
        autoplay
        muted
        loop
        playsinline
        disablepictureinpicture
        @error="onPortraitError"
      />
      <canvas v-if="showPortraitVideo && !playing" ref="lights" class="art lights" aria-hidden="true" />
    </div>
    <div class="shade" aria-hidden="true" />
    <h2 v-show="!playing" class="portrait-name">{{ t(`shrine.${guardian}.name`) }}</h2>
    <IncenseCeremony
      v-if="playing && motion"
      :key="guardian"
      :guardian="guardian"
      @settled="emit('settled')"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useDocumentVisibility, useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import type { Guardian } from '@/api/cyberShrine'
import gpt from '@/assets/cyber-shrine/gpt-wangshu-loop.mp4'
import gptPoster from '@/assets/cyber-shrine/gpt-wangshu-poster.webp'
import claude from '@/assets/cyber-shrine/claude-yingtang-loop.mp4'
import claudePoster from '@/assets/cyber-shrine/claude-yingtang-poster.webp'
import gemini from '@/assets/cyber-shrine/gemini-xinglan-loop.mp4'
import geminiPoster from '@/assets/cyber-shrine/gemini-xinglan-poster.webp'
import deepseek from '@/assets/cyber-shrine/deepseek-tinglan-loop.mp4'
import deepseekPoster from '@/assets/cyber-shrine/deepseek-tinglan-poster.webp'
import IncenseCeremony from './IncenseCeremony.vue'
import { illuminatePortrait } from './portraitLights'

const props = defineProps<{ guardian: Guardian; playing: boolean }>()
const emit = defineEmits<{ settled: [] }>()
const { t } = useI18n()
const films = {
  gpt: { src: gpt, poster: gptPoster },
  claude: { src: claude, poster: claudePoster },
  gemini: { src: gemini, poster: geminiPoster },
  deepseek: { src: deepseek, poster: deepseekPoster },
}
const film = computed(() => films[props.guardian])
const failed = reactive<Partial<Record<Guardian, boolean>>>({})
const visibility = useDocumentVisibility()
const reduced = useMediaQuery('(prefers-reduced-motion: reduce)')
const motion = computed(() => !reduced.value && visibility.value === 'visible')
const showPortraitVideo = computed(() => motion.value && !failed[props.guardian])

const portrait = ref<HTMLVideoElement>()
const lights = ref<HTMLCanvasElement>()

function onPortraitError(event: Event) {
  if (event.currentTarget === portrait.value) failed[props.guardian] = true
}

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
    if (playing && !enabled) emit('settled')
  },
  { immediate: true },
)
</script>

<style scoped src="./gallery.css"></style>
