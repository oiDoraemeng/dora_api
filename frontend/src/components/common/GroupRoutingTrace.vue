<template>
  <details v-if="trace" class="rounded-lg border border-gray-200 p-3 text-sm dark:border-gray-700">
    <summary class="cursor-pointer font-medium">{{ t('keys.smart.trace') }} · {{ t(`keys.smart.${trace.mode}`) }}</summary>
    <div class="mt-3 overflow-x-auto">
      <p class="mb-2 text-xs text-gray-500">{{ trace.model }} · {{ trace.endpoint }}<span v-if="trace.degraded"> · {{ t('keys.smart.degraded') }}</span></p>
      <table class="w-full text-left text-xs"><thead><tr><th class="py-2">{{ t('keys.smart.group') }}</th><th>{{ t('keys.smart.maxRate') }}</th><th>{{ t('keys.smart.duration') }}</th><th>{{ t('keys.smart.result') }}</th></tr></thead>
        <tbody><tr v-for="(attempt, i) in trace.attempts" :key="i" class="border-t border-gray-100 dark:border-gray-700"><td class="py-2">#{{ attempt.group_id }}</td><td>{{ attempt.rate }}×</td><td>{{ attempt.duration_ms }}ms</td><td>{{ t(`keys.smart.reasons.${attempt.reason}`, attempt.reason) }}</td></tr></tbody>
      </table>
      <div v-if="trace.candidates?.length" class="mt-3 flex flex-wrap gap-2 text-xs text-gray-500">
        <span v-for="candidate in trace.candidates" :key="candidate.group_id" class="rounded border border-gray-200 px-2 py-1 dark:border-gray-700">#{{ candidate.group_id }} · {{ candidate.rate }}× · {{ candidate.ttft_eff.toFixed(2) }}s<span v-if="trace.mode === 'balanced'"> · S={{ candidate.score.toFixed(3) }}</span></span>
      </div>
    </div>
  </details>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { RoutingTrace } from '@/types'
defineProps<{ trace?: RoutingTrace | null }>()
const { t } = useI18n()
</script>
