<template>
  <BaseDialog :show="show" :title="`${group.name} · ${t('groupProbe.title')}`" width="wide" :z-index="60" @close="close">
    <div class="space-y-5">
      <div class="flex flex-wrap items-center gap-2 rounded-xl bg-gray-100 p-1 dark:bg-dark-800" role="group" :aria-label="t('groupProbe.testType')">
        <button v-for="mode in modes" :key="mode.id" type="button" :data-test="`probe-mode-${mode.id}`"
          :aria-pressed="selectedMode === mode.id" :disabled="running"
          class="flex flex-1 items-center justify-center gap-2 whitespace-nowrap rounded-lg px-4 py-2.5 text-sm font-medium transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500 disabled:opacity-50"
          :class="selectedMode === mode.id ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-600 dark:text-primary-300' : 'text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'"
          @click="selectedMode = mode.id">
          <span aria-hidden="true">{{ mode.icon }}</span>{{ mode.label }}
        </button>
      </div>
      <div>
        <label :for="`${inputId}-model`" class="input-label">{{ t('groupProbe.model') }}</label>
        <input :id="`${inputId}-model`" v-model="model" class="input font-mono" :list="`${inputId}-models`"
          :placeholder="t('groupProbe.modelPlaceholder')" :disabled="running" autocomplete="off" data-test="probe-model" />
        <datalist :id="`${inputId}-models`"><option v-for="id in models" :key="id" :value="id" /></datalist>
        <p class="input-hint">{{ loadingModels ? t('common.loading') : modelsFailed ? t('groupProbe.modelsFailed') : t('groupProbe.modelHint') }}</p>
      </div>
      <div v-if="selectedMode === 'custom'">
        <label :for="`${inputId}-prompt`" class="input-label">{{ t('groupProbe.prompt') }}</label>
        <textarea :id="`${inputId}-prompt`" v-model="customPrompt" class="input min-h-28" rows="4"
          :placeholder="t('groupProbe.promptPlaceholder')" :disabled="running" maxlength="20000" data-test="probe-prompt" />
      </div>
      <p v-else class="rounded-xl border border-gray-100 bg-gray-50 p-3 text-sm leading-6 text-gray-600 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300" data-test="probe-preset">{{ prompt }}</p>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="max-w-lg text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('groupProbe.billingHint') }}</p>
        <button v-if="running" type="button" class="btn btn-secondary shrink-0" data-test="probe-stop" @click="stop">{{ t('groupProbe.stop') }}</button>
        <button v-else type="button" class="btn btn-primary shrink-0" :disabled="!model.trim() || !prompt.trim()" data-test="probe-run" @click="run">
          <Icon name="play" size="sm" class="mr-2" />{{ t('groupProbe.run') }}
        </button>
      </div>
      <div v-if="running" role="status" class="flex items-center gap-2 text-sm text-primary-600 dark:text-primary-400">
        <Icon name="refresh" size="sm" class="animate-spin" />{{ t('groupProbe.running') }}
      </div>
      <p v-if="cleanupWarning" role="alert" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-900/20 dark:text-amber-300">{{ cleanupWarning }}</p>
      <div class="border-t border-gray-100 pt-4 dark:border-dark-700">
        <p class="mb-3 text-xs text-gray-500 dark:text-gray-400">{{ t('groupProbe.history', { count: history.length }) }}</p>
        <p v-if="!history.length && !running" class="py-8 text-center text-sm text-gray-400">{{ t('groupProbe.empty') }}</p>
        <div class="space-y-4" aria-live="polite">
          <article v-for="result in history" :key="result.id" class="overflow-hidden rounded-xl border border-gray-200 dark:border-dark-600" data-test="probe-result">
            <div class="flex flex-wrap items-center justify-between gap-2 bg-gray-50 px-4 py-3 text-xs dark:bg-dark-800">
              <div class="flex min-w-0 flex-wrap items-center gap-2">
                <span :class="result.status === 'success' ? 'text-emerald-600 dark:text-emerald-400' : result.status === 'cancelled' ? 'text-gray-500' : 'text-red-600 dark:text-red-400'">{{ statusLabel(result.status) }}</span>
                <span class="font-medium text-gray-700 dark:text-gray-200">{{ result.model }}</span>
                <span class="text-gray-400">{{ modeLabel(result.mode) }}</span>
              </div>
              <span class="text-gray-500 dark:text-gray-400">{{ result.elapsed }} ms<span v-if="result.tokens !== undefined"> · {{ t('groupProbe.tokens', { count: result.tokens }) }}</span> · {{ result.time }}</span>
            </div>
            <div class="space-y-3 p-4">
              <img v-if="result.image" :src="result.image" :alt="t('groupProbe.svgPreview')" class="max-h-[480px] w-full rounded-lg border border-gray-100 bg-white object-contain dark:border-dark-700" />
              <details v-if="result.image" class="text-xs text-gray-500 dark:text-gray-400"><summary class="cursor-pointer">{{ t('groupProbe.source') }}</summary><pre class="mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-words font-mono">{{ result.text }}</pre></details>
              <pre v-else class="max-h-96 overflow-auto whitespace-pre-wrap break-words font-sans text-sm leading-6 text-gray-700 dark:text-gray-200">{{ result.text }}</pre>
              <p v-if="result.mode === 'pelican' && result.status === 'success' && !result.image" class="text-xs text-amber-600 dark:text-amber-400">{{ t('groupProbe.noSvg') }}</p>
            </div>
          </article>
        </div>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { getProbeModels, GroupProbeError, probeSvgImage, runGroupProbe, type ProbeGroup } from '@/api/groupProbe'

const props = defineProps<{ show: boolean; group: ProbeGroup }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const inputId = useId()
type Mode = 'candy' | 'pelican' | 'custom'
type Status = 'success' | 'error' | 'cancelled'
interface Result { id: number; mode: Mode; model: string; status: Status; text: string; elapsed: number; time: string; tokens?: number; image?: string }
const selectedMode = ref<Mode>('candy')
const model = ref('')
const models = ref<string[]>([])
const loadingModels = ref(false)
const modelsFailed = ref(false)
const customPrompt = ref('')
const running = ref(false)
const cleanupWarning = ref('')
const history = ref<Result[]>([])
let resultId = 0
let request: AbortController | undefined
let modelRequest: AbortController | undefined
const modes = computed(() => [
  { id: 'candy' as const, icon: '🍬', label: t('groupProbe.candy') },
  { id: 'pelican' as const, icon: '🚲', label: t('groupProbe.pelican') },
  { id: 'custom' as const, icon: '✎', label: t('groupProbe.custom') },
])
const prompt = computed(() => selectedMode.value === 'custom' ? customPrompt.value : selectedMode.value === 'candy' ? t('groupProbe.candyPrompt') : t('groupProbe.pelicanPrompt'))
const modeLabel = (mode: Mode) => modes.value.find((item) => item.id === mode)?.label
const statusLabel = (status: Status) => status === 'success' ? t('groupProbe.success') : status === 'cancelled' ? t('groupProbe.cancelled') : t('groupProbe.failed')
const errorText = (error: unknown): string => {
  if (error instanceof GroupProbeError) {
    if (error.reason === 'cleanupFailed') return t('groupProbe.cleanupFailed', { id: error.message })
    if (error.reason === 'timeout') return t('groupProbe.timeout')
    return t('groupProbe.emptyResponse')
  }
  const message = (error as { message?: unknown } | null)?.message
  return typeof message === 'string' && message ? message : t('groupProbe.failed')
}
const stop = () => request?.abort()
const close = () => { stop(); modelRequest?.abort(); emit('close') }

watch(() => [props.show, props.group.id] as const, async ([show, groupId]) => {
  modelRequest?.abort()
  stop()
  models.value = []
  modelsFailed.value = false
  if (!show) return
  model.value = ''
  history.value = []
  cleanupWarning.value = ''
  const controller = new AbortController()
  modelRequest = controller
  loadingModels.value = true
  try {
    const available = await getProbeModels(groupId, controller.signal)
    if (controller.signal.aborted) return
    models.value = available
    if (!model.value) model.value = available[0] || ''
  } catch {
    if (!controller.signal.aborted) modelsFailed.value = true
  } finally {
    if (modelRequest === controller) loadingModels.value = false
  }
}, { immediate: true })

async function run() {
  if (running.value || !model.value.trim() || !prompt.value.trim()) return
  const controller = new AbortController()
  request = controller
  const groupId = props.group.id
  const result: Result = { id: ++resultId, mode: selectedMode.value, model: model.value.trim(), status: 'success', text: '', elapsed: 0, time: new Date().toLocaleTimeString() }
  const started = performance.now()
  running.value = true
  cleanupWarning.value = ''
  try {
    const reply = await runGroupProbe(props.group, result.model, prompt.value.trim(), controller.signal)
    controller.signal.throwIfAborted()
    result.text = reply.text
    result.tokens = reply.tokens
    if (result.mode === 'pelican') result.image = probeSvgImage(reply.text)
  } catch (error) {
    if (error instanceof GroupProbeError && error.reason === 'cleanupFailed') cleanupWarning.value = errorText(error)
    result.status = controller.signal.aborted ? 'cancelled' : 'error'
    result.text = controller.signal.aborted ? t('groupProbe.cancelled') : errorText(error)
  } finally {
    result.elapsed = Math.round(performance.now() - started)
    if (props.show && props.group.id === groupId) history.value = [result, ...history.value].slice(0, 10)
    running.value = false
    if (request === controller) request = undefined
  }
}
onUnmounted(() => { stop(); modelRequest?.abort() })
</script>
