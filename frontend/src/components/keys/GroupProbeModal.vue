<template>
  <BaseDialog :show="show" :title="t('groupProbe.title')" width="extra-wide" panel-class="model-detection-dialog" body-class="model-detection-body" :z-index="60" @close="close">
    <template #title>
      <span class="flex items-center gap-3"><span class="flex h-10 w-10 items-center justify-center rounded-xl bg-teal-50 text-teal-600 dark:bg-teal-900/30 dark:text-teal-300"><Icon name="beaker" size="md" /></span>
        <span>{{ t('groupProbe.title') }}<span class="mt-1 block text-xs font-normal text-gray-400">{{ t('groupProbe.subtitle') }}</span></span>
      </span>
    </template>
    <template #header-actions>
      <div class="detection-key-switch">
        <label :for="`${inputId}-key`" class="shrink-0 text-xs text-gray-400">{{ t('groupProbe.testKey') }}</label>
        <Select :id="`${inputId}-key`" :model-value="currentKey?.id" :options="keyOptions" :disabled="running || restoringTask" :loading="keysLoading" searchable :search-placeholder="t('groupProbe.searchKeys')" :aria-label="t('groupProbe.chooseKey')" :empty-text="t('groupProbe.noUsableKeys')" data-test="probe-key-picker" @update:model-value="chooseKey">
          <template #option="{ option, selected }"><span class="min-w-0 flex-1"><span class="block truncate text-xs font-medium">{{ option.label }}</span><span class="text-[10px] text-gray-400">{{ option.hint }}</span></span><Icon v-if="selected" name="check" size="sm" class="text-teal-600" /></template>
        </Select>
        <button v-if="keysError" type="button" class="text-xs text-amber-600" :title="keysError" :disabled="keysLoading || running" @click="loadKeys">{{ t('groupProbe.retryKeys') }}</button>
      </div>
    </template>
    <div class="detection-layout" @scroll.passive="onHistoryScroll">
      <aside class="detection-controls">
        <div class="detection-controls-content">
        <label :for="`${inputId}-model`" class="mb-2 block text-sm font-semibold text-gray-800 dark:text-gray-100">{{ t('groupProbe.model') }}</label>
        <GroupModelPicker :id="`${inputId}-model`" v-model="model" v-model:group-id="activeGroupId" :groups="boundGroups" :models="models" :loading="loadingModels" :error="modelError" :disabled="running || restoringTask || !currentKey" @retry="loadModels" />
        <div class="mt-2 flex items-start justify-between gap-2 text-xs leading-5">
          <span class="text-gray-400" role="status">{{ loadingModels ? t('groupProbe.loadingModels') : models.length ? t('groupProbe.modelHint', { count: models.length }) : t('groupProbe.chooseModelHint') }}</span>
          <button type="button" class="shrink-0 text-teal-600 dark:text-teal-300" :disabled="loadingModels || running || !currentKey" data-test="probe-retry-models" @click="loadModels">{{ t('groupProbe.retryModels') }}</button>
        </div>
        <p v-if="modelError" role="alert" class="mt-2 rounded-lg bg-red-50 p-3 text-xs leading-5 text-red-600 dark:bg-red-900/20 dark:text-red-300">{{ modelError }}</p>
        <p v-if="keyIssue" role="alert" class="mt-3 rounded-lg bg-amber-50 p-3 text-xs leading-5 text-amber-800 dark:bg-amber-900/20 dark:text-amber-300">{{ keyIssueText }}</p>
        <div class="mt-4 mb-2 flex items-center justify-between"><h4 class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ t('groupProbe.testType') }}</h4><span class="text-[11px] text-gray-400">{{ isShared ? t('groupProbe.sharedLabel') : t('groupProbe.sessionOnly') }}</span></div>
        <div class="detection-modes" role="group" :aria-label="t('groupProbe.testType')">
          <button v-for="mode in modes" :key="mode.id" type="button" :data-test="`probe-mode-${mode.id}`" :aria-pressed="selectedMode === mode.id" :disabled="running || restoringTask" :class="{ 'is-active': selectedMode === mode.id }" @click="selectedMode = mode.id">
            <span class="text-lg" aria-hidden="true">{{ mode.icon }}</span><span>{{ mode.label }}</span><Icon v-if="selectedMode === mode.id" name="check" size="sm" class="ml-auto" />
          </button>
        </div>
        <div class="detection-question-area" :class="{ 'has-question-picker': selectedMode === 'reasoning', 'is-batch': allReasoning }">
          <div v-if="selectedMode === 'reasoning'" class="mb-2 shrink-0">
            <label :for="`${inputId}-question`" class="input-label">{{ t('groupProbe.reasoningQuestion', { count: reasoningQuestions.length }) }}</label>
            <Select :id="`${inputId}-question`" v-model="reasoningId" :options="reasoningOptions" :disabled="running || restoringTask || !reasoningQuestions.length" searchable :search-placeholder="t('groupProbe.searchQuestions')" :aria-label="t('groupProbe.reasoningQuestion', { count: reasoningQuestions.length })" data-test="probe-reasoning-question">
              <template #option="{ option, selected }"><span class="flex h-7 w-8 shrink-0 items-center justify-center rounded-md bg-teal-50 text-[10px] font-semibold text-teal-700 dark:bg-teal-900/30 dark:text-teal-300">{{ option.badge }}</span><span class="min-w-0 flex-1"><span class="block truncate text-xs font-medium">{{ option.optionLabel || option.label }}</span><span v-if="option.hint" class="block text-[10px] text-gray-400">{{ option.hint }}</span></span><Icon v-if="selected" name="check" size="sm" class="text-teal-600" /></template>
            </Select>
            <p v-if="allReasoning" class="mt-2 text-xs leading-5 text-amber-700 dark:text-amber-300">{{ t('groupProbe.allReasoningHint', { count: reasoningQuestions.length }) }}</p>
          </div>
          <p v-if="selectedMode === 'bazaarlink'" class="text-xs leading-6 text-gray-500">{{ t('groupProbe.bazaarDescription') }}</p>
          <template v-else-if="selectedMode === 'custom'">
            <label :for="`${inputId}-prompt`" class="input-label">{{ t('groupProbe.prompt') }}</label>
            <textarea :id="`${inputId}-prompt`" v-model="customPrompt" class="input min-h-36 flex-1 resize-none" rows="8" :placeholder="t('groupProbe.promptPlaceholder')" :disabled="running || restoringTask" maxlength="20000" data-test="probe-prompt" />
          </template>
          <template v-else>
            <p v-if="questionsLoading" class="text-xs text-gray-400" role="status">{{ t('groupProbe.loadingQuestions') }}</p>
            <p v-else-if="questionsError" class="text-xs leading-5 text-red-600" role="alert">{{ questionsError }} <button type="button" class="underline" data-test="probe-retry-questions" @click="loadQuestions">{{ t('groupProbe.retryQuestions') }}</button></p>
            <details v-else :key="questionId" open class="detection-prompt" data-test="probe-preset"><summary>{{ t('groupProbe.viewPrompt') }}<span v-if="allReasoning" class="ml-2 font-normal">{{ currentQuestion?.title }}</span></summary><pre class="whitespace-pre-wrap break-words font-sans">{{ prompt }}</pre></details>
          </template>
        </div>
        </div>
        <div v-if="selectedMode !== 'bazaarlink'" class="detection-action border-t border-gray-200/70 dark:border-dark-600">
          <button v-if="running" type="button" class="btn btn-secondary w-full" data-test="probe-stop" @click="stop"><Icon name="refresh" size="sm" class="mr-2 animate-spin" />{{ t('groupProbe.stop') }}</button>
          <button v-else type="button" class="btn btn-primary w-full" :disabled="!canRun" data-test="probe-run" @click="run"><Icon name="play" size="sm" class="mr-2" />{{ allReasoning ? t('groupProbe.runAll', { count: reasoningQuestions.length }) : t('groupProbe.run') }}</button>
          <p class="mt-3 text-xs leading-5 text-gray-400">{{ t('groupProbe.billingHint') }}</p>
        </div>
      </aside>
      <BazaarProbePanel v-if="selectedMode === 'bazaarlink' && show" :key="`${currentKey?.id}:${activeGroup.id}:${model}`" class="detection-results" :group="activeGroup" :api-key="currentKey" :model="model" :ready="!restoringTask && !keyIssue && !loadingModels && models.includes(model)" @busy="running = $event" @tested="emit('tested')" />
      <section v-else ref="resultsPanel" class="detection-results" data-test="shared-history-section" @scroll.passive="onHistoryScroll">
        <div class="detection-history-heading">
          <h4 class="flex items-center gap-2 text-sm font-semibold text-gray-900 dark:text-gray-100" :title="t(isShared ? 'groupProbe.sharedHistoryHint' : 'groupProbe.privateHistoryHint')">{{ t(isShared ? 'groupProbe.sharedHistoryTitle' : 'groupProbe.privateHistoryTitle') }}<span class="rounded-full bg-teal-50 px-2 py-0.5 text-xs font-semibold text-teal-700 dark:bg-teal-900/30 dark:text-teal-300">{{ history.length }}</span></h4>
          <button v-if="isShared" type="button" class="text-xs text-teal-600 dark:text-teal-300" data-test="probe-refresh-history" :disabled="historyLoading" @click="loadHistory()">{{ t('groupProbe.refreshHistory') }}</button>
        </div>
        <div class="mb-3 flex flex-wrap items-center gap-1.5">
          <span class="rounded-md bg-teal-50 px-2.5 py-1.5 text-xs font-semibold text-teal-700 dark:bg-teal-900/30 dark:text-teal-300" data-test="history-question">{{ allReasoning ? t('groupProbe.allReasoning') : currentQuestion?.mode === 'reasoning' ? currentQuestion.title : modeLabel(selectedMode) }}</span>
          <button type="button" class="rounded-md px-2.5 py-1.5 text-xs" :class="!historyOnlyModel ? 'bg-teal-50 text-teal-700 dark:bg-teal-900/30 dark:text-teal-300' : 'text-gray-400'" data-test="history-all-models" @click="historyOnlyModel = false">{{ t('groupProbe.allModels') }}</button>
          <button v-if="model" type="button" class="max-w-[230px] truncate rounded-md px-2.5 py-1.5 text-xs" :class="historyOnlyModel ? 'bg-teal-50 text-teal-700 dark:bg-teal-900/30 dark:text-teal-300' : 'text-gray-400'" data-test="history-current-model" @click="historyOnlyModel = true">{{ model }}</button>
        </div>
        <div v-if="batch && selectedMode === 'reasoning' && allReasoning" class="mb-3 rounded-lg border border-teal-100 bg-teal-50/50 px-3 py-2 text-xs leading-6 text-teal-700 dark:border-teal-900 dark:bg-teal-900/20 dark:text-teal-300" role="status" data-test="probe-batch-progress"><div class="flex flex-wrap items-center justify-between gap-2"><strong>{{ t(running ? 'groupProbe.batchRunning' : batch.stopped ? 'groupProbe.batchStopped' : 'groupProbe.batchFinished', { completed: batch.completed, total: batch.total }) }}</strong><span>{{ t('groupProbe.batchCounts', { success: batch.completed - batch.failed, failed: batch.failed }) }}</span></div><div class="mt-1 h-1 overflow-hidden rounded-full bg-teal-100 dark:bg-teal-950"><div class="h-full rounded-full bg-teal-500 transition-all" :style="{ width: `${batch.completed / batch.total * 100}%` }" /></div></div>
        <p v-if="restoringTask" class="mb-3 text-xs text-gray-400" role="status">{{ t('groupProbe.restoringTask') }}</p>
        <p v-if="taskError" class="mb-3 text-xs text-amber-700" role="alert">{{ taskError }} <button type="button" class="underline" @click="restoreTask">{{ t('groupProbe.retryTask') }}</button></p>
        <div v-if="task && selectedMode === 'reasoning' && allReasoning" class="mb-3 grid grid-cols-3 gap-1.5" data-test="probe-task-items"><button v-for="item in task.items" :key="item.question_id" type="button" class="rounded-lg border border-gray-100 px-2 py-1.5 text-left text-[11px] dark:border-dark-600" :aria-pressed="activeReasoningId === item.question_id" :data-task-question="item.question_id" @click="focusTaskQuestion(item.question_id)"><strong class="block truncate">{{ questionFor(item.question_id)?.title || item.question_id }}</strong><span :class="item.status === 'running' ? 'text-teal-600' : 'text-gray-400'">{{ t(`groupProbe.taskItem_${item.status}`) }}</span></button></div>
        <p v-if="task?.status === 'interrupted'" class="mb-3 text-xs text-amber-700">{{ t('groupProbe.taskInterrupted') }}</p>
        <article v-if="visibleLive" class="detection-live mb-3" data-test="probe-live">
          <header class="flex items-center justify-between gap-2 border-b border-teal-100 px-4 py-3 text-xs dark:border-teal-900"><span class="min-w-0"><strong class="block truncate font-mono">{{ visibleLive.model }}</strong><span v-if="selectedMode === 'reasoning'" class="text-[10px] text-gray-400">{{ questionFor(visibleLive.questionId)?.title }}</span></span><span class="flex shrink-0 items-center gap-1.5 text-teal-600 dark:text-teal-300"><Icon v-if="running" name="refresh" size="xs" class="animate-spin" />{{ t(running ? 'groupProbe.streaming' : 'groupProbe.latestReply') }}</span></header>
          <div v-if="liveImage" class="p-4"><img :src="liveImage" :alt="t('groupProbe.svgPreview')" class="max-h-[420px] w-full rounded-lg bg-white object-contain" @error="failedPreviews.add(visibleLive.text)" /><details class="mt-3 text-xs text-gray-400"><summary>{{ t('groupProbe.source') }}</summary><pre class="mt-2 max-h-60 overflow-auto whitespace-pre-wrap break-words">{{ visibleLive.text }}</pre></details></div>
          <pre v-else ref="liveOutputRef" class="detection-live-text" data-test="probe-stream-text">{{ visibleLive.text || t('groupProbe.running') }}<span v-if="running" class="detection-caret" aria-hidden="true">▍</span></pre>
          <p v-if="visibleLive.error" class="px-4 pb-3 text-xs text-red-600" role="alert">{{ visibleLive.error }}</p>
          <p v-if="running && selectedMode === 'pelican'" class="border-t border-teal-100 px-4 py-2 text-[11px] text-gray-400 dark:border-teal-900">{{ t('groupProbe.svgStreamingHint') }}</p>
        </article>
        <p v-if="runError" class="mb-3 text-xs leading-5 text-red-600 dark:text-red-300" role="alert" data-test="probe-run-error">{{ runError }}</p>
        <p v-if="historyError" role="alert" class="mb-3 rounded-xl border border-amber-200 bg-amber-50 p-4 text-xs leading-5 text-amber-800 dark:border-amber-800 dark:bg-amber-900/20 dark:text-amber-300">{{ historyError }} <button type="button" class="underline" @click="loadHistory()">{{ t('groupProbe.refreshHistory') }}</button></p>
        <p v-if="shareError" role="alert" class="mb-3 text-xs text-amber-600 dark:text-amber-400">{{ shareError }}</p>
        <div v-if="historyLoading && !history.length" class="detection-empty" role="status"><Icon name="refresh" size="lg" class="animate-spin text-gray-300" /><p>{{ t('groupProbe.loadingHistory') }}</p></div>
        <div v-else-if="!history.length && !historyError && !visibleLive" class="detection-empty" data-test="shared-history-empty"><Icon name="clock" size="lg" /><h5 class="text-sm font-semibold text-gray-600 dark:text-gray-300">{{ t('groupProbe.noQuestionHistory') }}</h5><p class="max-w-xs text-center text-xs leading-6">{{ t(isShared ? 'groupProbe.emptySharedHint' : 'groupProbe.emptyPrivateHint') }}</p></div>
        <div class="detection-history-grid" aria-live="polite">
          <details v-for="result in visibleHistory" :key="`${selectedMode}:${reasoningId}:${result.question_id}:${result.id}:${result.created_at}`" class="detection-result-card" data-test="probe-result">
            <summary class="detection-result-summary">
              <span class="flex min-w-0 flex-1 items-center gap-2"><span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-gray-50 text-base dark:bg-dark-700">{{ modes.find(item => item.id === result.mode)?.icon }}</span><span class="min-w-0"><strong class="block truncate font-mono text-xs text-gray-800 dark:text-gray-100">{{ result.model }}</strong><span class="text-[11px] text-gray-400">{{ result.mode === 'reasoning' ? `${questionFor(result.question_id)?.title || ''} · ` : '' }}{{ new Date(result.created_at).toLocaleString() }}</span></span></span>
              <span v-if="result.status !== 'success' || result.mode === 'custom'" class="rounded-full px-2 py-1 text-[11px]" :class="result.status === 'success' ? 'bg-emerald-50 text-emerald-600 dark:bg-emerald-900/20 dark:text-emerald-300' : 'bg-red-50 text-red-600 dark:bg-red-900/20 dark:text-red-300'">{{ statusLabel(result.status) }}</span>
              <Icon name="chevronDown" size="sm" class="detection-result-chevron shrink-0 text-gray-400" />
              <span v-if="result.mode === 'candy' || result.mode === 'reasoning'" class="detection-answer-summary" data-test="probe-answer-summary">
                <span><small>{{ t('groupProbe.finalAnswer') }}</small><strong class="line-clamp-2 break-words">{{ result.status === 'success' ? probeFinalAnswer(result.text).text || t('groupProbe.answerMissing') : statusLabel(result.status) }}</strong></span>
                <span><small>{{ t('groupProbe.standardAnswer') }}</small><strong>{{ questionFor(result.question_id)?.standard_answer || '—' }}</strong></span>
                <span class="detection-answer-verdict" :class="answerVerdict(result) === true ? 'text-emerald-600' : answerVerdict(result) === false ? 'text-red-600' : 'text-gray-400'">{{ t(answerVerdict(result) === true ? 'groupProbe.answerCorrect' : answerVerdict(result) === false ? 'groupProbe.answerIncorrect' : 'groupProbe.answerUncertain') }}</span>
              </span>
              <span class="flex w-full items-center gap-4 text-[11px] text-gray-400"><span>{{ result.elapsed_ms }} ms</span><span v-if="result.tokens !== undefined">{{ t('groupProbe.tokens', { count: result.tokens }) }}</span><span class="ml-auto">{{ isShared ? result.id > 0 ? t('groupProbe.sharedLabel') : t('groupProbe.notSaved') : t('groupProbe.sessionOnly') }}</span></span>
            </summary>
            <div class="space-y-3 p-4"><img v-if="result.image" :src="result.image" :alt="t('groupProbe.svgPreview')" class="max-h-[430px] w-full rounded-lg bg-white object-contain" @error="failedPreviews.add(result.text)" /><details v-if="result.image" class="text-xs text-gray-400"><summary class="cursor-pointer">{{ t('groupProbe.source') }}</summary><pre class="mt-3 max-h-60 overflow-auto whitespace-pre-wrap break-words">{{ result.text }}</pre></details><pre v-else class="max-h-[440px] overflow-auto whitespace-pre-wrap break-words font-sans text-sm leading-7 text-gray-700 dark:text-gray-200">{{ result.text }}</pre><p v-if="result.mode === 'pelican' && !result.image && result.status === 'success'" class="text-xs text-amber-600">{{ t('groupProbe.noSvg') }}</p></div>
          </details>
        </div>
        <div v-if="canLoadMoreHistory" class="py-4 text-center text-xs text-gray-400" data-test="probe-history-more"><span v-if="historyLoading">{{ t('groupProbe.loadingMoreHistory') }}</span><button v-else type="button" class="text-teal-600" data-test="probe-load-more" @click="loadMoreHistory">{{ t('groupProbe.loadMoreHistory') }}</button></div>
      </section>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import Select from '@/components/common/Select.vue'
import GroupModelPicker from './GroupModelPicker.vue'
import BazaarProbePanel from './BazaarProbePanel.vue'
import { getProbeModels, getProbeHistoryPage, getProbeQuestions, getProbeKeys, getProbeTask, startProbeTask, stopProbeTask, type ProbeTask, GroupProbeError, probeConflictReason, probeKeyIssue, probeSvgImage, streamGroupProbe, type ProbeGroup, type ProbeKey, type ProbeMode, type ProbeQuestion, type ProbeResult } from '@/api/groupProbe'
import { probeFinalAnswer, probeAnswerMatch } from '@/utils/probeAnswer'
const props = defineProps<{ show: boolean; group: ProbeGroup; apiKey: ProbeKey | null; groups?: ProbeGroup[] }>()
const emit = defineEmits<{ close: []; tested: [] }>()
const { t } = useI18n()
const inputId = useId()
const selectedKeyId = ref(props.apiKey?.id)
const keys = ref<ProbeKey[]>([])
const keysLoading = ref(false)
const keysError = ref('')
const currentKey = computed(() => props.apiKey?.id === selectedKeyId.value ? props.apiKey : keys.value.find(key => key.id === selectedKeyId.value) || null)
const keyOptions = computed(() => {
  const available = new Map(keys.value.map(key => [key.id, key]))
  if (props.apiKey) available.set(props.apiKey.id, props.apiKey)
  return [...available.values()].map(key => ({
    value: key.id,
    label: key.name || t('groupProbe.unnamedKey', { id: key.id }),
    hint: `#${key.id} · ••••${key.key.length > 8 ? key.key.slice(-4) : ''}`,
    disabled: !(props.groups || [props.group]).some(group => !probeKeyIssue(key, group.id)),
  }))
})
const selectedMode = ref<ProbeMode>('candy')
const activeGroupId = ref(props.group.id)
const model = ref('')
const models = ref<string[]>([])
const loadingModels = ref(false)
const modelError = ref('')
const customPrompt = ref('')
const questions = ref<ProbeQuestion[]>([])
const questionsLoading = ref(false)
const questionsError = ref('')
const reasoningId = ref('reasoning-q1-v1')
const activeReasoningId = ref('reasoning-q1-v1')
const allReasoning = computed(() => selectedMode.value === 'reasoning' && reasoningId.value === 'all')
const task = ref<ProbeTask | null>(null)
const restoringTask = ref(false)
const taskError = ref('')
const batch = ref<{ total: number; completed: number; failed: number; stopped: boolean }>()
const reasoningQuestions = computed(() => questions.value.filter(item => item.mode === 'reasoning'))
const reasoningOptions = computed(() => [{ value: 'all', label: t('groupProbe.allReasoning'), badge: 'ALL', hint: t('groupProbe.allReasoningOption', { count: reasoningQuestions.value.length }) }, ...reasoningQuestions.value.map(question => ({ value: question.id, label: question.title, optionLabel: question.title.replace(/^Q\d+\s*/, ''), badge: question.title.split(' ')[0], hint: '' }))])
const isShared = computed(() => selectedMode.value === 'candy' || selectedMode.value === 'pelican')
const questionId = computed(() => selectedMode.value === 'reasoning' ? allReasoning.value ? activeReasoningId.value : reasoningId.value : selectedMode.value === 'candy' ? 'candy-shapes-v1' : selectedMode.value === 'pelican' ? 'pelican-v1' : 'custom')
const questionFor = (id: string) => questions.value.find(item => item.id === id)
const currentQuestion = computed(() => questionFor(questionId.value))
const running = ref(false)
const boundGroups = computed(() => (props.groups || [props.group]).filter((group) => [...(currentKey.value?.group_ids || []), currentKey.value?.group_id].includes(group.id)))
const activeGroup = computed(() => boundGroups.value.find((group) => group.id === activeGroupId.value) || props.group)
const keyIssue = computed(() => probeKeyIssue(currentKey.value, activeGroup.value.id))
const keyIssueText = computed(() => keyIssue.value ? t(`groupProbe.${keyIssue.value}`) : '')
const localResults = ref<Array<ProbeResult & { key_id: number }>>([])
const persistedResults = ref<ProbeResult[]>([])
const failedPreviews = ref(new Set<string>())
const answerVerdict = (result: ProbeResult) => result.status === 'success' && questionFor(result.question_id)?.standard_answer ? probeAnswerMatch(result.text, questionFor(result.question_id)!.standard_answer!) : undefined
const liveOutputRef = ref<HTMLElement>()
const live = ref<{ keyId: number; groupId: number; mode: ProbeMode; questionId: string; model: string; text: string; done: boolean; error?: string }>()
const visibleLive = computed(() => live.value?.keyId === currentKey.value?.id && live.value?.groupId === activeGroup.value.id && live.value.mode === selectedMode.value && (live.value.questionId === questionId.value || allReasoning.value) && !live.value.error ? live.value : undefined)
const runError = computed(() => live.value?.keyId === currentKey.value?.id && live.value?.groupId === activeGroup.value.id && live.value.mode === selectedMode.value && (live.value.questionId === questionId.value || allReasoning.value) ? live.value.error : '')
const liveImage = computed(() => visibleLive.value?.done && !visibleLive.value.error && selectedMode.value === 'pelican' && !failedPreviews.value.has(visibleLive.value.text) ? probeSvgImage(visibleLive.value.text) : undefined)
const historyLoading = ref(false)
const historyCursor = ref('')
const historyMore = ref(false)
const historyVisible = ref(12)
const resultsPanel = ref<HTMLElement>()
const focusedTaskQuestion = ref('')
const historyOnlyModel = ref(false)
const historyError = ref('')
const shareError = ref('')
const history = computed(() => {
  const match = (item: ProbeResult) => item.status === 'success' && item.group_id === activeGroup.value.id && item.mode === selectedMode.value && (item.question_id === questionId.value || allReasoning.value) && (!historyOnlyModel.value || !model.value || item.model === model.value)
  const local = localResults.value.filter(item => match(item) && (isShared.value || item.key_id === currentKey.value?.id))
  const saved = selectedMode.value !== 'custom' ? persistedResults.value.filter(match) : []
  const identity = (item: ProbeResult) => item.task_id ? `${item.task_id}:${item.question_id}` : item.id > 0 ? `saved:${item.id}` : `${item.question_id}:${item.model}:${item.created_at}`
  const unique = new Map([...local, ...saved].map(item => [identity(item), item]))
  return [...unique.values()].sort((a,b) => Date.parse(b.created_at) - Date.parse(a.created_at) || b.id - a.id)
})
const visibleHistory = computed(() => history.value.slice(0,historyVisible.value).map(item => ({ ...item, image: item.mode === 'pelican' && !failedPreviews.value.has(item.text) ? probeSvgImage(item.text) : undefined })))
const canLoadMoreHistory = computed(() => history.value.length > historyVisible.value || historyMore.value)
let localId = 0
let request: AbortController | undefined
let modelRequest: AbortController | undefined
let historyRequest: AbortController | undefined
let questionsRequest: AbortController | undefined
let keysRequest: AbortController | undefined
let taskRequest: AbortController | undefined
let taskTimer: ReturnType<typeof setTimeout> | undefined
let disposed = false
let syncingTask = false
const modes = computed(() => [
  { id: 'candy' as const, icon: '🍬', label: t('groupProbe.candy') },
  { id: 'pelican' as const, icon: '🚲', label: t('groupProbe.pelican') },
  { id: 'reasoning' as const, icon: '🧠', label: t('groupProbe.reasoning') },
  { id: 'custom' as const, icon: '✎', label: t('groupProbe.custom') },
  { id: 'bazaarlink' as const, icon: '🔎', label: t('groupProbe.bazaarlink') },
])
const prompt = computed(() => selectedMode.value === 'custom' ? customPrompt.value : currentQuestion.value?.prompt || '')
const canRun = computed(() => !restoringTask.value && !keyIssue.value && !loadingModels.value && models.value.includes(model.value) && (allReasoning.value ? reasoningQuestions.value.length > 0 && reasoningQuestions.value.every(question => question.prompt.trim()) : !!prompt.value.trim()))
const modeLabel = (mode: ProbeMode) => modes.value.find((item) => item.id === mode)?.label
const statusLabel = (status: ProbeResult['status']) => status === 'success' ? t('groupProbe.success') : status === 'cancelled' ? t('groupProbe.cancelled') : t('groupProbe.failed')
const errorText = (error: unknown): string => {
  const conflict = probeConflictReason(error)
  if (conflict) return t(`groupProbe.${conflict}`)
  if (error instanceof GroupProbeError) return t(`groupProbe.${error.reason}`)
  const message = (error as { message?: unknown } | null)?.message
  return typeof message === 'string' && message ? message : t('groupProbe.failed')
}
const stop = () => {
  if (task.value?.status === 'running') void stopProbeTask(task.value.id).catch(error => { taskError.value = errorText(error) })
  else request?.abort()
}
const detach = () => { taskRequest?.abort(); if (taskTimer) clearTimeout(taskTimer); taskTimer = undefined }
const cancelForeground = () => request?.abort()
const close = () => { detach(); cancelForeground(); modelRequest?.abort(); historyRequest?.abort(); questionsRequest?.abort(); keysRequest?.abort(); emit('close') }
function chooseKey(value: string | number | boolean | null) {
  if (running.value || restoringTask.value) return
  const id = Number(value)
  const key = props.apiKey?.id === id ? props.apiKey : keys.value.find(item => item.id === id)
  if (!key) return
  const available = (props.groups || [props.group]).filter(group => !probeKeyIssue(key, group.id))
  const group = available.find(item => item.id === activeGroupId.value) || available[0]
  if (!group) return
  selectedKeyId.value = id
  activeGroupId.value = group.id
}
async function loadKeys() {
  keysRequest?.abort()
  const controller = new AbortController()
  keysRequest = controller
  keysLoading.value = true; keysError.value = ''
  try {
    const available = await getProbeKeys(controller.signal)
    if (!controller.signal.aborted) keys.value = available
  } catch (error) { if (!controller.signal.aborted) keysError.value = errorText(error) }
  finally { if (keysRequest === controller) keysLoading.value = false }
}
async function loadQuestions() {
  questionsRequest?.abort()
  const controller = new AbortController()
  questionsRequest = controller
  questionsLoading.value = true; questionsError.value = ''
  try {
    const catalog = await getProbeQuestions(controller.signal)
    if (!controller.signal.aborted) questions.value = catalog
  } catch (error) { if (!controller.signal.aborted) questionsError.value = `${t('groupProbe.questionsFailed')} ${errorText(error)}` }
  finally { if (questionsRequest === controller) questionsLoading.value = false }
}
async function loadModels() {
  modelRequest?.abort()
  const controller = new AbortController()
  modelRequest = controller
  const group = activeGroup.value
  const previous = model.value
  models.value = []
  modelError.value = ''
  loadingModels.value = false
  if (keyIssue.value) return
  loadingModels.value = true
  try {
    const available = await getProbeModels(group, currentKey.value, controller.signal)
    if (controller.signal.aborted) return
    models.value = available
    model.value = available.includes(previous) ? previous : available[0] || ''
  } catch (error) { if (!controller.signal.aborted) { model.value = ''; modelError.value = errorText(error) } }
  finally { if (modelRequest === controller) loadingModels.value = false }
}
async function loadHistory(append = false) {
  if (append && historyLoading.value) return
  historyRequest?.abort()
  if (!append) {
    persistedResults.value=[]; historyCursor.value=''; historyMore.value=false; historyVisible.value=12
    if (resultsPanel.value) resultsPanel.value.scrollTop=0
  }
  historyLoading.value=false
  if (!props.show || !currentKey.value || selectedMode.value === 'custom' || selectedMode.value === 'bazaarlink') return
  const controller=new AbortController()
  historyRequest=controller;historyLoading.value=true
  try {
    const page=await getProbeHistoryPage(activeGroup.value.id, historyOnlyModel.value ? model.value : '', allReasoning.value ? 'reasoning-all' : questionId.value, selectedMode.value === 'reasoning' ? currentKey.value.id : undefined, append ? historyCursor.value : '', controller.signal)
    if (controller.signal.aborted) return
    persistedResults.value=append ? [...persistedResults.value,...page.items] : page.items
    historyCursor.value=page.next_cursor;historyMore.value=page.has_more;historyError.value=''
  } catch(error) {if (!controller.signal.aborted) historyError.value=`${t('groupProbe.historyFailed')} ${errorText(error)}`}
  finally {if (historyRequest===controller) historyLoading.value=false}
}
async function loadMoreHistory() {
  if (historyLoading.value || !canLoadMoreHistory.value) return
  historyVisible.value+=12
  if (historyMore.value) await loadHistory(true)
}
function onHistoryScroll(event: Event) {
  const element=event.target as HTMLElement
  if (element.scrollHeight-element.scrollTop-element.clientHeight<180) void loadMoreHistory()
}
function focusTaskQuestion(id: string) { focusedTaskQuestion.value=id; if (task.value) applyTask(task.value) }
// Primitive sources keep shared records visible when the parent refreshes key usage.
watch(() => props.apiKey?.id, id => { selectedKeyId.value = id })
watch([() => props.show, () => currentKey.value?.id, () => activeGroup.value.id], ([show, keyId], previous) => {
  if (syncingTask) return
  cancelForeground(); detach(); batch.value = undefined; task.value = null; focusedTaskQuestion.value=''; taskError.value = ''
  modelRequest?.abort(); historyRequest?.abort()
  persistedResults.value = []; historyError.value = ''; historyOnlyModel.value = false; model.value = ''
  if (show && currentKey.value) {
    void loadModels(); void loadHistory()
    if (!previous?.[0] || previous[1] !== keyId) void restoreTask()
  }
}, { immediate: true })
watch(() => props.show, (show) => {
  if (show) { void loadQuestions(); void loadKeys() }
  else { detach(); cancelForeground(); questionsRequest?.abort(); keysRequest?.abort() }
}, { immediate: true })
watch([selectedMode, reasoningId, historyOnlyModel, () => historyOnlyModel.value ? model.value : ''], () => {
  if (!syncingTask && !running.value) batch.value = undefined
  if (!syncingTask && allReasoning.value && task.value?.all) applyTask(task.value)
  persistedResults.value = []; historyError.value = ''; shareError.value = ''
  void loadHistory()
})
function applyTask(state: ProbeTask, restoreSelection = false) {
  const previous = task.value
  task.value = state
  running.value = state.status === 'running'
  const done = state.items.filter(item => item.status === 'success' || item.status === 'error')
  batch.value = state.all ? { total: state.items.length, completed: done.length, failed: done.filter(item => item.status === 'error').length, stopped: state.status === 'stopped' || state.status === 'interrupted' } : undefined
  const current = state.items.find(item => item.question_id === focusedTaskQuestion.value) || state.items.find(item => item.status === 'running') || [...state.items].reverse().find(item => item.result)
  if (restoreSelection) {
    syncingTask = true
    selectedKeyId.value = state.key_id
    activeGroupId.value = state.group_id; model.value = state.model; selectedMode.value = 'reasoning'
    reasoningId.value = state.all ? 'all' : state.items[0]?.question_id || reasoningId.value
    void nextTick(() => { syncingTask = false; void loadModels(); void loadHistory() })
  }
  if (current) {
    activeReasoningId.value = current.question_id
    live.value = current.status === 'running' || current.result ? { keyId: state.key_id, groupId: state.group_id, mode: 'reasoning', questionId: current.question_id, model: state.model, text: current.result?.text || current.text || '', done: current.status !== 'running' } : undefined
  }
  const saved = state.items.flatMap(item => item.result?.status === 'success' ? [{ ...item.result, id: item.result.id || -(state.items.indexOf(item) + 1), task_id:state.id, key_id: state.key_id }] : [])
  localResults.value = [...saved, ...localResults.value.filter(item => !(item.key_id === state.key_id && item.task_id === state.id && state.items.some(question => question.question_id === item.question_id)))].slice(0, 80)
  if ((previous?.status === 'running' || !previous) && state.status !== 'running') { emit('tested'); void loadHistory() }
}
async function adoptTask(state: ProbeTask, signal: AbortSignal) {
  if (state.key_id !== props.apiKey?.id && !keys.value.some(key=>key.id===state.key_id)) {
    keysRequest?.abort(); keysLoading.value=false
    const available=await getProbeKeys(signal)
    if (signal.aborted || disposed || !props.show) return false
    keys.value=available
  }
  if (signal.aborted || disposed || !props.show) return false
  if (state.key_id !== props.apiKey?.id && !keys.value.some(key=>key.id===state.key_id)) throw new GroupProbeError('createFirst')
  focusedTaskQuestion.value=''
  applyTask(state,true)
  return true
}
async function restoreTask() {
  detach()
  if (!props.show || !currentKey.value || disposed) return
  const keyId = currentKey.value.id
  const controller = new AbortController()
  taskRequest = controller
  restoringTask.value = true
  try {
    const state = await getProbeTask(keyId, controller.signal, true)
    if (controller.signal.aborted || disposed || currentKey.value?.id !== keyId) return
    taskError.value = ''
    if (state) { if (!await adoptTask(state,controller.signal)) return }
    else { running.value = false; task.value=null }
    if (state?.status === 'running') scheduleTask()
  } catch (error) { if (!controller.signal.aborted) taskError.value = errorText(error) }
  finally { if (taskRequest === controller) restoringTask.value = false }
}
function scheduleTask() {
  if (disposed || !props.show) return
  taskTimer = setTimeout(() => { void refreshTask() }, 750)
}
async function refreshTask() {
  if (!task.value || disposed || !props.show) return
  const controller = new AbortController()
  taskRequest = controller
  try {
    const state = await getProbeTask(task.value.key_id, controller.signal)
    if (controller.signal.aborted || disposed) return
    if (state) { applyTask(state); taskError.value = '' }
  } catch (error) { if (!controller.signal.aborted) taskError.value = errorText(error) }
  finally { if (!controller.signal.aborted && task.value?.status === 'running') scheduleTask() }
}
async function runReasoningTask() {
  const controller = new AbortController()
  // Do not abort task creation on dialog close: once accepted, it owns the queue.
  restoringTask.value = true; taskError.value = ''
  try {
    const state = await startProbeTask(activeGroup.value, currentKey.value, model.value, allReasoning.value ? 'all' : questionId.value, controller.signal)
    if (disposed || !props.show) return
    if (!await adoptTask(state,controller.signal)) return
    if (state.status === 'running') scheduleTask()
  } catch (error) {
    if (!disposed && props.show) {
      if (probeConflictReason(error)==='taskRunning') await restoreTask()
      else taskError.value=errorText(error)
    }
  }
  finally { restoringTask.value = false }
}
async function run() {
  if (running.value || !canRun.value || !currentKey.value) return
  if (selectedMode.value === 'reasoning') { await runReasoningTask(); return }
  const controller = new AbortController()
  request = controller
  const group = activeGroup.value
  const key = currentKey.value
  const mode = selectedMode.value
  const selectedModel = model.value
  const queue = [{ id: questionId.value, prompt: prompt.value.trim() }]
  batch.value = undefined
  running.value = true; shareError.value = ''
  try {
    for (const question of queue) {
      if (controller.signal.aborted) break
      const started = performance.now()
      live.value = { keyId: key.id, groupId: group.id, mode, questionId: question.id, model: selectedModel, text: '', done: false }
      let result: ProbeResult
      try {
        const reply = await streamGroupProbe(group, key, selectedModel, mode, question.prompt, controller.signal, question.id, (text) => {
          if (live.value && !controller.signal.aborted) {
            const output = liveOutputRef.value
            const follow = !output || output.scrollHeight - output.scrollTop - output.clientHeight < 70
            live.value.text += text
            if (follow) void nextTick(() => { if (liveOutputRef.value) liveOutputRef.value.scrollTop = liveOutputRef.value.scrollHeight })
          }
        })
        controller.signal.throwIfAborted()
        result = reply.result
        if (live.value) {
          if (result.status === 'success') live.value.text = result.text
          else live.value.error = result.text
        }
        if (result.status === 'success' && (mode === 'candy' || mode === 'pelican') && !reply.shared) shareError.value = t('groupProbe.shareFailed')
      } catch (error) {
        if (!controller.signal.aborted && probeConflictReason(error)==='taskRunning') {
          live.value=undefined
          await restoreTask()
          return
        }
        const message = controller.signal.aborted ? t('groupProbe.cancelled') : errorText(error)
        result = { id: --localId, group_id: group.id, model: selectedModel, mode, question_id: question.id, status: controller.signal.aborted ? 'cancelled' : 'error', text: message, elapsed_ms: Math.round(performance.now() - started), created_at: new Date().toISOString() }
        if (live.value) live.value.error = message
      }
      if (live.value) live.value.done = true
      if (result.status === 'success') localResults.value = [{ ...result, key_id: key.id }, ...localResults.value].slice(0, 80)
      if (controller.signal.aborted) break
    }
  } finally {
    running.value = task.value?.status === 'running'
    if (request === controller) request = undefined
    emit('tested')
    if (mode === 'candy' || mode === 'pelican') void loadHistory()
  }
}
onUnmounted(() => { disposed = true; detach(); cancelForeground(); modelRequest?.abort(); historyRequest?.abort(); questionsRequest?.abort(); keysRequest?.abort() })
</script>

<style>
.model-detection-dialog { width: min(1240px, calc(100vw - 32px)); max-width: min(1240px, calc(100vw - 32px)); height: min(900px, calc(100dvh - 48px)); max-height: calc(100dvh - 48px); overflow: hidden; }
.model-detection-dialog .modal-header { padding: 16px 24px; gap: 12px; }
.model-detection-dialog .modal-title { min-width: 0; }
.model-detection-dialog .modal-header > button { flex-shrink: 0; }
.model-detection-dialog .model-detection-body { min-height: 0; overflow: hidden; padding: 0; }
</style>
<style scoped>
.detection-key-switch { display: flex; align-items: center; gap: 10px; min-width: 0; }
.detection-key-switch > .relative { width: clamp(160px, 23vw, 280px); min-width: 0; }
.detection-key-switch :deep(.select-trigger) { padding: 8px 10px; min-height: 36px; font-size: 12px; }
@media(max-width: 640px) { .detection-key-switch > label { display: none; } .detection-key-switch > .relative { width: clamp(110px, 32vw, 180px); } }
.detection-layout { display: grid; grid-template-columns: 400px minmax(0, 1fr); height: 100%; min-height: 0; }
.detection-controls { display: flex; flex-direction: column; min-height: 0; overflow: hidden; border-right: 1px solid #e8eeee; background: #f8fbfa; }
.detection-controls-content { display: flex; flex-direction: column; flex: 1; min-height: 0; overflow: auto; padding: 18px 20px 12px; }
.detection-controls-content > :not(.detection-question-area) { flex-shrink: 0; }
.detection-action { flex-shrink: 0; padding: 12px 20px; }
.detection-action p { margin-top: 8px; font-size: 11px; line-height: 1.6; }
.detection-question-area { display: flex; flex-direction: column; flex: 1; min-height: 260px; margin-top: 14px; }
.detection-question-area.has-question-picker { min-height: 320px; }
.detection-question-area.is-batch { min-height: 380px; }
.detection-eyebrow { margin-bottom: 9px; font-size: 10px; line-height: 16px; font-weight: 600; letter-spacing: .12em; text-transform: uppercase; color: #8c9b98; }
.detection-modes { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
.detection-modes button { display: flex; align-items: center; gap: 8px; padding: 11px 10px; border: 1px solid #e2eae7; border-radius: 11px; background: white; color: #64736d; text-align: left; font-size: 13px; }
.detection-modes button > svg { display: none; }
.detection-modes button.is-active { border-color: #0d9488; background: #edf9f4; color: #0f766e; }
.detection-modes button:disabled { opacity: .6; cursor: not-allowed; }
.detection-prompt { flex: 1; min-height: 220px; overflow: auto; border: 1px solid #dce6e2; border-radius: 10px; font-size: 12px; color: #52665c; line-height: 1.9; background: white; }
.detection-prompt summary { position: sticky; top: 0; z-index: 1; padding: 8px 12px; cursor: pointer; font-weight: 600; background: #f2f8f5; }
.detection-prompt pre { padding: 12px 14px; }
.detection-history-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; align-items: start; }
@container(max-width: 620px) { .detection-history-grid { grid-template-columns: minmax(0, 1fr); } }
.detection-results { container-type: inline-size; min-width: 0; min-height: 0; overflow: auto; padding: 18px 20px; background: #fff; }
.detection-history-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
.detection-empty { display: flex; min-height: 160px; align-items: center; justify-content: center; flex-direction: column; gap: 8px; padding: 20px; border: 1px dashed #e3ebe7; border-radius: 12px; background: #fbfdfc; color: #98a49f; }
.detection-live { overflow: hidden; border: 1px solid #9ddbcf; border-radius: 12px; background: #f9fdfc; }
.detection-live-text { min-height: 130px; max-height: 440px; overflow: auto; padding: 16px; white-space: pre-wrap; overflow-wrap: anywhere; font: 13px/1.9 ui-monospace, monospace; color: #334d43; }
.detection-caret { animation: detection-blink 1s step-end infinite; color: #0d9488; }
@keyframes detection-blink { 50% { opacity: 0; } }
.detection-answer-summary { display: flex; align-items: center; gap: 12px; width: 100%; border-radius: 8px; background: #f5f9f7; padding: 10px 12px; font-size: 13px; }
.detection-answer-summary > span:first-child { flex: 1; min-width: 0; }
.detection-answer-summary small { display: block; margin-bottom: 3px; font-size: 10px; color: #85938d; }
.detection-answer-verdict { flex-shrink: 0; font-size: 11px; }
.detection-result-card { overflow: hidden; border: 1px solid #e4ebe8; border-radius: 13px; background: #fff; }
.detection-result-summary { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding: 14px 16px; list-style: none; cursor: pointer; }
.detection-result-summary::-webkit-details-marker { display: none; }
.detection-result-summary:focus-visible { outline: 2px solid #0d9488; outline-offset: -2px; }
.detection-result-chevron { transition: transform .15s; }
.detection-result-card[open] > summary .detection-result-chevron { transform: rotate(180deg); }
.detection-result-card[open] > summary { border-bottom: 1px solid #e4ebe8; }
:global(.dark) .detection-controls { background: #141e29; border-color: #34424f; }
:global(.dark) .detection-results, :global(.dark) .detection-result-card, :global(.dark) .detection-modes button { background: #182330; border-color: #34424f; }
:global(.dark) .detection-modes button { color: #acbdb5; }
:global(.dark) .detection-modes button.is-active { color: #79decb; background: #153831; border-color: #287b6d; }
:global(.dark) .detection-empty { background: #161f2b; border-color: #34424f; }
:global(.dark) .detection-prompt { border-color: #34424f; }
:global(.dark) .detection-prompt, :global(.dark) .detection-live { color: #b7c8c1; background: #182b2b; }
:global(.dark) .detection-live-text { color: #b7c8c1; }
:global(.dark) .detection-prompt summary, :global(.dark) .detection-answer-summary { background: #21332f; }
@media(max-width: 1000px) { .detection-layout { grid-template-columns: 360px minmax(0, 1fr); } }
@media(max-width: 800px) { .detection-layout { grid-template-columns: 320px minmax(0, 1fr); } .detection-controls-content { padding: 16px; } .detection-action { padding: 12px 16px; } .detection-results { padding: 16px; } }
@media(max-width: 640px) { .detection-layout { display: block; overflow: auto; } .detection-controls, .detection-controls-content { overflow: visible; } .detection-question-area { min-height: 260px; } .detection-prompt { max-height: 380px; } .detection-controls { border-right: 0; border-bottom: 1px solid #e8eeee; } .detection-results { overflow: visible; min-height: 240px; } .detection-modes { grid-template-columns: repeat(4, minmax(0, 1fr)); } .detection-modes button { flex-direction: column; gap: 4px; padding: 10px 5px; font-size: 11px; } }
</style>
