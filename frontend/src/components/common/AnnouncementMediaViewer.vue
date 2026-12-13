<template>
  <div
    ref="panel"
    role="dialog"
    aria-modal="true"
    :aria-label="title"
    class="media-panel"
    @click.stop
    @keydown.esc.stop.prevent="emit('close')"
    @keydown.tab="trapFocus"
  >
    <div class="stage">
      <div v-if="failed" class="failure" role="alert">
        <strong>{{ title }}</strong>
        <span>{{ t('announcements.mediaFailed') }}</span>
        <button type="button" class="action" @click="retry">{{ t('announcements.retryMedia') }}</button>
      </div>
      <img v-else-if="media.type === 'image'" :src="media.src" :alt="title" @error="failed = true" />
      <template v-else>
        <video
          ref="video"
          :src="media.src"
          :aria-label="title"
          autoplay playsinline controls
          @playing="blocked = false"
          @error="failed = true"
        />
        <button v-if="blocked" type="button" class="action play" @click="play">
          <Icon name="play" size="sm" />{{ t('announcements.playMedia') }}
        </button>
      </template>
    </div>
    <div class="actions">
      <button type="button" class="later" @click="emit('close')">
        {{ confirm ? t('announcements.later') : t('common.close') }}
      </button>
      <span v-if="readFailed" role="alert">{{ t('announcements.readFailed') }}</span>
      <button
        v-if="confirm" type="button" class="action" data-testid="announcement-popup-dismiss"
        :disabled="pending" @click="acknowledge"
      >
        <Icon name="check" size="sm" />{{ t('announcements.acknowledge') }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AnnouncementMedia } from '@/utils/announcementMedia'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  media: AnnouncementMedia
  title: string
  confirm?: () => Promise<boolean>
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const panel = ref<HTMLElement>()
const video = ref<HTMLVideoElement>()
const failed = ref(false)
const blocked = ref(false)
const pending = ref(false)
const readFailed = ref(false)
let previous: HTMLElement | null = null

async function play() {
  const player = video.value
  if (!player) return
  try {
    await player.play()
    blocked.value = false
  } catch {
    if (player !== video.value || !player.paused) return
    // Try sound first. If autoplay policy blocks it, continue seamlessly muted;
    // native video controls remain available for opting into audio.
    if (!player.muted) {
      player.muted = true
      try {
        await player.play()
        blocked.value = false
        return
      } catch { /* fall through to the explicit play affordance */ }
    }
    blocked.value = true
  }
}
async function retry() {
  failed.value = false
  blocked.value = false
  await nextTick()
  await play()
}
async function acknowledge() {
  if (pending.value || !props.confirm) return
  pending.value = true
  readFailed.value = false
  try {
    readFailed.value = !await props.confirm()
  } catch {
    readFailed.value = true
  } finally {
    pending.value = false
  }
}
function trapFocus(event: KeyboardEvent) {
  const controls = panel.value?.querySelectorAll<HTMLElement>('video, button:not(:disabled)')
  if (!controls?.length) return
  const first = controls[0]
  const last = controls[controls.length - 1]
  if (document.activeElement === (event.shiftKey ? first : last)) {
    event.preventDefault()
    ;(event.shiftKey ? last : first).focus()
  }
}
onMounted(() => {
  previous = document.activeElement as HTMLElement | null
  panel.value?.querySelector<HTMLButtonElement>('button.later')?.focus({ preventScroll: true })
  if (video.value) {
    video.value.muted = false
    void play()
  }
})
onBeforeUnmount(() => {
  const player = video.value
  if (player) {
    player.pause()
    player.removeAttribute('src')
    player.load()
  }
  previous?.focus({ preventScroll: true })
})
</script>

<style>
/* Both video overlays teleport to body. Skip painting the occluded app until
   teardown removes src, so the original control can receive focus again. */
body:has(> .announcement-cinema > .media-panel video[src]) > #app { visibility: hidden; }
</style>

<style scoped>
.media-panel { width: min(100%, 1080px); color: white; }
.stage { position: relative; display: grid; place-items: center; }
video, img, .failure {
  display: block;
  max-width: 100%;
  max-height: calc(100dvh - 116px);
  border-radius: 16px;
  background: #070b13;
  box-shadow: 0 22px 68px rgb(0 0 0 / 35%);
  object-fit: contain;
}
video { width: 100%; aspect-ratio: 16 / 9; }
.actions { display: flex; align-items: center; gap: 14px; justify-content: center; padding-top: 16px; flex-wrap: wrap; }
.action, .later { display: flex; align-items: center; justify-content: center; gap: 7px; padding: 0 20px; min-height: 44px; border-radius: 24px; font-size: 14px; font-weight: 600; }
.action { color: #101827; background: #fff; }
.action:hover { background: #e0f2fe; }
.action:disabled { opacity: .65; }
.later { color: white; background: rgb(255 255 255 / 10%); border: 1px solid rgb(255 255 255 / 22%); }
.later:hover { background: rgb(255 255 255 / 20%); }
button:focus-visible { outline: 3px solid #7dd3fc; outline-offset: 3px; }
.play { position: absolute; }
.failure { display: flex; flex-direction: column; padding: 32px; align-items: center; gap: 12px; overflow: auto; overflow-wrap: anywhere; }
[role=alert] { font-size: 14px; text-align: center; }
@media(max-width: 640px) { video, img { border-radius: 10px; } }
</style>
