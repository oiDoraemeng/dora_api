<template>
  <section class="key-setting-section" :class="{ 'is-expanded': enabled !== false }">
    <div class="key-setting-heading">
      <span class="key-setting-icon"><Icon :name="icon" size="sm" /></span>
      <div class="key-setting-copy"><h5>{{ title }}</h5><p v-if="description">{{ description }}</p></div>
      <button v-if="enabled !== undefined" type="button" class="key-setting-switch" :class="{ 'is-on': enabled }" role="switch" :aria-checked="enabled" :aria-label="title" :disabled="disabled" @click="$emit('update:enabled', !enabled)"><span /></button>
    </div>
    <div v-if="enabled !== false" class="key-setting-content"><slot /></div>
  </section>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
type IconName = InstanceType<typeof Icon>['$props']['name']
withDefaults(defineProps<{ title: string; description?: string; icon: IconName; enabled?: boolean; disabled?: boolean }>(), { enabled: undefined })
defineEmits<{ 'update:enabled': [value: boolean] }>()
</script>
