<template>
  <div :class="embedded ? 'space-y-3' : 'space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600'">
    <label v-if="!embedded" class="flex items-center gap-2 text-sm font-medium text-gray-900 dark:text-white">
      <input type="checkbox" :checked="enabled" :disabled="disabled" @change="emit('update:enabled', ($event.target as HTMLInputElement).checked)" />
      {{ t('keys.inputUsageCorrection.title') }}
    </label>
    <template v-if="enabled">
      <label class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
        {{ t('keys.inputUsageCorrection.allowance') }}
        <input type="number" :value="allowance" min="0" max="10000" step="1" required :disabled="disabled" class="input w-28" @input="emit('update:allowance', ($event.target as HTMLInputElement).valueAsNumber)" />
        %
      </label>
      <p class="text-xs text-gray-500">{{ t('keys.inputUsageCorrection.description', { factor: 1 + allowance / 100 }) }}</p>
    </template>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
defineProps<{ enabled: boolean; allowance: number; disabled?: boolean; embedded?: boolean }>()
const emit = defineEmits<{ 'update:enabled': [value: boolean]; 'update:allowance': [value: number] }>()
const { t } = useI18n()
</script>
