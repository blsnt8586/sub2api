<template>
  <div v-if="open" class="shrine" :data-guardian="selected" :aria-busy="!status && !failed">
    <div class="guardian-shelf" role="group" :aria-label="t('shrine.collection')">
      <button
        v-for="(brand, id) in guardians"
        :key="id"
        type="button"
        class="guardian-card"
        :aria-pressed="!!status && selected === id"
        :data-guardian="id"
        :disabled="!!working || locked || !status || failed"
        :data-locked="locked && selected !== id"
        :title="locked && selected !== id ? t('shrine.locked') : undefined"
        @click="choice = id"
      >
        <img :src="thumbnails[id]" alt="" width="52" height="52" />
        <span
          ><strong>{{ brand }}</strong
          ><small>{{ t(`shrine.${id}.wish`) }}</small></span
        >
        <Icon v-if="locked && selected !== id" class="lock-mark" name="lock" size="xs" aria-hidden="true" />
        <span v-else-if="status && selected === id" class="selected-mark" aria-hidden="true" />
      </button>
    </div>
    <section class="altar" :aria-label="t(`shrine.${selected}.name`)">
      <!-- The daily receipt may select a different guardian. Don't start a speculative GPT stream. -->
      <GuardianGallery v-if="status || failed" :guardian="selected" :playing="playing" @settled="stop" />
      <div v-else class="gallery pending" aria-hidden="true" />
      <div class="ritual-stack">
        <!-- All four text panels participate in sizing; only the selected panel is interactive. -->
        <div
          v-for="{ id, card } in panels"
          :key="id"
          class="ritual"
          :inert="id !== selected"
          :aria-hidden="id !== selected"
        >
          <div class="ritual-copy" :data-received="!!card && selected === id && !playing" aria-live="polite">
            <div
              v-if="(status || failed) && (!locked || selected === id)"
              class="inscription"
              :class="{ settled: locked && !playing && !failed }"
            >
              <template v-if="playing">
                <h3>{{ t(`shrine.${id}.rite`) }}</h3>
                <p class="saying invocation">
                  <span>{{ t(`shrine.${id}.kindled`) }}</span>
                  <span>{{ t(`shrine.${id}.closing`) }}</span>
                </p>
              </template>
              <template v-else-if="!card">
                <h3>{{ t('shrine.fortune') }}</h3>
                <img class="sealed-scroll" src="@/assets/cyber-shrine/sealed-scroll.svg" alt="" />
                <p v-if="status && needsRecharge && !failed" class="awaiting unlock">
                  <Icon name="lock" size="sm" aria-hidden="true" />
                  {{ t('shrine.unlock', { amount: money(status.unlock_recharge_usd) }) }}
                </p>
                <p v-else-if="status && !failed" class="awaiting">{{ t('shrine.sealed') }}</p>
              </template>
              <template v-else-if="card.seal">
                <div class="fortune-heading">
                  <h3>{{ t(`shrine.${id}.category`) }}</h3>
                  <strong class="seal" :lang="card.source ? 'zh' : undefined">{{ card.seal }}</strong>
                </div>
                <p
                  class="saying verse"
                  :class="{ 'short-lines': card.source && hasShortLines(card.text) }"
                  :lang="card.source ? 'zh' : undefined"
                >
                  {{ card.text }}
                </p>
                <cite v-if="card.source" class="source" lang="zh">{{ card.source }}</cite>
              </template>
              <template v-else>
                <h3>{{ t('shrine.fortune') }}</h3>
                <p class="saying">{{ card.text }}</p>
              </template>
              <span v-if="!playing && shownReceipt?.guardian === id" class="credited">
                <i18n-t keypath="shrine.received" tag="span" scope="global">
                  <template #amount
                    ><strong>{{ money(shownReceipt.amount_usd) }}</strong></template
                  >
                </i18n-t>
              </span>
              <div class="ritual-action">
                <div v-if="playing" class="ritual-note" role="status">
                  <Icon name="incense" size="sm" />{{ t('shrine.lighting') }}
                </div>
                <template v-else-if="failed">
                  <p role="alert">{{ t('shrine.error') }}</p>
                  <button type="button" @click="loadStatus()">{{ t('shrine.retry') }}</button>
                </template>
                <template v-else-if="needsRecharge && status">
                  <button v-if="onlineRecharge || !auth.isSimpleMode" type="button" class="recharge" @click="emit('recharge')">
                    <Icon :name="onlineRecharge ? 'creditCard' : 'gift'" size="sm" />
                    {{ t(onlineRecharge ? 'shrine.topUp' : 'shrine.redeem') }}
                  </button>
                  <small v-if="status.recharge_remaining_usd < status.unlock_recharge_usd">
                    {{ t('shrine.rechargeRemaining', { amount: money(status.recharge_remaining_usd) }) }}
                  </small>
                </template>
                <template v-else>
                  <button
                    v-if="!locked"
                    type="button"
                    class="offer"
                    :disabled="!!working || !status || (status.monthly_cap_reached && !practice)"
                    @click="offer"
                  >
                    <Icon name="incense" size="sm" />{{ actionLabel }}
                  </button>
                  <small v-if="actionHint">{{ actionHint }}</small>
                </template>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import GuardianGallery from '@/components/shrine/GuardianGallery.vue'
import Icon from '@/components/icons/Icon.vue'
import { getShrineStatus, guardians, lightIncense, type Guardian, type ShrineStatus } from '@/api/cyberShrine'
import gptThumb from '@/assets/cyber-shrine/gpt-thumb.webp'
import claudeThumb from '@/assets/cyber-shrine/claude-thumb.webp'
import geminiThumb from '@/assets/cyber-shrine/gemini-thumb.webp'
import deepseekThumb from '@/assets/cyber-shrine/deepseek-thumb.webp'
import { useAuthStore } from '@/stores/auth'
import { dailyVerseId, nextPracticeVerseId } from './anthology'
import { useShrineVerse } from './useShrineVerse'

const props = defineProps<{
  open: boolean
  initialStatus?: Promise<ShrineStatus | null>
  onlineRecharge?: boolean
}>()
const emit = defineEmits<{ recharge: [] }>()
const { t } = useI18n()
const auth = useAuthStore()
const choice = ref<Guardian>('gpt')
const status = ref<ShrineStatus | null>(null)
const working = ref<'load' | 'offer' | null>(null)
const failed = ref(false)
const reduced = useMediaQuery('(prefers-reduced-motion: reduce)')
const playing = ref(false)

function stop() {
  playing.value = false
}

const receipt = computed(() => status.value?.offering)
// Only the first eligible offering is a real credit. Further administrator
// rituals cycle through local poems without calling the ledger endpoint.
const locked = computed(() => !!receipt.value && !auth.isAdmin)
const needsRecharge = computed(() => status.value?.unlocked === false && !receipt.value && !auth.isAdmin)
const practice = computed(
  () => auth.isAdmin && !!status.value && (!status.value.unlocked || !!receipt.value || status.value.monthly_cap_reached),
)
const selected = computed(() => (locked.value && receipt.value ? receipt.value.guardian : choice.value))
const practiceCards = ref<Partial<Record<Guardian, number>>>({})
const practiceCard = computed(() => (practice.value ? practiceCards.value[selected.value] : undefined))
const shownReceipt = computed(() =>
  practiceCard.value === undefined && receipt.value?.guardian === selected.value ? receipt.value : null,
)
const fortune = computed(() => {
  if (practiceCard.value !== undefined) return practiceCard.value
  if (shownReceipt.value) return shownReceipt.value.fortune
  if (receipt.value) return null
  if (!status.value?.unlocked || !status.value.monthly_cap_reached) return null
  if (status.value.read_only_fortune !== undefined) return status.value.read_only_fortune
  // Compatibility with servers predating read_only_fortune.
  const day = Date.parse(`${status.value.day}T00:00:00Z`) / 86_400_000
  return dailyVerseId(day, auth.user?.id ?? 0)
})
const verseFor = useShrineVerse()
const panels = computed(() =>
  (Object.keys(guardians) as Guardian[]).map((id) => ({
    id,
    card: fortune.value === null ? null : verseFor(id, fortune.value),
  })),
)
const actionLabel = computed(() => {
  if (!status.value) return t('shrine.loading')
  if (practice.value) return t('shrine.light')
  if (status.value.monthly_cap_reached) {
    return t(status.value.monthly_cap_usd ? 'shrine.monthlyExhausted' : 'shrine.paused')
  }
  return t(working.value === 'offer' ? 'shrine.lighting' : 'shrine.light')
})
const actionHint = computed(() => {
  if (!status.value) return ''
  if (practice.value) return t('shrine.practiceHint')
  if (receipt.value) return `${t('shrine.tomorrow')} · ${t('shrine.reset')}`
  if (!status.value.monthly_cap_usd) return t('shrine.pausedHint')
  return status.value.monthly_cap_reached ? t('shrine.monthlyComeBack') : ''
})
const money = (amount: number) => `$${amount.toFixed(2)}`
const hasShortLines = (text: string) => text.split('\n').every((line) => line.length <= 9)
const thumbnails = {
  gpt: gptThumb,
  claude: claudeThumb,
  gemini: geminiThumb,
  deepseek: deepseekThumb,
}
let resetTimer: ReturnType<typeof setTimeout> | undefined
let active = true

function display(next: ShrineStatus) {
  if (!active) return
  const newDay = next.day !== status.value?.day
  if (newDay) {
    stop()
    practiceCards.value = {}
  }
  if (next.offering && (newDay || !receipt.value)) choice.value = next.offering.guardian
  status.value = next
  clearTimeout(resetTimer)
  if (props.open)
    resetTimer = setTimeout(loadStatus, Math.max(1_000, Date.parse(next.next_reset) - Date.now() + 300))
}

async function loadStatus(pending?: Promise<ShrineStatus | null>) {
  if (working.value) return
  working.value = 'load'
  failed.value = false
  try {
    const next = await (pending ?? getShrineStatus())
    if (next) display(next)
    else failed.value = true
  } catch {
    failed.value = true
  } finally {
    working.value = null
  }
}

async function offer() {
  if (!status.value || working.value || playing.value || failed.value) return
  if (practice.value) {
    practiceCards.value[selected.value] = nextPracticeVerseId(fortune.value)
    playing.value = !reduced.value
    return
  }
  if (!status.value.unlocked || receipt.value || status.value.monthly_cap_reached) return
  working.value = 'offer'
  playing.value = !reduced.value
  try {
    const next = await lightIncense(selected.value, status.value.day)
    display(next)
    if (!next.offering) stop()
    void auth.refreshUser().catch(() => {})
  } catch {
    // The POST may already have committed. Read the receipt before offering another attempt.
    try {
      const previousDay = status.value.day
      const confirmed = await getShrineStatus()
      display(confirmed)
      failed.value = confirmed.unlocked && !confirmed.offering && !confirmed.monthly_cap_reached && confirmed.day === previousDay
      if (!confirmed.offering) stop()
      else void auth.refreshUser().catch(() => {})
    } catch {
      stop()
      failed.value = true
    }
  } finally {
    working.value = null
  }
}

function onVisible() {
  if (props.open && !document.hidden) void loadStatus()
}
if (props.open) void loadStatus(props.initialStatus)
watch(
  () => props.open,
  (open) => {
    if (open) void loadStatus()
    else {
      clearTimeout(resetTimer)
      stop()
    }
  },
)
watch(selected, stop)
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
