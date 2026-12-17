<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      class="shrine-dialog"
      :aria-labelledby="titleId"
      @cancel.prevent="close"
      @click.self="close"
    >
      <div v-if="visited" class="shrine-shell">
        <header class="shrine-heading">
          <span class="seal" aria-hidden="true"><Icon name="incense" size="lg" /></span>
          <div class="heading-copy">
            <h2 :id="titleId">{{ t('shrine.title') }}</h2>
            <p>{{ t('shrine.choose') }}</p>
          </div>
          <label class="auto-open" :title="t('shrine.autoHint')">
            <span>{{ t('shrine.autoOpen') }}</span>
            <input v-model="autoOpen" type="checkbox" role="switch" />
          </label>
          <button type="button" autofocus :aria-label="t('common.close')" @click="close">
            <Icon name="x" size="md" />
          </button>
        </header>
        <Suspense>
          <ShrineRitual
            :open="app.shrineOpen"
            :initial-status="initialStatus"
            :online-recharge="onlineRecharge"
            @recharge="recharge"
          />
          <template #fallback
            ><p class="loading" role="status">{{ t('shrine.loading') }}</p></template
          >
        </Suspense>
      </div>
    </dialog>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, ref, shallowRef, useId, watch } from 'vue'
import { useStorage } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { getShrineStatus, type ShrineStatus } from '@/api/cyberShrine'
import { useAdminComplianceStore, useAnnouncementStore, useAppStore, useOnboardingStore } from '@/stores'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ userId: number }>()
const ShrineRitual = defineAsyncComponent(() => import('./ShrineRitual.vue'))
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const app = useAppStore()
const announcements = useAnnouncementStore()
const compliance = useAdminComplianceStore()
const onboarding = useOnboardingStore()
const dialog = ref<HTMLDialogElement>()
const titleId = useId()
const visited = ref(false)
const initialStatus = shallowRef<Promise<ShrineStatus | null>>()
const autoOpen = useStorage(`sub2api:shrine:auto-open:${props.userId}`, true, undefined, {
  writeDefaults: false,
})
const lastShownDay = useStorage(`sub2api:shrine:last-shown:${props.userId}`, '', undefined, {
  writeDefaults: false,
  flush: 'sync',
})
// Match the shrine's Beijing midnight regardless of the browser's time zone.
const beijingDay = () => new Date(Date.now() + 8 * 3_600_000).toISOString().slice(0, 10)

// Mounted once per signed-in account, including on the public landing page. Do not
// interrupt authentication, consent, payment pages or embedded views.
const eligible = computed(
  () =>
    (route.meta.requiresAuth === true || route.path === '/home' || route.path === '/model-plaza') &&
    !route.path.startsWith('/oauth/') &&
    !route.path.startsWith('/payment/') &&
    route.query.embedded !== '1' &&
    window.self === window.top,
)
const busy = computed(
  () =>
    compliance.loading ||
    compliance.shouldShow ||
    announcements.loading ||
    !!announcements.currentPopup ||
    !!onboarding.getDriverInstance(),
)

watch(
  [eligible, busy, () => route.path, lastShownDay],
  ([canOpen, blocked], _, onCleanup) => {
    if (!canOpen || blocked || app.shrineOpen || !autoOpen.value || lastShownDay.value === beijingDay()) return
    // Use the existing delay to load the dialog code. Media and status wait for open.
    visited.value = true
    // Allow queued announcements to advance before taking modal focus.
    const timer = setTimeout(() => {
      if (autoOpen.value) app.shrineOpen = true
    }, 400)
    onCleanup(() => clearTimeout(timer))
  },
  { immediate: true },
)

// Explicit bookmarks and the header button work even with automatic display off.
watch(
  () => route.query.shrine === '1' && eligible.value && !onboarding.getDriverInstance(),
  (requested) => {
    if (!requested) return
    app.shrineOpen = true
    // Consume the request immediately so refreshing an open dialog is not a new bookmark visit.
    const query = { ...route.query }
    delete query.shrine
    void router.replace({ path: route.path, query, hash: route.hash })
  },
  { immediate: true },
)

watch(
  () => app.shrineOpen,
  async (open) => {
    if (!open) {
      initialStatus.value = undefined
      dialog.value?.close()
      return
    }
    // On a cold manual open, overlap the first read with the lazy import. The
    // request may fail before the component mounts, so handle rejection here.
    if (!visited.value) initialStatus.value = getShrineStatus().catch(() => null)
    visited.value = true
    await nextTick()
    if (!app.shrineOpen || !dialog.value || dialog.value.open) return
    dialog.value.showModal()
    // Seeing the dialog is enough, even if the user leaves without making an offering.
    lastShownDay.value = beijingDay()
  },
  { immediate: true },
)

const onlineRecharge = computed(
  () => !!app.cachedPublicSettings?.payment_enabled && !app.cachedPublicSettings.payment_balance_disabled,
)

function recharge() {
  close()
  void router.push(onlineRecharge.value ? '/purchase' : '/redeem')
}

function close() {
  app.shrineOpen = false
}

onBeforeUnmount(() => {
  dialog.value?.close()
  app.shrineOpen = false
})
</script>

<style scoped>
:global(html:has(.shrine-dialog[open])) {
  overflow: hidden;
}
.shrine-dialog {
  --serif: 'Noto Serif CJK SC', 'Noto Serif SC', 'Songti SC', SimSun, serif;
  caret-color: transparent;
  cursor: default;
  user-select: none;
  -webkit-user-select: none;
  width: min(872px, calc(100% - 32px));
  max-width: none;
  height: 588px;
  max-height: min(92dvh, calc(100dvh - 20px));
  margin: auto;
  padding: 0;
  overflow: auto;
  overscroll-behavior: contain;
  border: 1px solid #bd9b60a6;
  border-radius: 18px;
  background: #121819;
  color: #f9f1e3;
  color-scheme: dark;
  box-shadow:
    0 28px 90px #04070ad0,
    0 0 0 4px #12150f60;
}
.shrine-shell {
  display: grid;
  grid-template-rows: auto 1fr;
  min-height: 100%;
}
.shrine-dialog::backdrop {
  /* Avoid compositing a viewport-sized blur on each portrait frame. */
  background: radial-gradient(ellipse at center, #0e161be0, #06090ff2);
}
.shrine-heading {
  position: sticky;
  top: 0;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 12px;
  border-bottom: 1px solid #bfb38d30;
  padding: 9px 14px 9px 18px;
  background:
    radial-gradient(ellipse at 50% 110%, #e1bc7121, transparent 54%),
    linear-gradient(110deg, #29261f, #172222 38%, #141b1d);
}
.shrine-heading::before {
  content: '';
  position: absolute;
  inset: 0 max(222px, 25%);
  background: url('@/assets/cyber-shrine/moon-crest.svg') center / contain no-repeat;
  mask-image: linear-gradient(90deg, transparent, black 30% 70%, transparent);
  opacity: 0.7;
  pointer-events: none;
}
.shrine-heading:lang(en)::before {
  inset-inline-start: 315px;
}
.seal {
  display: grid;
  place-items: center;
  flex: none;
  width: 41px;
  height: 41px;
  border: 1px solid #dbb979;
  border-radius: 50%;
  color: #f6d793;
  background: radial-gradient(#d5954033, #d5954008);
  box-shadow:
    inset 0 0 0 3px #32291e,
    inset 0 0 0 4px #ebc7854a,
    0 0 22px #d6982e1c;
}
.shrine-heading h2 {
  font:
    600 1.16rem/1.35 Georgia,
    var(--serif);
  color: #fff0ce;
  letter-spacing: 0.12em;
}
.shrine-heading p {
  color: #c6c9bc;
  font-size: 0.77rem;
  margin-top: 2px;
}
.auto-open {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  margin-left: auto;
  color: #e2dac9;
  font-size: 0.8rem;
  cursor: pointer;
}
.auto-open input {
  appearance: none;
  display: grid;
  align-items: center;
  flex: none;
  width: 38px;
  height: 22px;
  padding: 2px;
  border: 1px solid #938d82;
  border-radius: 20px;
  background: #12181a;
  cursor: inherit;
}
.auto-open input::before {
  content: '';
  width: 16px;
  height: 16px;
  border-radius: 50%;
  background: #cdc8bd;
  box-shadow: 0 1px 4px #13100c70;
}
.auto-open input:checked {
  border-color: #f2d88e;
  background: linear-gradient(120deg, #f8de9e, #d0a14f);
}
.auto-open input:checked::before {
  transform: translateX(16px);
  background: #29312d;
}
@media (prefers-reduced-motion: no-preference) {
  .auto-open input::before {
    transition: transform 180ms ease;
  }
  .shrine-dialog[open] {
    animation: shrine-enter 260ms cubic-bezier(0.2, 0.75, 0.3, 1);
  }
  .shrine-dialog[open]::backdrop {
    animation: shade-in 200ms ease-out;
  }
  .loading {
    animation: shade-in 220ms 180ms ease-out both;
  }
}
@keyframes shade-in {
  from { opacity: 0; }
}
@keyframes shrine-enter {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
}
.shrine-heading button {
  display: grid;
  place-items: center;
  flex: none;
  cursor: pointer;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  color: #e5e3d4;
}
.shrine-heading button:hover {
  background: #ffffff14;
}
.shrine-heading :focus-visible {
  outline: 2px solid #dfc48e;
}
.loading {
  display: grid;
  place-items: center;
  padding-top: 84px;
  background: url('@/assets/cyber-shrine/moon-crest.svg') center / min(42%, 220px) auto no-repeat;
  color: #eadcc1;
  font: 0.9rem/1.5 var(--serif);
  letter-spacing: 0.12em;
  opacity: 0.7;
}
@media (max-width: 680px) {
  .shrine-dialog {
    width: min(480px, calc(100% - 16px));
    height: 780px;
    max-height: calc(100dvh - 16px);
    border-radius: 14px;
  }
  .shrine-heading {
    padding: 8px 6px 8px 12px;
    gap: 6px;
  }
  .shrine-heading::before,
  .heading-copy p {
    display: none;
  }
  .shrine-heading h2 {
    font-size: 1.02rem;
    letter-spacing: 0.06em;
  }
  .seal {
    width: 34px;
    height: 34px;
  }
  .auto-open {
    gap: 6px;
    font-size: 0.75rem;
  }
}
@media (max-width: 680px) and (max-height: 749px) {
  .shrine-heading {
    padding-block: 2px;
  }
}
@media (max-width: 380px) {
  .seal {
    display: none;
  }
  .shrine-heading h2:lang(en) {
    letter-spacing: normal;
  }
}
@media (max-width: 360px) {
  .shrine-heading:lang(en) {
    gap: 4px;
    padding-inline: 8px 4px;
  }
  .shrine-heading h2:lang(en) {
    font-size: 0.9rem;
  }
  .auto-open:lang(en) {
    font-size: 0.7rem;
  }
}
</style>
