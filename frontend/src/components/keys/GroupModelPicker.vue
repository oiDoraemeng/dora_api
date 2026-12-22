<template>
  <div ref="root" class="detection-picker" @keydown.esc.stop.prevent="isOpen = false">
    <button :id="id" type="button" class="detection-picker-trigger" :disabled="disabled" :aria-expanded="isOpen" aria-haspopup="dialog"
      :aria-label="t('groupProbe.chooseModel')" data-test="probe-model" @click="toggle" @keydown.down.prevent="open">
      <span class="min-w-0 text-left">
        <span class="block truncate text-xs text-gray-500 dark:text-gray-400">{{ currentGroup?.name || t('groupProbe.chooseGroup') }}</span>
        <span class="mt-1 block truncate font-mono text-sm font-semibold text-gray-900 dark:text-gray-100">{{ modelValue || (loading ? t('common.loading') : t('groupProbe.chooseModel')) }}</span>
      </span>
      <Icon name="chevronDown" size="sm" class="shrink-0 text-gray-400" :class="isOpen && 'rotate-180'" />
    </button>
    <Teleport to="body">
    <div v-if="isOpen" ref="panel" class="detection-picker-panel" :style="panelStyle" role="dialog" :aria-label="t('groupProbe.chooseModel')" data-test="probe-model-panel" @keydown.esc.stop.prevent="isOpen = false">
      <nav class="detection-picker-groups" :aria-label="t('groupProbe.chooseGroup')">
        <p class="px-2 pb-2 text-[11px] font-semibold uppercase tracking-wider text-gray-400">{{ t('groupProbe.group') }}</p>
        <button v-for="group in groups" :key="group.id" type="button" :data-picker-group="group.id" :aria-pressed="groupId === group.id"
          :class="{ 'is-active': groupId === group.id }" @click="chooseGroup(group.id)">
          <span class="truncate">{{ group.name }}</span><Icon v-if="groupId === group.id" name="check" size="xs" class="shrink-0" />
        </button>
      </nav>
      <div class="detection-picker-models">
        <div class="flex items-center gap-2 border-b border-gray-100 px-3 py-2 dark:border-dark-600">
          <Icon name="search" size="sm" class="shrink-0 text-gray-400" />
          <input ref="searchInput" v-model="search" type="search" class="min-w-0 flex-1 bg-transparent py-1 text-sm outline-none dark:text-gray-100"
            :placeholder="t('groupProbe.searchModels')" :aria-label="t('groupProbe.searchModels')" />
        </div>
        <div class="detection-picker-list" role="listbox" :aria-label="t('groupProbe.model')">
          <p v-if="loading" class="p-5 text-sm text-gray-400" role="status">{{ t('groupProbe.loadingModels') }}</p>
          <div v-else-if="error" class="p-4 text-xs leading-5 text-red-600 dark:text-red-400" role="alert">
            {{ error }}<button type="button" class="mt-2 block font-semibold text-primary-600" @click="emit('retry')">{{ t('groupProbe.retryModels') }}</button>
          </div>
          <button v-for="model in filteredModels" v-else :key="model" type="button" role="option" :aria-selected="model === modelValue" :data-picker-model="model"
            class="detection-picker-option" :class="{ 'is-active': model === modelValue }" @click="chooseModel(model)">
            <span class="min-w-0 truncate font-mono text-xs">{{ model }}</span><Icon v-if="model === modelValue" name="check" size="sm" class="shrink-0" />
          </button>
          <p v-if="!loading && !error && !filteredModels.length" class="p-5 text-xs leading-5 text-gray-400">{{ t(models.length ? 'groupProbe.noSearchModels' : 'groupProbe.noModels') }}</p>
        </div>
      </div>
    </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { ProbeGroup } from '@/api/groupProbe'
const props = defineProps<{ id: string; groups: ProbeGroup[]; groupId: number; modelValue: string; models: string[]; loading: boolean; error: string; disabled?: boolean }>()
const emit = defineEmits<{ 'update:groupId': [number]; 'update:modelValue': [string]; retry: [] }>()
const { t } = useI18n()
const root = ref<HTMLElement>()
const panel = ref<HTMLElement>()
const searchInput = ref<HTMLInputElement>()
const isOpen = ref(false)
const search = ref('')
const panelStyle = ref<Record<string, string>>({})
const currentGroup = computed(() => props.groups.find((group) => group.id === props.groupId))
const filteredModels = computed(() => props.models.filter((model) => model.toLowerCase().includes(search.value.trim().toLowerCase())))
function position() {
  if (!isOpen.value || !root.value) return
  const rect = root.value.getBoundingClientRect()
  const width = Math.min(470, window.innerWidth - 32)
  const height = Math.min(310, window.innerHeight - 32)
  const top = rect.bottom + height + 8 < window.innerHeight ? rect.bottom + 8 : Math.max(16, rect.top - height - 8)
  panelStyle.value = { left: `${Math.max(16, Math.min(rect.left, window.innerWidth - width - 16))}px`, top: `${top}px`, width: `${width}px`, maxHeight: `${height}px` }
}
async function open() { if (props.disabled) return; isOpen.value = true; position(); await nextTick(); searchInput.value?.focus() }
function toggle() { if (isOpen.value) isOpen.value = false; else void open() }
function chooseGroup(id: number) { search.value = ''; emit('update:groupId', id) }
function chooseModel(model: string) { emit('update:modelValue', model); isOpen.value = false }
const outside = (event: PointerEvent) => { if (event.target instanceof Node && !root.value?.contains(event.target) && !panel.value?.contains(event.target)) isOpen.value = false }
onMounted(() => { document.addEventListener('pointerdown', outside); window.addEventListener('resize', position); window.addEventListener('scroll', position, true) })
onUnmounted(() => { document.removeEventListener('pointerdown', outside); window.removeEventListener('resize', position); window.removeEventListener('scroll', position, true) })
</script>

<style scoped>
.detection-picker { position: relative; }
.detection-picker-trigger { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 16px; padding: 13px 16px; border: 1px solid #dce5e4; border-radius: 12px; background: white; transition: border-color .15s; }
.detection-picker-trigger:hover, .detection-picker-trigger:focus-visible { border-color: #0d9488; outline: 2px solid #0d94881a; }
.detection-picker-trigger:disabled { cursor: not-allowed; opacity: .55; }
.detection-picker-panel { position: fixed; z-index: 80; display: grid; grid-template-columns: minmax(105px, .8fr) minmax(0, 1.4fr); max-width: calc(100vw - 32px); overflow: hidden; border: 1px solid #e1e7e7; border-radius: 14px; background: white; box-shadow: 0 16px 48px #142e2b24; }
.detection-picker-groups { overflow: auto; max-height: 300px; padding: 12px 8px; border-right: 1px solid #edf1f1; background: #f7faf9; }
.detection-picker-groups button { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 6px; margin-bottom: 3px; padding: 10px; border-radius: 7px; font-size: 12px; color: #657473; text-align: left; }
.detection-picker-groups button.is-active { color: #0f766e; background: #def4ee; font-weight: 600; }
.detection-picker-models { min-width: 0; }
.detection-picker-list { max-height: 260px; overflow: auto; padding: 6px; }
.detection-picker-option { display: flex; width: 100%; align-items: center; justify-content: space-between; gap: 8px; padding: 11px 8px; border-radius: 7px; text-align: left; color: #435451; }
.detection-picker-option:hover { background: #f3f7f6; }
.detection-picker-option.is-active { background: #eefaf6; color: #0f766e; }
:global(.dark) .detection-picker-trigger, :global(.dark) .detection-picker-panel { background: #182330; border-color: #34424f; }
:global(.dark) .detection-picker-groups { background: #141e29; border-color: #34424f; }
:global(.dark) .detection-picker-groups button, :global(.dark) .detection-picker-option { color: #bccbc9; }
:global(.dark) .detection-picker-groups button.is-active, :global(.dark) .detection-picker-option.is-active { color: #79decb; background: #153831; }
:global(.dark) .detection-picker-option:hover { background: #253441; }
</style>
