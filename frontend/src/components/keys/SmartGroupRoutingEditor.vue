<template>
  <section class="smart-routing" :aria-label="t('keys.routingMode')">
    <div class="routing-mode-field">
      <h4>{{ t('keys.routingMode') }}<span :title="smart ? t(`keys.smart.${modelValue.mode}Hint`) : t('keys.smart.legacyHint')"><Icon name="infoCircle" size="sm" /></span></h4>
      <div class="routing-modes" role="group" :aria-label="t('keys.routingMode')">
      <button v-for="mode in modes" :key="mode.id" type="button" :data-routing-mode="mode.id" :aria-pressed="modelValue.mode === mode.id" :class="{ active: modelValue.mode === mode.id }" :title="t(`keys.smart.${mode.id}Hint`)" @click="choose(mode.id)">
        <Icon :name="mode.icon" size="sm" />
        <span>{{ t(`keys.smart.${mode.id}`) }}</span>
      </button>
      </div>
      <p v-if="!smart" class="routing-legacy-hint">{{ t('keys.smart.legacyHint') }}</p>
    </div>
    <label v-if="smart" class="routing-timeout" :title="t('keys.smart.timeoutHint')">
      <span>{{ t('keys.smart.firstTokenShort') }}</span>
      <span class="routing-input"><input :value="modelValue.params?.first_token_timeout ?? 60" type="number" min="1" max="3600" step="1" required :aria-label="t('keys.smart.firstToken')" @input="setWait(($event.target as HTMLInputElement).valueAsNumber)" /><span>{{ t('keys.smart.seconds') }}</span></span>
    </label>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { APIKeyGroupRouting, SmartRoutingMode } from '@/types'

const props = defineProps<{ modelValue: APIKeyGroupRouting }>()
const emit = defineEmits<{ 'update:modelValue': [value: APIKeyGroupRouting] }>()
const { t } = useI18n()
const modes = [{ id: 'balanced', icon: 'cog' }, { id: 'cost', icon: 'dollar' }, { id: 'speed', icon: 'bolt' }, { id: 'sequential', icon: 'menu' }] as const
const smart = computed(() => modes.some((mode) => mode.id === props.modelValue.mode))
const params = () => props.modelValue.params?.first_token_timeout !== undefined ? { first_token_timeout: props.modelValue.params.first_token_timeout } : {}
const choose = (mode: SmartRoutingMode) => emit('update:modelValue', { mode, members: [], params: params() })
const setWait = (value: number) => emit('update:modelValue', { ...props.modelValue, params: { first_token_timeout: value } })
</script>

<style scoped>
.smart-routing { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: start; gap: 20px; min-width: 0; }
.routing-mode-field { min-width: 0; }
h4 { display: flex; align-items: center; gap: 6px; margin: 0 0 7px; font-size: 12px; font-weight: 500; line-height: 18px; color: var(--ke-text); }
h4 > span { color: var(--ke-muted); }
.routing-timeout { display: flex; flex-direction: column; gap: 7px; color: var(--ke-text); font-size: 12px; line-height: 18px; }
.routing-input { display: flex; align-items: center; height: 40px; border: 1px solid var(--ke-line); border-radius: 9px; overflow: hidden; background: var(--ke-bg); }
.routing-input:focus-within { border-color: var(--ke-accent); }
.routing-input input { width: 68px; min-width: 0; padding: 8px 0 8px 12px; background: transparent; border: 0; outline: none; color: var(--ke-text); font-size: 12px; font-variant-numeric: tabular-nums; }
.routing-input > span { padding: 0 9px 0 5px; }
.routing-modes { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 3px; height: 40px; padding: 3px; border: 1px solid var(--ke-line); border-radius: 9px; background: var(--ke-soft); }
.routing-modes button { display: flex; justify-content: center; align-items: center; gap: 7px; min-width: 0; padding: 0 8px; border: 1px solid transparent; border-radius: 6px; color: var(--ke-muted); font-size: 12px; white-space: nowrap; transition: border-color .15s, background .15s; }
.routing-modes button:hover { color: var(--ke-text); background: var(--ke-bg); }
.routing-modes button.active { color: var(--ke-accent); border-color: var(--ke-line); background: var(--ke-bg); box-shadow: 0 1px 3px #00000008; font-weight: 600; }
.routing-modes svg { flex-shrink: 0; width: 14px; height: 14px; }
.routing-legacy-hint { margin-top: 6px; font-size: 10px; line-height: 1.6; color: var(--ke-muted); }
@media (max-width: 767px) {
  .smart-routing { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .routing-timeout { flex-direction: row; align-items: center; justify-content: space-between; color: var(--ke-muted); }
  .routing-input { height: 34px; }
  .routing-modes button { gap: 5px; padding: 0 4px; }
}
</style>
