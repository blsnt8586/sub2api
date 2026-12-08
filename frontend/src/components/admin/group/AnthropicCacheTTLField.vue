<template>
  <div>
    <div class="flex items-center justify-between gap-4">
      <label :for="id" class="input-label mb-0">
        {{ t('admin.groups.form.anthropicCacheTTL') }}
      </label>
      <select :id="id" v-model="value" :aria-describedby="`${id}-hint`" class="input w-auto max-w-full">
        <option value="">{{ t('admin.groups.form.anthropicCacheTTLFollow') }}</option>
        <option value="5m">{{ t('admin.groups.form.anthropicCacheTTL5m') }}</option>
        <option value="1h">{{ t('admin.groups.form.anthropicCacheTTL1h') }}</option>
      </select>
    </div>
    <p :id="`${id}-hint`" class="input-hint">{{ t('admin.groups.form.anthropicCacheTTLHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { AnthropicCacheTTL } from '@/types'

const { t } = useI18n()
defineProps<{ id: string }>()
const value = defineModel<AnthropicCacheTTL>({ required: true })
</script>
