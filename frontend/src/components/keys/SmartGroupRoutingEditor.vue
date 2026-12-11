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
      <div class="routing-controls" :class="{ 'is-balanced': modelValue.mode === 'balanced' }">
      <div v-if="modelValue.mode === 'balanced'" class="routing-preference">
        <label>{{ t('keys.smart.preference') }}</label>
        <div class="routing-presets">
          <button v-for="(weight, index) in [0.3, 0.5, 0.7]" :key="weight" type="button" :class="{ active: (params.speed_weight ?? 0.5) === weight }" @click="setParam('speed_weight', weight)">{{ t(`keys.smart.preset${index}`) }}</button>
        </div>
      </div>
      <label class="routing-timeout">{{ t('keys.smart.firstToken') }}<div class="routing-input"><input :value="params.first_token_timeout ?? 60" type="number" min="1" max="3600" step="1" required :aria-label="t('keys.smart.firstToken')" aria-describedby="routing-timeout-hint" @input="setParam('first_token_timeout', ($event.target as HTMLInputElement).valueAsNumber)" /><span>{{ t('keys.smart.seconds') }}</span></div></label>
      </div>
      <p id="routing-timeout-hint" class="routing-note">{{ t('keys.smart.timeoutHint') }}</p>
      <p class="routing-footnote"><Icon name="infoCircle" size="sm" />{{ t('keys.smart.sessionHint') }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { APIKeyGroupRouting, GroupRoutingParams, SmartRoutingMode } from '@/types'

const props = defineProps<{ modelValue: APIKeyGroupRouting }>()
const emit = defineEmits<{ 'update:modelValue': [value: APIKeyGroupRouting] }>()
const { t } = useI18n()
const modes = [{ id: 'cost', icon: 'dollar' }, { id: 'speed', icon: 'bolt' }, { id: 'balanced', icon: 'cog' }, { id: 'sequential', icon: 'menu' }] as const
const smart = computed(() => modes.some((mode) => mode.id === props.modelValue.mode))
const params = computed(() => props.modelValue.params ?? {})
const choose = (mode: SmartRoutingMode) => emit('update:modelValue', { mode, members: [], params: { ...params.value } })
const setParam = (key: keyof Pick<GroupRoutingParams, 'first_token_timeout' | 'speed_weight'>, value: number) => emit('update:modelValue', { ...props.modelValue, params: { ...params.value, [key]: value } })
</script>

<style scoped>
.smart-routing { padding-top: 12px; border-top: 1px solid var(--ke-line, #e5e7eb); }
h4 { font-size: 13px; font-weight: 650; margin-bottom: 10px; }
.routing-modes { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 7px; }
.routing-modes button { display: flex; flex-direction: column; align-items: center; gap: 6px; padding: 8px 4px; border: 1px solid var(--ke-line, #e5e7eb); border-radius: 10px; font-size: 12px; transition: background .15s; }
button.active { border-color: var(--ke-accent, #0d9488); background: var(--ke-tint, #effbf8); color: var(--ke-accent, #0d9488); }
.routing-explanation, .routing-note, .routing-footnote { font-size: 12px; line-height: 1.7; color: var(--ke-muted, #64748b); margin-top: 10px; }
.routing-explanation { min-height: 0; }
.routing-controls { margin-top: 14px; }
.routing-controls.is-balanced { display: grid; grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr); gap: 14px; align-items: start; }
label { display: block; font-size: 12px; }
.routing-presets { display: flex; gap: 5px; margin-top: 7px; padding: 4px; border-radius: 9px; background: var(--ke-soft, #f8fafc); }
.routing-presets button { flex: 1; padding: 7px 2px; font-size: 12px; border-radius: 6px; }
input[type=number] { min-width: 0; width: 100%; border: 1px solid var(--ke-line, #e5e7eb); border-radius: 8px; background: var(--ke-bg, transparent); color: inherit; padding: 9px 10px; margin-top: 6px; }
.routing-input { display: flex; align-items: center; position: relative; }
.routing-input { max-width: 200px; }
.routing-input input { padding-right: 40px; }
.routing-input span { position: absolute; right: 11px; top: 15px; color: var(--ke-muted, #64748b); }
.routing-footnote { display: flex; align-items: start; gap: 7px; padding: 10px; border-radius: 8px; background: var(--ke-soft, #f8fafc); }
@media (max-width: 767px) { .routing-controls.is-balanced { grid-template-columns: 1fr; gap: 12px; } }
</style>
