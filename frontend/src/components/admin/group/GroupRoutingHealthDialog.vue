<template>
  <BaseDialog :show="group !== null" :title="`${group?.name ?? ''} · ${t('keys.smart.health')}`" width="extra-wide" @close="$emit('close')">
    <div class="space-y-4">
      <div class="flex items-center justify-between gap-4"><p class="text-sm text-gray-500">{{ t('keys.smart.healthHint') }}</p><button type="button" class="btn btn-secondary" :disabled="loading" @click="load">{{ t('common.refresh') }}</button></div>
      <p v-if="error" role="alert" class="text-sm text-red-500">{{ error }}</p>
      <div class="overflow-x-auto">
        <table class="w-full text-left text-sm">
          <thead class="text-xs text-gray-500"><tr><th class="p-3">{{ t('keys.smart.model') }}</th><th class="p-3">{{ t('keys.smart.state') }}</th><th class="p-3">P50 / P95</th><th class="p-3">{{ t('keys.smart.failures') }}</th><th class="p-3">{{ t('keys.smart.samples') }}</th><th /></tr></thead>
          <tbody><tr v-for="row in rows" :key="`${row.model}:${row.endpoint}:${row.stream}`" class="border-t border-gray-100 dark:border-gray-700">
            <td class="p-3"><div class="font-medium">{{ row.model }}</div><div class="mt-1 text-xs text-gray-500">{{ row.endpoint }} · {{ row.stream ? 'SSE' : 'JSON' }}</div></td>
            <td class="p-3"><span :class="row.state === 'closed' ? 'text-emerald-600' : 'text-amber-600'">{{ t(`keys.smart.${row.state}`) }}</span><p v-if="row.degraded" class="text-xs text-amber-600">{{ t('keys.smart.degraded') }}</p></td>
            <td class="whitespace-nowrap p-3">{{ row.p50.toFixed(2) }}s / {{ row.p95.toFixed(2) }}s</td><td class="p-3">{{ (row.failure_rate * 100).toFixed(1) }}%</td><td class="p-3">{{ row.samples }}</td><td class="p-3"><button type="button" class="btn btn-secondary btn-sm" :disabled="resetting" @click="reset(row)">{{ t('keys.smart.reset') }}</button></td>
          </tr></tbody>
        </table>
      </div>
      <p v-if="!loading && rows.length === 0" class="py-10 text-center text-sm text-gray-500">{{ t('keys.smart.noHealth') }}</p>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getRoutingHealth, resetRoutingHealth, type GroupRoutingHealth } from '@/api/admin/groups'
const props = defineProps<{ group: { id: number; name: string } | null }>()
defineEmits<{ close: [] }>()
const { t } = useI18n()
const rows = ref<GroupRoutingHealth[]>([])
const loading = ref(false)
const resetting = ref(false)
const error = ref('')
let version = 0
const load = async () => {
  const group = props.group
  const request = ++version
  if (!group) return
  loading.value = true
  error.value = ''
  try { const data = await getRoutingHealth(group.id); if (version === request) rows.value = data }
  catch { if (version === request) error.value = t('keys.smart.healthError') }
  finally { if (version === request) loading.value = false }
}
const reset = async (row: GroupRoutingHealth) => {
  if (!props.group) return
  resetting.value = true
  try { await resetRoutingHealth(props.group.id, row); await load() }
  catch { error.value = t('keys.smart.healthError') }
  finally { resetting.value = false }
}
watch(() => props.group, () => { rows.value = []; void load() }, { immediate: true })
</script>
