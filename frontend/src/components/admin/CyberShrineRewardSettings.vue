<template>
  <section class="mt-6 border-t border-gray-100 pt-5 dark:border-dark-700" aria-labelledby="shrine-reward-title">
    <h3 id="shrine-reward-title" class="font-medium text-gray-900 dark:text-white">{{ t('admin.settings.payment.shrine.title') }}</h3>
    <p class="mt-2 text-sm leading-6 text-gray-500 dark:text-gray-400">{{ t('admin.settings.payment.shrine.description') }}</p>
    <div class="mt-4 flex flex-col gap-3 rounded-xl border border-gray-200 bg-gray-50 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6 dark:border-dark-600 dark:bg-dark-800">
      <div>
        <label for="shrine-reward-unlock_recharge_usd" class="input-label">{{ t('admin.settings.payment.shrine.unlockRecharge') }}</label>
        <p id="shrine-unlock-hint" class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.settings.payment.shrine.unlockHint') }}</p>
      </div>
      <div class="relative w-full shrink-0 sm:w-48">
        <input
          id="shrine-reward-unlock_recharge_usd"
          :value="modelValue.unlock_recharge_usd"
          type="number"
          min="0"
          step="0.01"
          required
          aria-describedby="shrine-unlock-hint"
          class="input pr-14"
          @input="update('unlock_recharge_usd', $event)"
        />
        <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-sm text-gray-500 dark:text-gray-400">USD</span>
      </div>
    </div>
    <div class="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-3">
      <div v-for="field in fields" :key="field.key">
        <label :for="`shrine-reward-${field.key}`" class="input-label">{{ t(field.label) }}</label>
        <div class="relative mt-2">
          <input
            :id="`shrine-reward-${field.key}`"
            :value="modelValue[field.key]"
            type="number"
            :min="field.key === 'monthly_cap_usd' ? 0 : 0.01"
            step="0.01"
            required
            class="input pr-14"
            @input="update(field.key, $event)"
          />
          <span class="pointer-events-none absolute inset-y-0 right-3 flex items-center text-sm text-gray-500">USD</span>
        </div>
      </div>
    </div>
    <p class="mt-3 text-xs leading-6 text-gray-500 dark:text-gray-400">{{ t('admin.settings.payment.shrine.budgetHint') }}</p>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { CyberShrineRewardPolicy } from '@/api/cyberShrine'

const props = defineProps<{ modelValue: CyberShrineRewardPolicy }>()
const emit = defineEmits<{ 'update:modelValue': [value: CyberShrineRewardPolicy] }>()
const { t } = useI18n()
const fields = [
  { key: 'min_usd', label: 'admin.settings.payment.shrine.minimum' },
  { key: 'max_usd', label: 'admin.settings.payment.shrine.maximum' },
  { key: 'monthly_cap_usd', label: 'admin.settings.payment.shrine.monthlyCap' },
] as const

function update(key: keyof CyberShrineRewardPolicy, event: Event) {
  emit('update:modelValue', { ...props.modelValue, [key]: (event.target as HTMLInputElement).valueAsNumber })
}
</script>
