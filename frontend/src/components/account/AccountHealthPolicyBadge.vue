<template>
  <span
    class="mt-1 w-fit rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-600 dark:bg-dark-700 dark:text-gray-300"
    :title="hint"
    tabindex="0"
  >{{ label }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'

const props = defineProps<{ account: Pick<Account, 'provider_id' | 'provider_health'> }>()
const { t } = useI18n()
const label = computed(() => {
  if (props.account.provider_id == null) return t('admin.accounts.healthPolicy.manual')
  return t('admin.accounts.healthPolicy.managed', {
    name: props.account.provider_health?.provider_name || `#${props.account.provider_id}`
  })
})
const hint = computed(() => {
  if (props.account.provider_id == null) return t('admin.accounts.healthPolicy.manualHint')
  const policy = props.account.provider_health
  if (policy?.state === 'enabled') return t('admin.accounts.healthPolicy.enabledHint', {
    users: policy.account_failure_users,
    window: policy.window_seconds
  })
  return t(`admin.accounts.healthPolicy.${policy?.state === 'disabled' ? 'disabled' : policy?.state === 'unconfigured' ? 'unconfigured' : 'unknown'}Hint`)
})
</script>
