<template>
  <button
    type="button"
    class="feedback-launcher fixed bottom-5 right-5 z-40 h-14 w-14 rounded-[1.25rem] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-2 dark:focus-visible:ring-offset-dark-900 sm:bottom-7 sm:right-7"
    aria-label="打开留言板"
    aria-haspopup="dialog"
    :aria-expanded="open"
    :aria-description="userUnread ? `${userUnread} 条未读回复` : undefined"
    @click="open = true"
  >
    <svg class="h-full w-full" viewBox="0 0 56 56" aria-hidden="true">
      <g class="bubble">
        <path fill="white" d="M28 13c-10 0-17.5 5.8-17.5 14 0 4.7 2.4 8.5 6.5 11l-1.2 5.4c-.3 1.4.9 2.1 2.1 1.5l7.7-4q1.2.1 2.4.1c10 0 17.5-5.8 17.5-14S38 13 28 13Z" />
        <g fill="none" stroke="#075e5b" stroke-linecap="round">
          <path stroke-width="3.3" d="M21.5 24v2.5" />
          <path class="eye" stroke-width="3.3" d="M34.5 24v2.5" />
          <path stroke-width="2.3" d="M24 31q4 4.5 8 0" />
        </g>
      </g>
      <path fill="#ffdf79" d="M13 4.5Q14 10 19 11q-5 1-6 6.5Q12 12 7 11q5-1 6-6.5Z" />
    </svg>
    <span v-if="userUnread" class="absolute -right-1 -top-1 flex h-5 min-w-5 items-center justify-center rounded-full border-2 border-white bg-rose-600 px-1 text-[10px] font-bold leading-none text-white dark:border-dark-900" :aria-label="`${userUnread} 条未读回复`">
      {{ userUnread > 99 ? '99+' : userUnread }}
    </span>
  </button>

  <Teleport to="body">
      <Transition name="feedback-modal">
        <div v-if="open" class="fixed inset-0 z-[70] flex items-end justify-center bg-black/45 p-0 backdrop-blur-[2px] sm:items-center sm:p-5" @click.self="closeModal">
          <section class="flex h-[min(48rem,100dvh)] w-full max-w-5xl flex-col overflow-hidden bg-white shadow-2xl dark:bg-dark-900 sm:h-[min(44rem,calc(100dvh-2.5rem))] sm:rounded-2xl sm:border sm:border-gray-200 dark:sm:border-dark-700" role="dialog" aria-modal="true" aria-labelledby="feedback-modal-title">
            <header class="flex h-14 shrink-0 items-center justify-between border-b border-gray-200 px-4 dark:border-dark-700 sm:px-5">
              <div class="flex min-w-0 items-center gap-2.5">
                <span class="flex h-8 w-8 items-center justify-center rounded-lg bg-primary-50 text-primary-700 dark:bg-primary-950/40 dark:text-primary-300"><Icon name="chatBubble" size="sm" /></span>
                <h2 id="feedback-modal-title" class="truncate text-sm font-semibold text-gray-900 dark:text-white">留言板</h2>
              </div>
              <button type="button" class="flex h-9 w-9 items-center justify-center rounded-lg text-gray-500 transition hover:bg-gray-100 hover:text-gray-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 dark:hover:bg-dark-800 dark:hover:text-white" aria-label="关闭留言板" @click="closeModal"><Icon name="x" size="sm" /></button>
            </header>
            <div class="min-h-0 flex-1 overflow-y-auto overscroll-contain p-3 sm:p-4">
              <FeedbackBoard class="lg:h-full" />
            </div>
          </section>
        </div>
      </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import FeedbackBoard from './FeedbackBoard.vue'
import { useFeedbackNotifications } from '@/composables/useFeedbackNotifications'

const open = ref(false)
const { userUnread } = useFeedbackNotifications()

function closeModal() {
  open.value = false
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && open.value) closeModal()
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => document.removeEventListener('keydown', onKeydown))
</script>

<style scoped>
.feedback-launcher {
  background: radial-gradient(ellipse at 25% 0%, #3cdbc4, transparent 70%), linear-gradient(145deg, #0ab7a7, #007e7d 80%);
  box-shadow: inset 0 1px 2px #ffffff80, inset 0 -3px 4px #00535540, 0 5px 14px #00625d38, 0 2px 4px #032d3126;
}

.bubble {
  transform-origin: center;
  transform: rotate(-7deg);
  filter: drop-shadow(0 2px 1px #00545855);
}

.eye {
  transform-box: fill-box;
  transform-origin: center;
}

.feedback-launcher::before {
  content: '留言板';
  position: absolute;
  right: calc(100% + 0.75rem);
  top: 50%;
  padding: 0.4rem 0.75rem;
  border-radius: 0.625rem;
  background: #103a3c;
  color: white;
  font-size: 0.8125rem;
  white-space: nowrap;
  pointer-events: none;
  opacity: 0;
  transform: translate(0.25rem, -50%);
}

.dark .feedback-launcher::before {
  background: #d5faf2;
  color: #073c3b;
}

.feedback-launcher:focus-visible::before {
  opacity: 1;
  transform: translate(0, -50%);
}

@media (hover: hover) {
  .feedback-launcher:hover::before {
    opacity: 1;
    transform: translate(0, -50%);
  }
  .feedback-launcher:hover .bubble { transform: rotate(4deg); }
  .feedback-launcher:hover .eye { transform: rotate(90deg); }
}

@media (prefers-reduced-motion: no-preference) {
  .feedback-launcher::before, .bubble, .eye { transition: transform 180ms ease-out, opacity 160ms ease; }
  .feedback-launcher:active svg { transform: scale(0.94); }
}

.feedback-modal-enter-active, .feedback-modal-leave-active { transition: opacity 160ms ease; }
.feedback-modal-enter-active section, .feedback-modal-leave-active section { transition: transform 160ms ease; }
.feedback-modal-enter-from, .feedback-modal-leave-to { opacity: 0; }
.feedback-modal-enter-from section, .feedback-modal-leave-to section { transform: translateY(12px); }
@media (prefers-reduced-motion: reduce) {
  .feedback-modal-enter-active, .feedback-modal-leave-active,
  .feedback-modal-enter-active section, .feedback-modal-leave-active section { transition: none; }
}
</style>
