<template>
  <section class="space-y-4 p-5 text-sm" data-test="bazaar-probe-panel">
    <div>
      <h4 class="font-semibold text-gray-900 dark:text-gray-100">{{ t('groupProbe.bazaarlink') }}</h4>
      <p class="mt-2 text-xs leading-6 text-gray-500">{{ t('groupProbe.bazaarDescription') }}</p>
      <a href="https://bazaarlink.ai/probe" target="_blank" rel="noopener noreferrer" class="text-xs text-teal-600">{{ t('groupProbe.bazaarDocumentation') }} ↗</a>
    </div>
    <label class="flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 p-3 text-xs leading-6 text-amber-900 dark:border-amber-800 dark:bg-amber-950/20 dark:text-amber-200">
      <input v-model="consent" type="checkbox" class="mt-1.5" :disabled="busy" data-test="bazaar-consent" />
      <span>{{ t('groupProbe.bazaarConsent') }}</span>
    </label>
    <p class="text-xs leading-6 text-gray-400">{{ t('groupProbe.bazaarLimits') }}</p>
    <button v-if="busy" type="button" class="btn btn-secondary" data-test="bazaar-stop" :disabled="stopping" @click="stop">{{ t('groupProbe.stop') }}</button>
    <button v-else type="button" class="btn btn-primary" :disabled="!ready || !consent || starting" data-test="bazaar-run" @click="start">{{ t('groupProbe.run') }}</button>
    <p v-if="error" role="alert" class="text-xs text-red-600">{{ error }} <button v-if="run?.status === 'running'" type="button" class="underline" data-test="bazaar-reconnect" @click="refresh">{{ t('groupProbe.retryTask') }}</button></p>
    <article v-if="run" class="space-y-3 rounded-xl border border-gray-200 p-4 dark:border-dark-600" data-test="bazaar-result">
      <div class="flex items-center justify-between gap-3"><strong class="break-all font-mono text-xs">{{ run.model }}</strong><span class="shrink-0 text-xs text-teal-600">{{ t(`groupProbe.bazaarStatus_${run.status}`) }}</span></div>
      <p v-if="run.status === 'running'" role="status" class="text-xs text-gray-500">{{ run.total ? t('groupProbe.bazaarProgress', { completed: run.completed, total: run.total }) : t('groupProbe.bazaarWaiting') }}</p>
      <template v-if="run.status === 'completed'">
        <p class="font-semibold text-teal-700 dark:text-teal-300">{{ verdictLabel }}</p>
        <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-xs">
          <dt class="text-gray-400">{{ t('groupProbe.bazaarFamily') }}</dt><dd>{{ run.family || '—' }}</dd>
          <dt class="text-gray-400">{{ t('groupProbe.bazaarActualModel') }}</dt><dd class="break-all">{{ run.true_model || t('groupProbe.answerUncertain') }}</dd>
          <dt class="text-gray-400">{{ t('groupProbe.bazaarConfidence') }}</dt><dd>{{ confidenceLabel }}</dd>
        </dl>
        <ul v-if="run.warnings?.length" class="list-inside list-disc space-y-1 text-xs text-amber-700 dark:text-amber-300"><li v-for="(warning, index) in run.warnings" :key="index">{{ warning }}</li></ul>
        <p class="text-xs leading-6 text-gray-400">{{ t('groupProbe.bazaarResultHint') }}</p>
      </template>
      <p v-if="run.error" role="alert" class="text-xs text-red-600">{{ run.error }}</p>
    </article>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getBazaarProbe, startBazaarProbe, stopBazaarProbe, type BazaarProbeRun } from '@/api/bazaarProbe'
import { GroupProbeError, type ProbeGroup, type ProbeKey } from '@/api/groupProbe'

const props = defineProps<{ group: ProbeGroup; apiKey: ProbeKey | null; model: string; ready: boolean }>()
const emit = defineEmits<{ busy: [value: boolean]; tested: [] }>()
const { t, te } = useI18n()
const consent = ref(false)
const run = ref<BazaarProbeRun>()
const starting = ref(false)
const stopping = ref(false)
const error = ref('')
const busy = computed(() => starting.value || run.value?.status === 'running')
const verdictLabel = computed(() => {
  const key = `groupProbe.bazaarVerdict_${run.value?.verdict}`
  return te(key) ? t(key) : t('groupProbe.answerUncertain')
})
const confidenceLabel = computed(() => {
  const key = `groupProbe.bazaarConfidence_${run.value?.confidence}`
  return te(key) ? t(key) : '—'
})
let controller: AbortController | undefined
let timer: ReturnType<typeof setTimeout> | undefined
let disposed = false
function showError(value: unknown) {
  error.value = value instanceof GroupProbeError ? t(`groupProbe.${value.reason}`) : (value as Error)?.message || t('groupProbe.failed')
}
function accept(value: BazaarProbeRun) {
  const previous = run.value?.status
  run.value = value
  emit('busy', value.status === 'running')
  if (value.status === 'running') timer = setTimeout(() => { void refresh() }, 2000)
  else if (previous === 'running') emit('tested')
}
async function start() {
  if (!props.ready || !consent.value || busy.value) return
  error.value = ''; starting.value = true; emit('busy', true)
  controller = new AbortController()
  try {
    const value = await startBazaarProbe(props.group, props.apiKey, props.model, controller.signal)
    if (disposed) void stopBazaarProbe(value.id).catch(() => {})
    else accept(value)
  } catch (value) { if (!disposed) showError(value) }
  finally { starting.value = false; if (!disposed) emit('busy', run.value?.status === 'running') }
}
async function refresh() {
  if (disposed || !run.value) return
  if (timer) clearTimeout(timer)
  controller?.abort(); controller = new AbortController()
  try {
    const value = await getBazaarProbe(run.value.id, controller.signal)
    if (!disposed) { error.value = ''; accept(value) }
  } catch (value) { if (!disposed) showError(value) }
}
async function stop() {
  if (!run.value || stopping.value) return
  stopping.value = true
  if (timer) clearTimeout(timer)
  controller?.abort()
  try { const value = await stopBazaarProbe(run.value.id); if (!disposed) { error.value = ''; accept(value) } }
  catch (value) { if (!disposed) { showError(value); timer = setTimeout(() => { void refresh() }, 2000) } }
  finally { stopping.value = false }
}
// Closing the dialog revokes the callback; it never starts another billable run.
onUnmounted(() => {
  disposed = true; if (!starting.value) controller?.abort(); if (timer) clearTimeout(timer)
  if (run.value?.status === 'running') void stopBazaarProbe(run.value.id).catch(() => {})
  emit('busy', false)
})
</script>
