<template>
  <section class="smart-routing">
    <h4>{{ t('keys.routingMode') }}</h4>
    <div class="routing-modes" role="group" :aria-label="t('keys.routingMode')">
      <button v-for="mode in modes" :key="mode.id" type="button" :data-routing-mode="mode.id" :aria-pressed="modelValue.mode === mode.id" :class="{ active: modelValue.mode === mode.id }" @click="choose(mode.id)">
        <Icon :name="mode.icon" size="sm" /><span>{{ t(`keys.smart.${mode.id}`) }}</span>
      </button>
    </div>
    <p class="routing-explanation">{{ smart ? t(`keys.smart.${modelValue.mode}Hint`) : t('keys.smart.legacyHint') }}</p>
    <template v-if="smart">
      <div v-if="modelValue.mode === 'balanced'" class="routing-preference">
        <label>{{ t('keys.smart.preference') }}</label>
        <div class="routing-presets">
          <button v-for="(weight, index) in [0.3, 0.5, 0.7]" :key="weight" type="button" :class="{ active: (params.speed_weight ?? 0.5) === weight }" @click="setParam('speed_weight', weight)">{{ t(`keys.smart.preset${index}`) }}</button>
        </div>
      </div>
      <div class="routing-fields">
        <label>{{ t('keys.smart.firstToken') }}<div class="routing-input"><input :value="params.first_token_timeout ?? 60" type="number" min="0.01" max="3600" step="any" required @input="numberParam('first_token_timeout', $event)" /><span>s</span></div></label>
        <label>{{ t('keys.smart.maxRate') }}<div class="routing-input"><input :value="maxRate ?? ''" type="number" min="0" step="any" :placeholder="t('keys.smart.unlimited')" @input="setMaxRate($event)" /><span>×</span></div></label>
      </div>
      <p class="routing-note">{{ t('keys.smart.guardHint') }}</p>
      <details class="routing-advanced">
        <summary>{{ t('keys.smart.advanced') }}</summary>
        <div class="routing-fields advanced-fields">
          <label v-for="field in fields" :key="field.key">{{ t(`keys.smart.${field.key}`) }}<input :value="params[field.key] ?? field.default" type="number" :min="field.min" :max="field.max" :step="field.step ?? 'any'" required @input="numberParam(field.key, $event)" /></label>
        </div>
        <label class="routing-toggle"><input :checked="params.keepalive ?? false" type="checkbox" @change="setParam('keepalive', ($event.target as HTMLInputElement).checked)" />{{ t('keys.smart.keepalive') }}</label>
        <label class="routing-overrides">{{ t('keys.smart.modelTimeouts') }}<textarea :value="modelOverrides" rows="3" placeholder="claude-opus-4-6=120" @change="setOverrides($event)" /></label>
        <p v-if="overrideError" class="text-sm text-red-500" role="alert">{{ t('keys.smart.overrideError') }}</p>
      </details>
      <p class="routing-footnote"><Icon name="infoCircle" size="sm" />{{ t('keys.smart.sessionHint') }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { APIKeyGroupRouting, GroupRoutingParams, SmartRoutingMode } from '@/types'

const props = defineProps<{ modelValue: APIKeyGroupRouting; maxRate: number | null }>()
const emit = defineEmits<{ 'update:modelValue': [value: APIKeyGroupRouting]; 'update:maxRate': [value: number | null] }>()
const { t } = useI18n()
const modes = [{ id: 'cost', icon: 'dollar' }, { id: 'speed', icon: 'bolt' }, { id: 'balanced', icon: 'cog' }, { id: 'sequential', icon: 'menu' }] as const
const smart = computed(() => modes.some((mode) => mode.id === props.modelValue.mode))
const params = computed(() => props.modelValue.params ?? {})
const choose = (mode: SmartRoutingMode) => emit('update:modelValue', { mode, members: [], params: { ...params.value } })
const setParam = (key: keyof GroupRoutingParams, value: number | boolean | Record<string, number>) => emit('update:modelValue', { ...props.modelValue, params: { ...params.value, [key]: value } })
const numberParam = (key: keyof GroupRoutingParams, event: Event) => setParam(key, (event.target as HTMLInputElement).valueAsNumber)
const setMaxRate = (event: Event) => { const input = event.target as HTMLInputElement; emit('update:maxRate', input.value === '' ? null : input.valueAsNumber) }
const fields = [
  { key: 'total_timeout', default: 300, min: 0.01, max: 3600 },
  { key: 'deadline', default: 120, min: 0.01, max: 3600 },
  { key: 'max_switches', default: 2, min: 0, max: 31, step: 1 },
  { key: 'speed_weight', default: 0.5, min: 0, max: 1 },
  { key: 'ttft_cap', default: 30, min: 0.001, max: 3600 },
  { key: 'ttft_floor', default: 1, min: 0.001, max: 3600 },
  { key: 'rate_floor', default: 0.01, min: 0.000001, max: 1000 },
  { key: 'hysteresis_margin', default: 0.05, min: 0, max: 10 },
  { key: 'tie_band', default: 0.05, min: 0, max: 10 },
  { key: 'exploration_ratio', default: 0.05, min: 0, max: 1 },
] satisfies Array<{ key: keyof GroupRoutingParams; default: number; min: number; max: number; step?: number }>
const overrideError = ref(false)
const modelOverrides = computed(() => Object.entries(params.value.model_timeouts ?? {}).map(([model, timeout]) => `${model}=${timeout}`).join('\n'))
const setOverrides = (event: Event) => {
  const input = event.target as HTMLTextAreaElement
  const overrides: Record<string, number> = {}
  overrideError.value = false
  for (const line of input.value.split('\n').map((line) => line.trim()).filter(Boolean)) {
    const separator = line.lastIndexOf('=')
    const model = line.slice(0, separator).trim()
    const timeout = Number(line.slice(separator + 1))
    if (separator < 1 || !model || !Number.isFinite(timeout) || timeout < 0.01 || timeout > 3600) { overrideError.value = true; break }
    overrides[model] = timeout
  }
  input.setCustomValidity(overrideError.value ? t('keys.smart.overrideError') : '')
  if (!overrideError.value) setParam('model_timeouts', overrides)
}
</script>

<style scoped>
.smart-routing { padding-top: 12px; border-top: 1px solid var(--ke-line, #e5e7eb); }
h4 { font-size: 13px; font-weight: 650; margin-bottom: 10px; }
.routing-modes { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 7px; }
.routing-modes button { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 8px 4px; border: 1px solid var(--ke-line, #e5e7eb); border-radius: 10px; font-size: 12px; transition: background .15s; }
button.active { border-color: var(--ke-accent, #0d9488); background: var(--ke-tint, #effbf8); color: var(--ke-accent, #0d9488); }
.routing-explanation, .routing-note, .routing-footnote { font-size: 12px; line-height: 1.7; color: var(--ke-muted, #64748b); margin-top: 10px; }
.routing-explanation { min-height: 0; }
.routing-preference { margin: 10px 0; }
label { display: block; font-size: 12px; }
.routing-presets { display: flex; gap: 5px; margin-top: 7px; padding: 4px; border-radius: 9px; background: var(--ke-soft, #f8fafc); }
.routing-presets button { flex: 1; padding: 7px 2px; font-size: 12px; border-radius: 6px; }
.routing-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin-top: 10px; }
input[type=number], textarea { min-width: 0; width: 100%; border: 1px solid var(--ke-line, #e5e7eb); border-radius: 8px; background: var(--ke-bg, transparent); color: inherit; padding: 9px 10px; margin-top: 6px; }
.routing-input { display: flex; align-items: center; position: relative; }
.routing-input input { padding-right: 30px; }
.routing-input span { position: absolute; right: 11px; top: 15px; color: var(--ke-muted, #64748b); }
.routing-advanced { margin-top: 16px; padding-top: 12px; border-top: 1px dashed var(--ke-line, #e5e7eb); }
summary { cursor: pointer; font-size: 12px; color: var(--ke-accent, #0d9488); }
.routing-toggle { display: flex; gap: 8px; margin: 10px 0; align-items: center; }
.routing-footnote { display: flex; align-items: start; gap: 7px; padding: 10px; border-radius: 8px; background: var(--ke-soft, #f8fafc); }
.routing-overrides textarea { font-family: monospace; }
</style>
