<template>
  <button
    ref="trigger"
    type="button"
    class="flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-lg px-2 text-sm font-medium text-amber-800 hover:bg-amber-50 focus-visible:ring-2 focus-visible:ring-amber-500 dark:text-amber-300 dark:hover:bg-amber-950/40"
    :title="t('shrine.title')"
    :aria-label="t('shrine.title')"
    aria-haspopup="dialog"
    :aria-expanded="open"
    @click="show"
  >
    <Icon name="incense" size="md" />
    <span class="hidden lg:inline">{{ t('shrine.title') }}</span>
  </button>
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
          <span class="seal"><Icon name="incense" size="lg" /></span>
          <div>
            <h2 :id="titleId">{{ t('shrine.title') }}</h2>
            <p>{{ t('shrine.choose') }}</p>
          </div>
          <button type="button" autofocus :aria-label="t('common.close')" @click="close">
            <Icon name="x" size="md" />
          </button>
        </header>
        <Suspense>
          <ShrineRitual :open="open" />
          <template #fallback
            ><p class="loading" role="status">{{ t('shrine.loading') }}</p></template
          >
        </Suspense>
      </div>
    </dialog>
  </Teleport>
</template>

<script setup lang="ts">
import { defineAsyncComponent, nextTick, ref, useId, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const ShrineRitual = defineAsyncComponent(() => import('./ShrineRitual.vue'))
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const dialog = ref<HTMLDialogElement>()
const trigger = ref<HTMLButtonElement>()
const titleId = useId()
const visited = ref(false)
const open = ref(false)

async function show() {
  visited.value = true
  open.value = true
  await nextTick()
  if (open.value && !dialog.value?.open) dialog.value?.showModal()
}

function close() {
  dialog.value?.close()
  open.value = false
  trigger.value?.focus({ preventScroll: true })
  if (route.query.shrine === '1') {
    const query = { ...route.query }
    delete query.shrine
    void router.replace({ path: route.path, query, hash: route.hash })
  }
}

// Bookmarks for the former standalone page land on the dashboard with the shrine open.
watch(
  () => route.query.shrine,
  (value) => {
    if (value === '1') void show()
  },
  { immediate: true },
)
</script>

<style scoped>
:global(html:has(.shrine-dialog[open])) {
  overflow: hidden;
}
.shrine-dialog {
  width: min(896px, calc(100% - 32px));
  max-width: none;
  max-height: min(92dvh, calc(100dvh - 20px));
  margin: auto;
  padding: 0;
  overflow: auto;
  overscroll-behavior: contain;
  border: 1px solid #756d55;
  border-radius: 18px;
  background: #162221;
  color: #f9f1e3;
  color-scheme: dark;
  box-shadow: 0 28px 90px #09141165;
}
.shrine-dialog::backdrop {
  background: #111b1bd4;
  backdrop-filter: blur(4px);
}
.shrine-heading {
  position: sticky;
  top: 0;
  z-index: 3;
  display: flex;
  align-items: center;
  gap: 12px;
  border-bottom: 1px solid #bfb38d30;
  padding: 13px 20px;
  background: #1c2928;
}
.seal {
  display: grid;
  place-items: center;
  width: 39px;
  height: 39px;
  border: 1px solid #b69a6399;
  border-radius: 10px;
  color: #e7c791;
}
.shrine-heading h2 {
  font:
    600 1.16rem/1.35 Georgia,
    'Songti SC',
    serif;
  color: #fff4df;
}
.shrine-heading p {
  color: #c6c9bc;
  font-size: 0.77rem;
  margin-top: 2px;
}
.shrine-heading button {
  display: grid;
  place-items: center;
  flex: none;
  margin-left: auto;
  width: 38px;
  height: 38px;
  border-radius: 50%;
  color: #e5e3d4;
}
.shrine-heading button:hover {
  background: #ffffff14;
}
.shrine-heading button:focus-visible {
  outline: 2px solid #dfc48e;
}
.loading {
  padding: 2rem;
}
@media (max-width: 640px) {
  .shrine-dialog {
    width: calc(100% - 16px);
    max-height: calc(100dvh - 16px);
    border-radius: 14px;
  }
  .shrine-heading {
    padding: 9px 12px;
    gap: 9px;
  }
}
</style>
