<template>
  <div v-if="open" class="shrine" :data-guardian="selected">
    <div class="guardian-shelf" role="group" :aria-label="t('shrine.collection')">
      <button
        v-for="(brand, id) in guardians"
        :key="id"
        type="button"
        class="guardian-card"
        :aria-pressed="selected === id"
        :disabled="working === 'offer'"
        @click="selected = id"
      >
        <img :src="thumbnails[id]" alt="" width="52" height="52" />
        <span
          ><strong>{{ brand }}</strong
          ><small>{{ t(`shrine.${id}.wish`) }}</small></span
        >
        <Icon v-if="selected === id" class="selected-mark" name="check" size="xs" />
      </button>
    </div>
    <section class="altar" :aria-label="t(`shrine.${selected}.name`)">
      <GuardianGallery
        :guardian="selected"
        :poster="portraits[selected]"
        :lit="isRecipient || working === 'offer'"
        :reveal="reveal"
      />
      <div class="ritual-stack">
        <!-- All four text panels participate in sizing; only the selected panel is interactive. -->
        <div
          v-for="(brand, id) in guardians"
          :key="id"
          class="ritual"
          :inert="id !== selected"
          :aria-hidden="id !== selected"
        >
          <div class="ritual-heading">
            <span class="divinity-brand">{{ brand }}</span>
            <span class="ritual-state" v-if="status"
              ><i></i>{{ t(receipt ? 'shrine.done' : status.weekly_cap_usd === 0 ? 'shrine.paused' : status.weekly_cap_reached ? 'shrine.weeklyExhausted' : 'shrine.ready') }}</span
            >
          </div>
          <h2>{{ t(`shrine.${id}.name`) }}</h2>
          <div class="ritual-copy" aria-live="polite">
            <template v-if="receipt && receipt.guardian === id">
              <h3>{{ t('shrine.fortune') }}</h3>
              <p class="saying">{{ t(`shrine.${id}.fortunes.f${receipt.fortune}`) }}</p>
              <span class="credited"
                ><Icon name="check" size="sm" />{{
                  t('shrine.received', { amount: money(receipt.amount_usd) })
                }}</span
              >
            </template>
            <template v-else>
              <h3>{{ t(`shrine.${id}.wish`) }}</h3>
              <p class="saying">{{ t(`shrine.${id}.voice`) }}</p>
            </template>
          </div>
          <div class="ritual-action">
            <p v-if="failed" role="alert">{{ t('shrine.error') }}</p>
            <button v-if="failed" type="button" @click="loadStatus">{{ t('shrine.retry') }}</button>
            <button
              v-else-if="receipt && receipt.guardian !== id"
              type="button"
              @click="selected = receipt.guardian"
            >
              {{ t('shrine.other', { name: t(`shrine.${receipt.guardian}.name`) })
              }}<Icon name="arrowRight" size="sm" />
            </button>
            <button
              v-else
              type="button"
              :disabled="!!working || !!receipt || !status || status.weekly_cap_reached"
              @click="offer"
            >
              <Icon :name="receipt ? 'check' : 'incense'" size="sm" />
              {{
                t(
                  receipt
                    ? 'shrine.tomorrow'
                    : status?.weekly_cap_usd === 0
                      ? 'shrine.paused'
                    : status?.weekly_cap_reached
                      ? 'shrine.weeklyExhausted'
                    : working === 'offer'
                      ? 'shrine.lighting'
                      : !status
                        ? 'shrine.loading'
                        : 'shrine.light',
                )
              }}
            </button>
            <small v-if="status">{{
              receipt ? t('shrine.reset') : status.weekly_cap_usd === 0 ? t('shrine.pausedHint') : status.weekly_cap_reached ? t('shrine.weeklyComeBack') : t('shrine.rule', rewardRange)
            }}</small>
            <small v-if="status" class="weekly-budget" role="status">{{
              t('shrine.weeklyProgress', { earned: money(status.weekly_earned_usd), cap: money(status.weekly_cap_usd) })
            }}</small>
            <small v-if="status">{{ t('shrine.weeklyHint') }}</small>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import GuardianGallery from '@/components/shrine/GuardianGallery.vue'
import Icon from '@/components/icons/Icon.vue'
import {
  getShrineStatus,
  guardians,
  lightIncense,
  type Guardian,
  type ShrineStatus,
} from '@/api/cyberShrine'
import gptPortrait from '@/assets/cyber-shrine/gpt.webp'
import claudePortrait from '@/assets/cyber-shrine/claude.webp'
import geminiPortrait from '@/assets/cyber-shrine/gemini.webp'
import deepseekPortrait from '@/assets/cyber-shrine/deepseek.webp'
import gptThumb from '@/assets/cyber-shrine/gpt-thumb.webp'
import claudeThumb from '@/assets/cyber-shrine/claude-thumb.webp'
import geminiThumb from '@/assets/cyber-shrine/gemini-thumb.webp'
import deepseekThumb from '@/assets/cyber-shrine/deepseek-thumb.webp'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{ open: boolean }>()
const { t } = useI18n()
const auth = useAuthStore()
const selected = ref<Guardian>('gpt')
const status = ref<ShrineStatus | null>(null)
const working = ref<'load' | 'offer' | null>(null)
const failed = ref(false)
const reveal = ref(0)
const receipt = computed(() => status.value?.offering)
const isRecipient = computed(() => receipt.value?.guardian === selected.value)
const money = (amount: number) => `$${amount.toFixed(2)}`
const rewardRange = computed(() => {
  const max = Math.min(status.value?.max_usd ?? 0, status.value?.weekly_remaining_usd ?? 0)
  return { min: money(Math.min(status.value?.min_usd ?? 0, max)), max: money(max) }
})
const thumbnails = {
  gpt: gptThumb,
  claude: claudeThumb,
  gemini: geminiThumb,
  deepseek: deepseekThumb,
}
const portraits = {
  gpt: gptPortrait,
  claude: claudePortrait,
  gemini: geminiPortrait,
  deepseek: deepseekPortrait,
}
let resetTimer: ReturnType<typeof setTimeout> | undefined
let active = true

function display(next: ShrineStatus) {
  if (!active) return
  if (next.offering && (next.day !== status.value?.day || !receipt.value))
    selected.value = next.offering.guardian
  status.value = next
  clearTimeout(resetTimer)
  if (props.open)
    resetTimer = setTimeout(
      loadStatus,
      Math.max(1_000, Date.parse(next.next_reset) - Date.now() + 300),
    )
}

async function loadStatus() {
  if (working.value) return
  working.value = 'load'
  failed.value = false
  try {
    display(await getShrineStatus())
  } catch {
    failed.value = true
  } finally {
    working.value = null
  }
}

async function offer() {
  if (!status.value || receipt.value || working.value || failed.value || status.value.weekly_cap_reached) return
  working.value = 'offer'
  try {
    display(await lightIncense(selected.value, status.value.day))
    if (receipt.value) reveal.value++
    void auth.refreshUser().catch(() => {})
  } catch {
    // The POST may already have committed. Read the receipt before offering another attempt.
    try {
      const previousDay = status.value.day
      const confirmed = await getShrineStatus()
      display(confirmed)
      failed.value = !confirmed.offering && !confirmed.weekly_cap_reached && confirmed.day === previousDay
      if (confirmed.offering) {
        reveal.value++
        void auth.refreshUser().catch(() => {})
      }
    } catch {
      failed.value = true
    }
  } finally {
    working.value = null
  }
}

function onVisible() {
  if (props.open && !document.hidden) void loadStatus()
}
watch(
  () => props.open,
  (open) => {
    if (open) void loadStatus()
    else clearTimeout(resetTimer)
  },
  { immediate: true },
)
onMounted(() => {
  document.addEventListener('visibilitychange', onVisible)
})
onBeforeUnmount(() => {
  active = false
  clearTimeout(resetTimer)
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<style scoped src="./ritual.css"></style>
